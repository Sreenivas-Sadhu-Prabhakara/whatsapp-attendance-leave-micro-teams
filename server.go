package main

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/whatsapp-attendance-leave-micro-teams/internal/attendance"
)

// maxBodyBytes caps every request body. The interface never sends anything
// large, and a roster CSV of a few hundred people is well inside this.
const maxBodyBytes = 4 << 20 // 4 MiB

// Server wires the local web interface and the JSON API over one Store.
// Everything is same-origin: the interface is served from the binary and talks
// to /api on the same loopback address. There is no other origin involved and
// no outbound request of any kind — the WhatsApp addresses this tool produces
// are strings in a response, never something it fetches.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	// now is the clock the ledger stamps entries with. The tests replace it;
	// nothing else does, and the API cannot.
	now func() attendance.Clock
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: attendance.SystemClock}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A local tool still sets the headers that stop a stray page in another
	// tab reading somebody's staff roster.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	s.mux.Handle("GET /", http.FileServerFS(s.ui))

	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/day", s.handleDay)
	s.mux.HandleFunc("GET /api/month", s.handleMonth)
	s.mux.HandleFunc("GET /api/leave", s.handleLeave)
	s.mux.HandleFunc("GET /api/balances", s.handleBalances)
	s.mux.HandleFunc("GET /api/ledger", s.handleLedger)
	s.mux.HandleFunc("GET /api/messages", s.handleMessages)
	s.mux.HandleFunc("GET /api/messages.txt", s.handleMessagesText)
	s.mux.HandleFunc("GET /api/ledger.csv", s.handleLedgerCSV)
	s.mux.HandleFunc("GET /api/month.csv", s.handleMonthCSV)
	s.mux.HandleFunc("GET /api/roster.csv", s.handleRosterCSV)

	s.mux.HandleFunc("POST /api/event", s.handleAppend)
	s.mux.HandleFunc("PUT /api/staff", s.handlePutStaff)
	s.mux.HandleFunc("POST /api/staff/retire", s.handleRetireStaff)
	s.mux.HandleFunc("PUT /api/params", s.handlePutParams)
	s.mux.HandleFunc("POST /api/params/take", s.handleTakeFigure)
	s.mux.HandleFunc("POST /api/roster.csv", s.handleImportRoster)
}

// ---------- reads ----------

type stateResponse struct {
	Today     attendance.Date       `json:"today"`
	Now       attendance.Minute     `json:"now"`
	DataFile  string                `json:"dataFile"`
	Params    attendance.Params     `json:"params"`
	OutOfDate []attendance.Outdated `json:"outOfDate"`
	Roster    []attendance.Staff    `json:"roster"`
	Sites     []string              `json:"sites"`
	Chain     attendance.ChainCheck `json:"chain"`
	Markets   []labelled            `json:"markets"`
	Leaves    []labelled            `json:"leaveTypes"`
	Sources   []labelled            `json:"sources"`
	Messages  []labelled            `json:"messageKinds"`
	Statuses  []string              `json:"leaveStatuses"`
	Weekdays  []string              `json:"weekdays"`
	// Defaults is by market, so picking the other one can show its figures.
	Defaults  map[attendance.Market]attendance.Params `json:"defaults"`
	SIL       silInfo                                 `json:"serviceIncentiveLeave"`
	MinReason int                                     `json:"minReasonLength"`
}

type labelled struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

type silInfo struct {
	Applies   bool   `json:"applies"`
	Headcount int    `json:"headcount"`
	Why       string `json:"why"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	clock := s.now()
	out := stateResponse{
		Today:     clock.On,
		Now:       clock.At,
		DataFile:  s.store.Path(),
		Roster:    []attendance.Staff{},
		Sites:     []string{},
		MinReason: attendance.MinReasonLength,
	}
	out.Defaults = map[attendance.Market]attendance.Params{}
	for _, market := range attendance.AllMarkets() {
		out.Defaults[market] = attendance.DefaultParams(market)
		out.Markets = append(out.Markets, labelled{string(market), market.Label()})
	}
	for _, source := range attendance.AllSources() {
		out.Sources = append(out.Sources, labelled{string(source), source.Label()})
	}
	for _, kind := range attendance.AllMessageKinds() {
		out.Messages = append(out.Messages, labelled{string(kind), kind.Label()})
	}
	for _, status := range attendance.AllLeaveStatuses() {
		out.Statuses = append(out.Statuses, string(status))
	}
	for day := time.Sunday; day <= time.Saturday; day++ {
		out.Weekdays = append(out.Weekdays, day.String())
	}

	s.store.Read(func(register *attendance.Register) {
		out.Params = register.Params
		out.OutOfDate = register.Params.OutOfDate()
		out.Roster = append(out.Roster, register.Roster...)
		out.Sites = append(out.Sites, register.Sites()...)
		out.Chain = register.Verify()
		applies, headcount, why := register.ServiceIncentiveLeaveApplies()
		out.SIL = silInfo{applies, headcount, why}
		for _, leave := range attendance.LeaveTypesFor(register.Params.Market) {
			out.Leaves = append(out.Leaves, labelled{string(leave), leave.Label()})
		}
	})
	if len(out.Sites) == 0 {
		out.Sites = []string{""}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleDay(w http.ResponseWriter, r *http.Request) {
	on, err := dateParam(r, "on", s.now().On)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	site, allSites := siteParam(r)
	var out attendance.DayBoard
	s.store.Read(func(register *attendance.Register) {
		out = register.Day(on, site, allSites)
	})
	writeJSON(w, http.StatusOK, out)
}

// monthParam reads the year and month, defaulting to the month we are in.
func (s *Server) monthParam(r *http.Request) (int, time.Month, error) {
	today := s.now().On
	year, month := today.Year, today.Month
	query := r.URL.Query()
	if raw := strings.TrimSpace(query.Get("year")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1900 || parsed > 2200 {
			return 0, 0, fmt.Errorf("%q is not a year this tool will work with", raw)
		}
		year = parsed
	}
	if raw := strings.TrimSpace(query.Get("month")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 || parsed > 12 {
			return 0, 0, fmt.Errorf("%q is not a month", raw)
		}
		month = time.Month(parsed)
	}
	return year, month, nil
}

func (s *Server) handleMonth(w http.ResponseWriter, r *http.Request) {
	year, month, err := s.monthParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	site, allSites := siteParam(r)
	var out attendance.MonthSheet
	s.store.Read(func(register *attendance.Register) {
		out = register.Month(year, month, site, allSites)
	})
	// The per-day detail is a month times a roster of rows and is only wanted
	// one person at a time, so it is dropped here unless a staff member was
	// asked for.
	wanted := attendance.NormaliseCode(r.URL.Query().Get("staff"))
	for i := range out.Rows {
		if out.Rows[i].Staff != wanted {
			out.Rows[i].Days = nil
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleLeave(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("staff")
	out := []attendance.LeaveRecord{}
	s.store.Read(func(register *attendance.Register) {
		out = append(out, register.Leave(code)...)
	})
	writeJSON(w, http.StatusOK, out)
}

type balancesResponse struct {
	Staff    string                    `json:"staff"`
	Year     int                       `json:"year"`
	Balances []attendance.LeaveBalance `json:"balances"`
	SIL      silInfo                   `json:"serviceIncentiveLeave"`
}

func (s *Server) handleBalances(w http.ResponseWriter, r *http.Request) {
	code := attendance.NormaliseCode(r.URL.Query().Get("staff"))
	if code == "" {
		writeError(w, http.StatusBadRequest, fmt.Errorf("which person's leave balance?"))
		return
	}
	year := s.now().On.Year
	if raw := strings.TrimSpace(r.URL.Query().Get("year")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1900 || parsed > 2200 {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a year", raw))
			return
		}
		year = parsed
	}
	out := balancesResponse{Staff: code, Year: year, Balances: []attendance.LeaveBalance{}}
	s.store.Read(func(register *attendance.Register) {
		out.Balances = append(out.Balances, register.LeaveBalances(code, year)...)
		applies, headcount, why := register.ServiceIncentiveLeaveApplies()
		out.SIL = silInfo{applies, headcount, why}
	})
	writeJSON(w, http.StatusOK, out)
}

type ledgerResponse struct {
	Entries    []attendance.Event    `json:"entries"`
	Total      int                   `json:"total"`
	Superseded []int                 `json:"superseded"`
	Chain      attendance.ChainCheck `json:"chain"`
}

func (s *Server) handleLedger(w http.ResponseWriter, r *http.Request) {
	limit := 60
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 || parsed > 100000 {
			writeError(w, http.StatusBadRequest, fmt.Errorf("%q is not a number of entries", raw))
			return
		}
		limit = parsed
	}
	code := r.URL.Query().Get("staff")
	out := ledgerResponse{Entries: []attendance.Event{}, Superseded: []int{}}
	s.store.Read(func(register *attendance.Register) {
		out.Entries = append(out.Entries, register.Recent(code, limit)...)
		out.Total = len(register.Events)
		out.Chain = register.Verify()
		for seq := range register.Superseded() {
			out.Superseded = append(out.Superseded, seq)
		}
	})
	writeJSON(w, http.StatusOK, out)
}

// handleMessages prepares one message, or the whole closing-time set. It
// builds text and a wa.me address and returns them; it sends nothing and
// fetches nothing. There is no code path from here to WhatsApp.
func (s *Server) handleMessages(w http.ResponseWriter, r *http.Request) {
	drafts, err := s.drafts(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"drafts": drafts, "sent": false})
}

func (s *Server) handleMessagesText(w http.ResponseWriter, r *http.Request) {
	drafts, err := s.drafts(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	heading := "WhatsApp messages prepared " + s.now().On.String()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="whatsapp-messages.txt"`)
	_, _ = io.WriteString(w, attendance.WriteDrafts(drafts, heading))
}

func (s *Server) drafts(r *http.Request) ([]attendance.Draft, error) {
	query := r.URL.Query()
	on, err := dateParam(r, "on", s.now().On)
	if err != nil {
		return nil, err
	}
	site, allSites := siteParam(r)
	code := query.Get("staff")
	// The address the check-in prompt tells staff to open. It is this
	// machine's own address as the browser reached it, which is the only
	// address that can be right, and it never leaves the local network.
	local := "http://" + r.Host + "/"

	var out []attendance.Draft
	var buildErr error
	s.store.Read(func(register *attendance.Register) {
		raw := strings.TrimSpace(query.Get("kind"))
		if raw == "" {
			out = register.DayDrafts(on, site, allSites, local)
			return
		}
		kind, err := attendance.ParseMessageKind(raw)
		if err != nil {
			buildErr = err
			return
		}
		var draft attendance.Draft
		switch kind {
		case attendance.RosterMessage:
			draft = register.RosterDraft(on, site, allSites)
		case attendance.MissingPunchMessage:
			draft, err = register.MissingPunchDraft(code, on)
		case attendance.AbsentQueryMessage:
			draft, err = register.AbsentQueryDraft(code, on)
		case attendance.CheckInPromptMessage:
			draft, err = register.CheckInPromptDraft(code, local)
		case attendance.LeaveDecisionMessage:
			seq, convErr := strconv.Atoi(strings.TrimSpace(query.Get("seq")))
			if convErr != nil {
				err = fmt.Errorf("%q is not a ledger entry number", query.Get("seq"))
				break
			}
			draft, err = register.LeaveDecisionDraft(seq)
		case attendance.MonthSummaryMessage:
			year, month, monthErr := s.monthParam(r)
			if monthErr != nil {
				err = monthErr
				break
			}
			draft, err = register.MonthSummaryDraft(code, year, month)
		}
		if err != nil {
			buildErr = err
			return
		}
		out = []attendance.Draft{draft}
	})
	return out, buildErr
}

func (s *Server) handleLedgerCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="attendance-log.csv"`)
	// The status line goes out with the first byte, so a write that fails
	// part-way can only stop. Nothing is lost: an export does not touch the
	// data file and the owner simply downloads it again.
	s.store.Read(func(register *attendance.Register) {
		_ = attendance.WriteLedgerCSV(w, register)
	})
}

func (s *Server) handleMonthCSV(w http.ResponseWriter, r *http.Request) {
	year, month, err := s.monthParam(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	site, allSites := siteParam(r)
	var sheet attendance.MonthSheet
	s.store.Read(func(register *attendance.Register) {
		sheet = register.Month(year, month, site, allSites)
	})
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="monthly-sheet.csv"`)
	_ = attendance.WriteMonthCSV(w, sheet)
}

func (s *Server) handleRosterCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="roster.csv"`)
	s.store.Read(func(register *attendance.Register) {
		_ = attendance.WriteRosterCSV(w, register)
	})
}

// ---------- writes ----------

type appendResponse struct {
	Event attendance.Event      `json:"event"`
	Chain attendance.ChainCheck `json:"chain"`
	Note  string                `json:"note"`
}

func (s *Server) handleAppend(w http.ResponseWriter, r *http.Request) {
	var in attendance.Event
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	now := s.now()
	var out appendResponse
	if err := s.store.Write(func(register *attendance.Register) error {
		saved, err := register.Append(in, now)
		if err != nil {
			return err
		}
		out.Event = saved
		out.Chain = register.Verify()
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	switch {
	case out.Event.BackDated():
		out.Note = fmt.Sprintf("Recorded as entry %d, and marked as written up %d day(s) after %s.",
			out.Event.Seq, out.Event.LateDays(), out.Event.On)
	case out.Event.Kind == attendance.Correction:
		out.Note = fmt.Sprintf("Recorded as entry %d. Entry %d stays in the register, marked as superseded.",
			out.Event.Seq, out.Event.Corrects)
	default:
		out.Note = fmt.Sprintf("Recorded as entry %d.", out.Event.Seq)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handlePutStaff(w http.ResponseWriter, r *http.Request) {
	var in attendance.Staff
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved attendance.Staff
	if err := s.store.Write(func(register *attendance.Register) error {
		var err error
		saved, err = register.PutStaff(in)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

type retireRequest struct {
	Staff   string          `json:"staff"`
	LastDay attendance.Date `json:"lastDay"`
}

func (s *Server) handleRetireStaff(w http.ResponseWriter, r *http.Request) {
	var in retireRequest
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var saved attendance.Staff
	if err := s.store.Write(func(register *attendance.Register) error {
		var err error
		saved, err = register.RetireStaff(in.Staff, in.LastDay)
		return err
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handlePutParams(w http.ResponseWriter, r *http.Request) {
	var in attendance.Params
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *attendance.Register) error {
		candidate := in.Normalise()
		if err := candidate.Validate(); err != nil {
			return err
		}
		register.Params = candidate
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

// handleTakeFigure takes one current figure in place of an out-of-date saved
// one, on the owner's say-so and nobody else's.
func (s *Server) handleTakeFigure(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(register *attendance.Register) error {
		updated, err := register.Params.TakeFigure(in.Key)
		if err != nil {
			return err
		}
		register.Params = updated
		return nil
	}); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	s.handleState(w, r)
}

type importResponse struct {
	Mode     string   `json:"mode"`
	People   int      `json:"people"`
	Warnings []string `json:"warnings"`
}

func (s *Server) handleImportRoster(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Errorf("that file is too large to import: %w", err))
		return
	}
	imported, warnings, err := attendance.ReadRosterCSV(strings.NewReader(string(body)))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}

	mode := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode")))
	if mode == "" {
		mode = "merge"
	}
	out := importResponse{Mode: mode, Warnings: warnings}
	if out.Warnings == nil {
		out.Warnings = []string{}
	}

	switch mode {
	case "replace":
		if err := s.store.ReplaceRoster(imported); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	case "merge":
		if err := s.store.Write(func(register *attendance.Register) error {
			for _, person := range imported {
				if _, err := register.PutStaff(person); err != nil {
					out.Warnings = append(out.Warnings, err.Error())
				}
			}
			return nil
		}); err != nil {
			writeError(w, http.StatusInternalServerError, err)
			return
		}
	default:
		writeError(w, http.StatusBadRequest, fmt.Errorf("mode %q is not \"merge\" or \"replace\"", mode))
		return
	}

	s.store.Read(func(register *attendance.Register) { out.People = len(register.Roster) })
	writeJSON(w, http.StatusOK, out)
}

// ---------- plumbing ----------

// dateParam reads a date from the query, falling back to a default when it is
// absent or empty.
func dateParam(r *http.Request, name string, fallback attendance.Date) (attendance.Date, error) {
	raw := r.URL.Query().Get(name)
	if strings.TrimSpace(raw) == "" {
		return fallback, nil
	}
	parsed, err := attendance.ParseDate(raw)
	if err != nil {
		return attendance.Date{}, err
	}
	if parsed.Zero() {
		return fallback, nil
	}
	return parsed, nil
}

// siteParam reads the branch being asked about. An absent site parameter means
// the whole firm; an explicitly empty one means the main premises, which is a
// different question, so the two are distinguished by presence.
func siteParam(r *http.Request) (site string, allSites bool) {
	values := r.URL.Query()
	if !values.Has("site") {
		return "", true
	}
	return strings.TrimSpace(values.Get("site")), false
}

func decodeBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
