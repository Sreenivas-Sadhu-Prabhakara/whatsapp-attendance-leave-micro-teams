package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/whatsapp-attendance-leave-micro-teams/internal/attendance"
)

// testServer is the API over a fresh register with one staff member, on a
// fixed clock so that "today" is the same in every run.
func testServer(t *testing.T) *Server {
	t.Helper()
	store := tempStore(t)
	seed(t, store)
	ui := os.DirFS(t.TempDir())
	server := NewServer(store, ui)
	server.now = func() attendance.Clock {
		return attendance.Clock{
			On: attendance.MustParseDate("2026-03-03"),
			At: attendance.MustParseMinute("18:30"),
		}
	}
	return server
}

func call(t *testing.T, s *Server, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, target, reader)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.ServeHTTP(recorder, request)
	return recorder
}

func decodeInto(t *testing.T, recorder *httptest.ResponseRecorder, target any) {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), target); err != nil {
		t.Fatalf("could not read the response: %v\n%s", err, recorder.Body.String())
	}
}

func TestStateCarriesEverythingTheInterfaceNeeds(t *testing.T) {
	s := testServer(t)
	var state stateResponse
	decodeInto(t, call(t, s, "GET", "/api/state", ""), &state)

	if state.Today.String() != "2026-03-03" {
		t.Errorf("today = %s", state.Today)
	}
	if state.DataFile == "" {
		t.Error("the interface is not told where its data lives")
	}
	if len(state.Roster) != 1 || state.Roster[0].Code != "mila" {
		t.Errorf("roster = %+v", state.Roster)
	}
	if len(state.Markets) != 2 || len(state.Sources) != 4 || len(state.Messages) != 6 {
		t.Errorf("the dropdowns are incomplete: %d markets, %d sources, %d messages",
			len(state.Markets), len(state.Sources), len(state.Messages))
	}
	if len(state.Weekdays) != 7 {
		t.Errorf("%d weekdays", len(state.Weekdays))
	}
	if !state.Chain.Intact {
		t.Errorf("a fresh register reports a broken chain: %+v", state.Chain)
	}
	if state.SIL.Applies {
		t.Error("article 95 applied to a one-person establishment")
	}
	if state.MinReason != attendance.MinReasonLength {
		t.Errorf("minimum reason length = %d", state.MinReason)
	}
}

func TestSecurityHeadersAreSetOnEveryResponse(t *testing.T) {
	s := testServer(t)
	recorder := call(t, s, "GET", "/api/state", "")
	for header, want := range map[string]string{
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
		"Cache-Control":          "no-store",
	} {
		if got := recorder.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
}

func TestAPunchGoesInAndShowsUpOnTheDay(t *testing.T) {
	s := testServer(t)
	var saved appendResponse
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"in","staff":"mila","on":"2026-03-03","at":"08:05","source":"whatsapp","place":"Shop"}`), &saved)
	if saved.Event.Seq != 1 || saved.Event.RecordedOn.String() != "2026-03-03" {
		t.Fatalf("entry = %+v", saved.Event)
	}
	if !strings.Contains(saved.Note, "entry 1") {
		t.Errorf("note = %q", saved.Note)
	}

	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"out","staff":"mila","on":"2026-03-03","at":"17:35"}`), &saved)

	var board attendance.DayBoard
	decodeInto(t, call(t, s, "GET", "/api/day?on=2026-03-03", ""), &board)
	if len(board.Rows) != 1 || board.Rows[0].Status != attendance.Present {
		t.Fatalf("board = %+v", board)
	}
	if board.Rows[0].Worked != "9h 30m" {
		t.Errorf("worked = %q, want 9h 30m", board.Rows[0].Worked)
	}
	if board.Rows[0].LateMinutes != 0 {
		t.Errorf("late by %d minutes: 08:05 against an 08:00 start is inside the ten-minute grace period",
			board.Rows[0].LateMinutes)
	}
}

func TestAPunchWithNoTimeIsRefusedOverTheAPI(t *testing.T) {
	s := testServer(t)
	// The trust boundary: a request that leaves "at" out must not become a
	// punch at midnight.
	recorder := call(t, s, "POST", "/api/event", `{"kind":"in","staff":"mila","on":"2026-03-03"}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status %d: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "time on the clock") {
		t.Errorf("error = %s", recorder.Body.String())
	}
	// And a misspelt field is an error rather than a silently dropped value.
	if got := call(t, s, "POST", "/api/event",
		`{"kind":"in","staff":"mila","on":"2026-03-03","tme":"09:00"}`).Code; got != http.StatusBadRequest {
		t.Errorf("a misspelt field gave status %d", got)
	}
}

func TestBackDatingOverTheAPINeedsAReasonAndSaysSo(t *testing.T) {
	s := testServer(t)
	recorder := call(t, s, "POST", "/api/event",
		`{"kind":"in","staff":"mila","on":"2026-02-28","at":"08:00"}`)
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("a back-dated entry went in with no reason: %d %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "back-dated entry needs a reason") {
		t.Errorf("error = %s", recorder.Body.String())
	}

	var saved appendResponse
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"in","staff":"mila","on":"2026-02-28","at":"08:00","reason":"written up from the Saturday notebook"}`), &saved)
	if !saved.Event.BackDated() || saved.Event.LateDays() != 3 {
		t.Errorf("entry = %+v, want it marked three days late", saved.Event)
	}
	if !strings.Contains(saved.Note, "written up 3 day(s) after") {
		t.Errorf("note = %q, want it to say the entry is back-dated", saved.Note)
	}
}

func TestTheMessageEndpointPreparesAndNeverSends(t *testing.T) {
	s := testServer(t)
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"in","staff":"mila","on":"2026-03-03","at":"08:00"}`), &appendResponse{})

	var payload struct {
		Drafts []attendance.Draft `json:"drafts"`
		Sent   bool               `json:"sent"`
	}
	decodeInto(t, call(t, s, "GET", "/api/messages?kind=missing-punch&staff=mila&on=2026-03-03", ""), &payload)
	if payload.Sent {
		t.Fatal("the API claims a message was sent")
	}
	if len(payload.Drafts) != 1 {
		t.Fatalf("%d drafts, want 1", len(payload.Drafts))
	}
	draft := payload.Drafts[0]
	if !strings.HasPrefix(draft.Link, "https://wa.me/639171234567?text=") {
		t.Errorf("link = %q", draft.Link)
	}
	if !strings.Contains(draft.Text, "08:00") {
		t.Errorf("text = %q", draft.Text)
	}

	// The whole closing-time set, with no kind given.
	decodeInto(t, call(t, s, "GET", "/api/messages?on=2026-03-03", ""), &payload)
	if len(payload.Drafts) != 2 {
		t.Errorf("%d drafts, want the roster plus the chase", len(payload.Drafts))
	}

	// And the downloadable file.
	recorder := call(t, s, "GET", "/api/messages.txt?on=2026-03-03", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status %d", recorder.Code)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "Nothing here has") || !strings.Contains(body, "https://wa.me/") {
		t.Errorf("the file does not read as prepared-not-sent:\n%s", body)
	}
	if got := recorder.Header().Get("Content-Disposition"); !strings.Contains(got, "whatsapp-messages.txt") {
		t.Errorf("Content-Disposition = %q", got)
	}
}

func TestLeaveFlowsThroughTheAPI(t *testing.T) {
	s := testServer(t)
	var request appendResponse
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"leave-request","staff":"mila","on":"2026-03-03","source":"whatsapp",
		  "leave":{"type":"vacation","from":"2026-03-10","to":"2026-03-12","note":"sister's wedding"}}`), &request)

	var records []attendance.LeaveRecord
	decodeInto(t, call(t, s, "GET", "/api/leave?staff=mila", ""), &records)
	if len(records) != 1 || records[0].Status != attendance.Requested {
		t.Fatalf("records = %+v", records)
	}

	body := `{"kind":"leave-decision","staff":"mila","on":"2026-03-03",
	          "decision":{"requestSeq":` + itoa(request.Event.Seq) + `,"status":"approved","note":"Take it"}}`
	decodeInto(t, call(t, s, "POST", "/api/event", body), &appendResponse{})

	decodeInto(t, call(t, s, "GET", "/api/leave?staff=mila", ""), &records)
	if records[0].Status != attendance.Approved {
		t.Fatalf("status = %s", records[0].Status)
	}

	var balances balancesResponse
	decodeInto(t, call(t, s, "GET", "/api/balances?staff=mila&year=2026", ""), &balances)
	found := false
	for _, balance := range balances.Balances {
		if balance.Type == attendance.Vacation {
			found = true
			if balance.ApprovedHalves != 6 {
				t.Errorf("approved = %d halves, want 6", balance.ApprovedHalves)
			}
		}
	}
	if !found {
		t.Errorf("balances = %+v, want a vacation row", balances.Balances)
	}
	if got := call(t, s, "GET", "/api/balances", "").Code; got != http.StatusBadRequest {
		t.Errorf("asking for nobody's balance gave status %d", got)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	return digits
}

func TestTheMonthEndpointDropsTheDayDetailUnlessAskedFor(t *testing.T) {
	s := testServer(t)
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"in","staff":"mila","on":"2026-03-03","at":"08:00"}`), &appendResponse{})
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"out","staff":"mila","on":"2026-03-03","at":"16:00"}`), &appendResponse{})

	var sheet attendance.MonthSheet
	decodeInto(t, call(t, s, "GET", "/api/month?year=2026&month=3", ""), &sheet)
	if len(sheet.Rows) != 1 || sheet.Rows[0].PresentDays != 1 {
		t.Fatalf("sheet = %+v", sheet.Rows)
	}
	if sheet.Rows[0].Days != nil {
		t.Error("the day-by-day detail came back for a roster nobody asked about")
	}
	if sheet.Gross != "PHP 610.00" {
		t.Errorf("gross = %q, want PHP 610.00", sheet.Gross)
	}

	decodeInto(t, call(t, s, "GET", "/api/month?year=2026&month=3&staff=mila", ""), &sheet)
	if len(sheet.Rows[0].Days) != 31 {
		t.Errorf("%d days of detail, want all of March", len(sheet.Rows[0].Days))
	}

	for _, target := range []string{"/api/month?year=1800", "/api/month?month=13", "/api/month?month=zero"} {
		if got := call(t, s, "GET", target, "").Code; got != http.StatusBadRequest {
			t.Errorf("%s gave status %d", target, got)
		}
	}
}

func TestTheExportsComeOutAsFiles(t *testing.T) {
	s := testServer(t)
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"in","staff":"mila","on":"2026-03-03","at":"08:00","place":"Shop"}`), &appendResponse{})

	for _, c := range []struct{ target, filename, contains string }{
		{"/api/ledger.csv", "attendance-log.csv", "chain_intact=true"},
		{"/api/month.csv?year=2026&month=3", "monthly-sheet.csv", "March 2026"},
		{"/api/roster.csv", "roster.csv", "mila"},
	} {
		recorder := call(t, s, "GET", c.target, "")
		if recorder.Code != http.StatusOK {
			t.Errorf("%s gave status %d", c.target, recorder.Code)
			continue
		}
		if got := recorder.Header().Get("Content-Disposition"); !strings.Contains(got, c.filename) {
			t.Errorf("%s offered %q, want %s", c.target, got, c.filename)
		}
		if !strings.Contains(recorder.Body.String(), c.contains) {
			t.Errorf("%s does not contain %q:\n%s", c.target, c.contains, recorder.Body.String())
		}
	}
}

func TestTheRosterIsImportedFromACSV(t *testing.T) {
	s := testServer(t)
	file := strings.Join([]string{
		"code,name,phone,market,site,joined_on,shift_start,weekly_off,daily_wage",
		"ariel,Ariel Santos,639181112222,PH,shop,2026-01-05,09:00,sunday,750.00",
		"bad,Bad Row,09171234567,PH,shop,2026-01-05,09:00,sunday,750.00",
	}, "\n")

	var report importResponse
	decodeInto(t, call(t, s, "POST", "/api/roster.csv?mode=merge", file), &report)
	if report.People != 3 {
		t.Errorf("%d people on the roster, want the original plus both rows", report.People)
	}
	if len(report.Warnings) == 0 {
		t.Error("the local phone number came in with no warning")
	}
	// The row came in, but without the unusable number: a bad phone costs the
	// number, not the person.
	var state stateResponse
	decodeInto(t, call(t, s, "GET", "/api/state", ""), &state)
	for _, person := range state.Roster {
		if person.Code == "bad" && person.Phone != "" {
			t.Errorf("a local number came in as %q", person.Phone)
		}
	}

	if got := call(t, s, "POST", "/api/roster.csv?mode=sideways", file).Code; got != http.StatusBadRequest {
		t.Errorf("an unknown mode gave status %d", got)
	}
	if got := call(t, s, "POST", "/api/roster.csv", "date,amount\n2026-01-01,5").Code; got != http.StatusBadRequest {
		t.Errorf("a file that is not a roster gave status %d", got)
	}
}

func TestSettingsAreValidatedBeforeTheyAreSaved(t *testing.T) {
	s := testServer(t)
	// A premium typed as 25 instead of 2500 is a quarter of one per cent, and
	// the field says so — but a negative one is refused outright.
	if got := call(t, s, "PUT", "/api/params",
		`{"market":"PH","normalMinutes":480,"weeklyMinutes":2880,"graceMinutes":10,
		  "overtimeBasisPoints":-5,"restDayOvertimeBasisPoints":3000,"nightBasisPoints":1000,
		  "nightStart":"22:00","nightEnd":"06:00","currency":"PHP","retentionYears":3}`).Code; got != http.StatusBadRequest {
		t.Errorf("a negative premium gave status %d", got)
	}

	var state stateResponse
	decodeInto(t, call(t, s, "PUT", "/api/params",
		`{"market":"IN","business":"Nair Electricals","normalMinutes":540,"weeklyMinutes":3240,
		  "graceMinutes":15,"overtimeBasisPoints":10000,"restDayOvertimeBasisPoints":10000,
		  "nightBasisPoints":0,"nightStart":"22:00","nightEnd":"06:00","currency":"INR",
		  "retentionYears":3,"headcount":8}`), &state)
	if state.Params.Market != attendance.India || state.Params.NormalMinutes != 540 {
		t.Errorf("params = %+v", state.Params)
	}
	if state.Params.Business != "Nair Electricals" {
		t.Errorf("business = %q", state.Params.Business)
	}
}

func TestRetireIsHowSomebodyLeaves(t *testing.T) {
	s := testServer(t)
	var person attendance.Staff
	decodeInto(t, call(t, s, "POST", "/api/staff/retire",
		`{"staff":"mila","lastDay":"2026-03-31"}`), &person)
	if person.LeftOn.String() != "2026-03-31" {
		t.Errorf("left on %s", person.LeftOn)
	}
	if got := call(t, s, "POST", "/api/staff/retire", `{"staff":"nobody","lastDay":"2026-03-31"}`).Code; got != http.StatusBadRequest {
		t.Errorf("retiring a stranger gave status %d", got)
	}
}

func TestAStaffRowGoesInThroughTheAPI(t *testing.T) {
	s := testServer(t)
	var person attendance.Staff
	decodeInto(t, call(t, s, "PUT", "/api/staff",
		`{"code":"Ben Cruz","name":"Ben Cruz","phone":"+63 918 777 1111","market":"PH",
		  "site":"van","field":true,"joinedOn":"2026-02-01","shiftStart":"07:30",
		  "weeklyOff":0,"secondOff":-1,"dailyWageMinor":80000}`), &person)
	if person.Code != "ben-cruz" {
		t.Errorf("code = %q, want it normalised", person.Code)
	}
	if person.Phone != "639187771111" {
		t.Errorf("phone = %q, want the punctuation stripped", person.Phone)
	}
	if got := call(t, s, "PUT", "/api/staff", `{"code":"x","name":"X","market":"US"}`).Code; got != http.StatusBadRequest {
		t.Errorf("an unknown market gave status %d", got)
	}
	// A row with no shift must not arrive claiming a midnight start.
	var plain attendance.Staff
	decodeInto(t, call(t, s, "PUT", "/api/staff", `{"code":"nina","name":"Nina","market":"IN"}`), &plain)
	if plain.ShiftStart.Set() {
		t.Errorf("shift start = %s, want nothing", plain.ShiftStart)
	}
	if plain.SecondOff != attendance.NoSecondOff {
		t.Errorf("second off = %d, want a six-day week", plain.SecondOff)
	}
}

func TestTheLedgerEndpointShowsCorrectionsAndTheChain(t *testing.T) {
	s := testServer(t)
	var saved appendResponse
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"out","staff":"mila","on":"2026-03-03","at":"17:00"}`), &saved)
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"correction","staff":"mila","on":"2026-03-03","corrects":`+itoa(saved.Event.Seq)+
			`,"reason":"typed 17:00, she left at 18:15"}`), &saved)
	if !strings.Contains(saved.Note, "stays in the register") {
		t.Errorf("note = %q, want it to say the entry is kept", saved.Note)
	}

	var ledger ledgerResponse
	decodeInto(t, call(t, s, "GET", "/api/ledger?limit=10", ""), &ledger)
	if ledger.Total != 2 || len(ledger.Entries) != 2 {
		t.Fatalf("ledger = %+v", ledger)
	}
	if ledger.Entries[0].Seq != 2 {
		t.Errorf("the newest entry is %d, want the correction first", ledger.Entries[0].Seq)
	}
	if len(ledger.Superseded) != 1 || ledger.Superseded[0] != 1 {
		t.Errorf("superseded = %v, want entry 1", ledger.Superseded)
	}
	if !ledger.Chain.Intact {
		t.Errorf("chain = %+v", ledger.Chain)
	}
	if got := call(t, s, "GET", "/api/ledger?limit=nope", "").Code; got != http.StatusBadRequest {
		t.Errorf("a bad limit gave status %d", got)
	}
}

func TestABadDateIsRefusedEverywhereItIsTaken(t *testing.T) {
	s := testServer(t)
	for _, target := range []string{
		"/api/day?on=2026-02-30",
		"/api/messages?on=not-a-date",
	} {
		if got := call(t, s, "GET", target, "").Code; got != http.StatusBadRequest {
			t.Errorf("%s gave status %d, want 400", target, got)
		}
	}
	// An absent date falls back to today rather than erroring.
	if got := call(t, s, "GET", "/api/day", "").Code; got != http.StatusOK {
		t.Errorf("no date at all gave status %d", got)
	}
}

func TestTheSiteFilterDistinguishesAbsentFromEmpty(t *testing.T) {
	s := testServer(t)
	decodeInto(t, call(t, s, "PUT", "/api/staff",
		`{"code":"ben","name":"Ben","market":"PH","site":"","weeklyOff":0,"secondOff":-1}`), &attendance.Staff{})

	var board attendance.DayBoard
	decodeInto(t, call(t, s, "GET", "/api/day?on=2026-03-03", ""), &board)
	if len(board.Rows) != 2 {
		t.Errorf("no site parameter gave %d rows, want the whole firm", len(board.Rows))
	}
	decodeInto(t, call(t, s, "GET", "/api/day?on=2026-03-03&site=", ""), &board)
	if len(board.Rows) != 1 || board.Rows[0].Staff != "ben" {
		t.Errorf("an empty site gave %+v, want only the main premises", board.Rows)
	}
}

func TestTheClockUsedForStampsIsTheServersOwn(t *testing.T) {
	// The API has no way to set the recorded-at stamp, which is the point:
	// the register says when it was written, not when somebody claims.
	s := testServer(t)
	var saved appendResponse
	decodeInto(t, call(t, s, "POST", "/api/event",
		`{"kind":"in","staff":"mila","on":"2026-03-03","at":"08:00","recordedOn":"2020-01-01","seq":99}`), &saved)
	if saved.Event.RecordedOn.String() != "2026-03-03" {
		t.Errorf("recorded on %s, want the server's own date", saved.Event.RecordedOn)
	}
	if saved.Event.Seq != 1 {
		t.Errorf("seq = %d, want the register's own number", saved.Event.Seq)
	}
	if saved.Event.RecordedAt != attendance.MustParseMinute("18:30") {
		t.Errorf("recorded at %s, want the server's own time", saved.Event.RecordedAt)
	}
}

func TestTheIndexIsServedFromTheBinary(t *testing.T) {
	// The real interface is embedded; here it is a temporary directory, so
	// this checks the route exists and serves what is in it rather than
	// falling through to the API.
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/index.html", []byte("<!DOCTYPE html><title>x</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := tempStore(t)
	s := NewServer(store, os.DirFS(dir))
	s.now = func() attendance.Clock { return attendance.Clock{On: attendance.Today(), At: 600} }
	recorder := call(t, s, "GET", "/", "")
	if recorder.Code != http.StatusOK || !strings.Contains(recorder.Body.String(), "<title>x</title>") {
		t.Errorf("status %d body %q", recorder.Code, recorder.Body.String())
	}
}

func TestTheMonthSummaryMessageIsPreparedForOnePerson(t *testing.T) {
	s := testServer(t)
	for _, punch := range []string{
		`{"kind":"in","staff":"mila","on":"2026-03-02","at":"08:00","reason":"written up from the notebook"}`,
		`{"kind":"out","staff":"mila","on":"2026-03-02","at":"16:00","reason":"written up from the notebook"}`,
	} {
		decodeInto(t, call(t, s, "POST", "/api/event", punch), &appendResponse{})
	}
	var payload struct {
		Drafts []attendance.Draft `json:"drafts"`
	}
	decodeInto(t, call(t, s, "GET", "/api/messages?kind=month-summary&staff=mila&year=2026&month=3", ""), &payload)
	if len(payload.Drafts) != 1 {
		t.Fatalf("%d drafts", len(payload.Drafts))
	}
	if !strings.Contains(payload.Drafts[0].Text, "March 2026") {
		t.Errorf("text = %q", payload.Drafts[0].Text)
	}
	if got := call(t, s, "GET", "/api/messages?kind=teleport&staff=mila", "").Code; got != http.StatusBadRequest {
		t.Errorf("an unknown message kind gave status %d", got)
	}
	if got := call(t, s, "GET", "/api/messages?kind=leave-decision&seq=nope", "").Code; got != http.StatusBadRequest {
		t.Errorf("a bad entry number gave status %d", got)
	}
}

func TestTheCheckInPromptNamesThisMachinesAddress(t *testing.T) {
	s := testServer(t)
	var payload struct {
		Drafts []attendance.Draft `json:"drafts"`
	}
	decodeInto(t, call(t, s, "GET", "/api/messages?kind=check-in-prompt&staff=mila", ""), &payload)
	text := payload.Drafts[0].Text
	if !strings.Contains(text, "http://example.com/") {
		// httptest's default host; the point is that it is the host the
		// browser reached, not a hard-coded address.
		t.Errorf("text does not carry the local address:\n%s", text)
	}
	if !strings.Contains(text, "08:00") {
		t.Errorf("the prompt does not state the shift:\n%s", text)
	}
}

// A sanity check that the register the tests drive is the one the tool ships:
// an eight-hour Philippine day with article 87's premium on top.
func TestTheDefaultsAreTheOnesDocumented(t *testing.T) {
	ph := attendance.DefaultParams(attendance.Philippines)
	if ph.NormalMinutes != 8*60 {
		t.Errorf("a normal day is %d minutes", ph.NormalMinutes)
	}
	if ph.NightStart != attendance.MustParseMinute("22:00") || ph.NightEnd != attendance.MustParseMinute("06:00") {
		t.Errorf("the night window is %s to %s, want 22:00 to 06:00", ph.NightStart, ph.NightEnd)
	}
	// The settings screen fills in the market that is picked, not the saved one.
	var state stateResponse
	decodeInto(t, call(t, testServer(t), "GET", "/api/state", ""), &state)
	for _, market := range attendance.AllMarkets() {
		if state.Defaults[market] != attendance.DefaultParams(market) {
			t.Errorf("the %s defaults served are %+v", market, state.Defaults[market])
		}
	}
	if time.Duration(ph.WeeklyMinutes)*time.Minute != 48*time.Hour {
		t.Errorf("a working week is %d minutes", ph.WeeklyMinutes)
	}
}

// A register saved by the version published before 22 December 2026 has neither
// of the two newer pay settings. It must open, come to the same money, keep a
// chain that verifies, and change only when the owner takes a figure.
func TestARegisterSavedBeforeTheLawUpdateKeepsItsAmounts(t *testing.T) {
	s := testServer(t)
	for _, body := range []string{
		`{"kind":"in","staff":"mila","on":"2026-03-01","at":"14:00","source":"owner","reason":"from the notebook"}`,
		`{"kind":"out","staff":"mila","on":"2026-03-01","at":"01:00","source":"owner","reason":"from the notebook"}`,
	} {
		if got := call(t, s, "POST", "/api/event", body); got.Code >= 300 {
			t.Fatalf("entry refused: %d %s", got.Code, got.Body)
		}
	}
	raw, err := os.ReadFile(s.store.Path())
	if err != nil {
		t.Fatal(err)
	}
	old := regexp.MustCompile(`(?m)^.*"(restDayBeyondBasisPoints|nightOnHourRate)".*\n`).ReplaceAll(raw, nil)
	if len(old) == len(raw) {
		t.Fatal("the newer settings were not in the file to take out")
	}
	path := filepath.Join(t.TempDir(), "old.json")
	if err := os.WriteFile(path, old, 0o600); err != nil {
		t.Fatal(err)
	}
	if s.store, err = OpenStore(path); err != nil {
		t.Fatal(err)
	}

	month := func() attendance.MonthSheet {
		var sheet attendance.MonthSheet
		decodeInto(t, call(t, s, "GET", "/api/month?year=2026&month=3", ""), &sheet)
		return sheet
	}
	// Eleven hours at 130% = 109038, and 10% of three plain hours = 2288:
	// what the published version came to.
	before := month()
	if before.GrossMinor != 111326 || len(before.OutOfDate) != 2 || !before.Chain.Intact {
		t.Fatalf("gross %d, %d out of date, chain intact %t; want 111326, 2, true",
			before.GrossMinor, len(before.OutOfDate), before.Chain.Intact)
	}

	// The message with that amount in it warns the owner before it is sent.
	message := func() string {
		return call(t, s, "GET", "/api/messages?kind=month-summary&staff=mila&year=2026&month=3", "").Body.String()
	}
	if got := message(); !strings.Contains(got, "Do not send this amount yet") {
		t.Errorf("the month message does not warn about the old figures: %s", got)
	}

	if got := call(t, s, "POST", "/api/params/take", `{"key":"nonsense"}`); got.Code != 400 {
		t.Errorf("an unknown figure gave status %d", got.Code)
	}
	for _, key := range []string{"rest-day-beyond", "night-on-hour-rate"} {
		if got := call(t, s, "POST", "/api/params/take", `{"key":"`+key+`"}`); got.Code != 200 {
			t.Fatalf("taking %s: %d %s", key, got.Code, got.Body)
		}
	}
	if got := message(); strings.Contains(got, "Do not send") || !strings.Contains(got, "3h 00m of it past a normal day") {
		t.Errorf("the warning outlived the old figures, or the long rest day is not named: %s", got)
	}
	// 8 h at 130% + 3 h at 169% = 117959, and 10% of three hours at 169% = 3866.
	after := month()
	if after.GrossMinor != 117959+3866 || len(after.OutOfDate) != 0 || !after.Chain.Intact {
		t.Errorf("gross %d, %d out of date, chain intact %t; want 121825, 0, true",
			after.GrossMinor, len(after.OutOfDate), after.Chain.Intact)
	}
}
