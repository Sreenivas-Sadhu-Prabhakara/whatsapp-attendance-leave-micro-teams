package attendance

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

// This file prepares WhatsApp messages. It does not send them, and nothing in
// this repository can.
//
// There is no WhatsApp Business API client here, no webhook, no access token
// and no outbound request of any kind. What this tool produces is text: the
// message, ready to copy, and a wa.me address for the owner to click, which
// opens WhatsApp on their own machine or phone with the message typed into the
// box. They read it and they press send. The whole of the sending is theirs.
//
// That is a deliberate limit, not a missing feature. Sending from a server
// means a Business API account, a message template approved by Meta, a number
// that can be blocked, and somebody's staff roster sitting on a third party's
// infrastructure. None of that belongs in a tool for a nine-person shop, and
// all of it would break the promise that this register stays on one machine.

// MessageKind is one of the messages this tool knows how to write.
type MessageKind string

const (
	// RosterMessage is the day's roster, for the owner to send to themselves,
	// a supervisor or a group.
	RosterMessage MessageKind = "roster"
	// MissingPunchMessage asks a staff member for a check-out they did not
	// send.
	MissingPunchMessage MessageKind = "missing-punch"
	// AbsentQueryMessage asks a staff member why nothing was recorded.
	AbsentQueryMessage MessageKind = "absent-query"
	// CheckInPromptMessage tells a staff member how to check in.
	CheckInPromptMessage MessageKind = "check-in-prompt"
	// LeaveDecisionMessage tells a staff member the answer to a request.
	LeaveDecisionMessage MessageKind = "leave-decision"
	// MonthSummaryMessage gives a staff member their own month.
	MonthSummaryMessage MessageKind = "month-summary"
)

// AllMessageKinds is every message, in the order they are offered.
func AllMessageKinds() []MessageKind {
	return []MessageKind{RosterMessage, MissingPunchMessage, AbsentQueryMessage,
		CheckInPromptMessage, LeaveDecisionMessage, MonthSummaryMessage}
}

// Label is how a message kind reads in the picker.
func (k MessageKind) Label() string {
	switch k {
	case RosterMessage:
		return "The day's roster"
	case MissingPunchMessage:
		return "Ask for a missing check-out"
	case AbsentQueryMessage:
		return "Ask about an unrecorded day"
	case CheckInPromptMessage:
		return "How to check in"
	case LeaveDecisionMessage:
		return "The answer to a leave request"
	case MonthSummaryMessage:
		return "A month's summary for one person"
	}
	return string(k)
}

// ParseMessageKind reads a kind from the query string.
func ParseMessageKind(raw string) (MessageKind, error) {
	candidate := MessageKind(strings.ToLower(strings.TrimSpace(raw)))
	for _, kind := range AllMessageKinds() {
		if candidate == kind {
			return kind, nil
		}
	}
	return "", fmt.Errorf("%q is not a message this tool prepares", raw)
}

// Draft is a prepared message: who it is for, what it says, and the address
// that opens WhatsApp with it. Nothing has been sent.
type Draft struct {
	Kind MessageKind `json:"kind"`
	// To is the person's name, or "the owner" for a roster.
	To string `json:"to"`
	// Staff is their roster code, empty for a roster message.
	Staff string `json:"staff"`
	// Phone is the number in international form, or empty when the roster has
	// not got one.
	Phone string `json:"phone"`
	// Text is the message, ready to copy.
	Text string `json:"text"`
	// Link is the wa.me address, empty when there is no number. The owner
	// clicks it; this tool never fetches it.
	Link string `json:"link"`
	// Note explains anything the owner should know before sending.
	Note string `json:"note"`
}

// WaMeLink builds the wa.me address for a number and a message body.
//
// WhatsApp's own click-to-chat format is https://wa.me/<number>?text=<message>,
// where the number carries its country code and no plus, no brackets and no
// spaces. The text is percent-encoded. Anything else — a leading nought, a
// local number — opens a chat with the wrong person or with nobody, so
// NormalisePhone refuses it upstream rather than building a link that looks
// right and is not.
func WaMeLink(phone, text string) string {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, phone)
	if digits == "" {
		return ""
	}
	if text == "" {
		return "https://wa.me/" + digits
	}
	return "https://wa.me/" + digits + "?text=" + url.QueryEscape(text)
}

// bullet is one line of a message, kept short because it is read on a phone.
func bullet(parts ...string) string {
	return "• " + strings.Join(parts, " ")
}

// signature is the firm's name on the end of a message, when there is one.
func (r *Register) signature() string {
	if r.Params.Business == "" {
		return ""
	}
	return "\n\n— " + r.Params.Business
}

// RosterDraft writes the day's roster as a message. It goes to nobody by
// default: the owner copies it into whichever chat or group it belongs in.
func (r *Register) RosterDraft(on Date, site string, allSites bool) Draft {
	board := r.Day(on, site, allSites)
	where := "all sites"
	if !allSites {
		where = site
		if where == "" {
			where = "the main premises"
		}
	}

	lines := []string{fmt.Sprintf("Attendance for %s, %s (%s)",
		on.Weekday().String(), on, where)}

	groups := map[DayStatus][]string{}
	for _, row := range board.Rows {
		entry := row.Name
		switch row.Status {
		case Present:
			entry = fmt.Sprintf("%s  %s–%s  %s", row.Name, row.FirstIn, row.LastOut, row.Worked)
			if row.OvertimeMinutes > 0 {
				entry += fmt.Sprintf(" (+%s over)", HoursMinutes(row.OvertimeMinutes))
			}
		case Open:
			entry = fmt.Sprintf("%s  in at %s, no check-out yet", row.Name, row.FirstIn)
		case OnLeave:
			entry = fmt.Sprintf("%s  %s", row.Name, row.LeaveType.Label())
			if row.LeaveHalfDay {
				entry += " (half day)"
			}
		}
		groups[row.Status] = append(groups[row.Status], entry)
	}

	for _, status := range []DayStatus{Present, Open, OnLeave, Absent, RestDay} {
		if len(groups[status]) == 0 {
			continue
		}
		lines = append(lines, "", fmt.Sprintf("%s (%d)", status.Label(), len(groups[status])))
		for _, entry := range groups[status] {
			lines = append(lines, bullet(entry))
		}
	}
	if len(board.Rows) == 0 {
		lines = append(lines, "", "Nobody on the roster for this day.")
	} else {
		lines = append(lines, "", fmt.Sprintf("Total hours: %s", board.Worked))
	}

	return Draft{
		Kind: RosterMessage,
		To:   "whoever you send the roster to",
		Text: strings.Join(lines, "\n") + r.signature(),
		Note: "Copy this into the chat or group you keep the daily roster in. Nothing is sent from here.",
	}
}

// MissingPunchDraft asks somebody for the check-out they did not send.
func (r *Register) MissingPunchDraft(code string, on Date) (Draft, error) {
	person, found := r.Staff(code)
	if !found {
		return Draft{}, fmt.Errorf("%q is not on the roster", code)
	}
	row := r.DayRow(person, on)
	if row.Status != Open {
		return Draft{}, fmt.Errorf("%s has no missing check-out on %s: the day is %s", person.Name, on, row.Status.Label())
	}
	text := fmt.Sprintf(
		"Hello %s. Our register has you checking in at %s on %s but no check-out against it, so the day has no hours on it.\n\nWhat time did you finish? Reply with the time and I will record it — the entry will show that it was written up on %s.",
		person.Name, row.FirstIn, on, Today())
	return r.draftFor(MissingPunchMessage, person, text,
		"The reply you get goes in as a back-dated entry with the reason you type. The register marks it as written up late; it does not pretend it was recorded on the day."), nil
}

// AbsentQueryDraft asks about a day with nothing against it.
func (r *Register) AbsentQueryDraft(code string, on Date) (Draft, error) {
	person, found := r.Staff(code)
	if !found {
		return Draft{}, fmt.Errorf("%q is not on the roster", code)
	}
	row := r.DayRow(person, on)
	if row.Status != Absent {
		return Draft{}, fmt.Errorf("%s is not down as absent on %s: the day is %s", person.Name, on, row.Status.Label())
	}
	text := fmt.Sprintf(
		"Hello %s. There is nothing recorded against %s, %s, so our register is showing it as an absence.\n\nIf you were working, send me the times and where you were and I will put it in. If it was leave, send me the dates and the kind of leave and I will record the request.",
		person.Name, on.Weekday().String(), on)
	return r.draftFor(AbsentQueryMessage, person, text,
		"An absence here only means nothing was recorded. Ask before the sheet goes to payroll."), nil
}

// CheckInPromptDraft tells somebody how to check in and out. The link in it is
// the address of this tool on the owner's own network, which only works for
// somebody on that network — a shop's own wifi. Field staff send a message
// instead and the owner records it.
func (r *Register) CheckInPromptDraft(code string, localAddress string) (Draft, error) {
	person, found := r.Staff(code)
	if !found {
		return Draft{}, fmt.Errorf("%q is not on the roster", code)
	}
	shift := ""
	if person.ShiftStart.Set() {
		shift = fmt.Sprintf(" Your shift starts at %s.", person.ShiftStart)
	}
	text := fmt.Sprintf(
		"Hello %s. Here is how to mark your attendance.%s\n\nWhen you start, send a message saying:\n%s\n\nWhen you finish, send:\n%s\n\nAdd where you are if you are not at the usual place. If you are at the shop you can also open %s on the shop wifi and tick in and out there.",
		person.Name, shift,
		bullet("IN", "09:05", "— and where you are"),
		bullet("OUT", "18:10"),
		localAddress)
	return r.draftFor(CheckInPromptMessage, person, text,
		"The address works only for somebody on the same network as this machine. It is not on the internet and this tool does not put it there."), nil
}

// LeaveDecisionDraft tells somebody the answer to a leave request.
func (r *Register) LeaveDecisionDraft(requestSeq int) (Draft, error) {
	request, ok := r.Event(requestSeq)
	if !ok || request.Kind != LeaveRequest || request.Leave == nil {
		return Draft{}, fmt.Errorf("entry %d is not a leave request", requestSeq)
	}
	person, found := r.Staff(request.Staff)
	if !found {
		return Draft{}, fmt.Errorf("%q is not on the roster", request.Staff)
	}
	var record LeaveRecord
	for _, candidate := range r.Leave(person.Code) {
		if candidate.Seq == requestSeq {
			record = candidate
		}
	}
	if record.Seq == 0 {
		return Draft{}, fmt.Errorf("leave request %d has been superseded by a correction", requestSeq)
	}

	span := record.Span
	dates := span.From.String()
	if !span.To.Equal(span.From) {
		dates = fmt.Sprintf("%s to %s", span.From, span.To)
	}
	if span.HalfDay {
		dates += " (half day)"
	}

	var verdict string
	switch record.Status {
	case Approved:
		verdict = "That is approved."
	case Rejected:
		verdict = "I am not able to approve that."
	case Cancelled:
		verdict = "That request has been cancelled."
	default:
		verdict = "That is still with me; I have not decided yet."
	}
	note := ""
	if record.Note != "" {
		note = "\n\n" + record.Note
	}
	text := fmt.Sprintf("Hello %s. Your request for %s on %s.\n\n%s%s",
		person.Name, span.Type.Label(), dates, verdict, note)
	return r.draftFor(LeaveDecisionMessage, person, text,
		fmt.Sprintf("Ledger entry %d is the request; the decision is entry %d. Both stay in the register.", record.Seq, record.DecidedSeq)), nil
}

// MonthSummaryDraft gives one person their own month, which is the message
// that heads off most of the arguments at the end of it.
func (r *Register) MonthSummaryDraft(code string, year int, month time.Month) (Draft, error) {
	person, found := r.Staff(code)
	if !found {
		return Draft{}, fmt.Errorf("%q is not on the roster", code)
	}
	sheet := r.Month(year, month, person.Site, false)
	var row MonthRow
	for _, candidate := range sheet.Rows {
		if candidate.Staff == person.Code {
			row = candidate
		}
	}
	if row.Staff == "" {
		return Draft{}, fmt.Errorf("%s has nothing recorded in %s %d", person.Name, month, year)
	}

	lines := []string{
		fmt.Sprintf("%s — %s %d", person.Name, month.String(), year),
		"",
		bullet(fmt.Sprintf("Days present: %d of %d working days", row.PresentDays, row.Expected)),
	}
	if row.LeaveHalves > 0 {
		lines = append(lines, bullet(fmt.Sprintf("Leave: %s days", halvesText(row.LeaveHalves))))
	}
	if row.AbsentDays > 0 {
		lines = append(lines, bullet(fmt.Sprintf("Not recorded: %d days", row.AbsentDays)))
	}
	lines = append(lines, bullet("Hours worked: "+row.Worked))
	if row.OvertimeMinutes > 0 {
		lines = append(lines, bullet("Overtime: "+row.Overtime))
	}
	if row.RestDaysWorked > 0 {
		rest := fmt.Sprintf("Worked on %d weekly off(s): %s", row.RestDaysWorked, HoursMinutes(row.RestWorkedMinutes))
		if row.RestBeyondMinutes > 0 {
			rest += ", " + HoursMinutes(row.RestBeyondMinutes) + " of it past a normal day"
		}
		lines = append(lines, bullet(rest))
	}
	if row.NightMinutes > 0 {
		lines = append(lines, bullet("Night hours: "+HoursMinutes(row.NightMinutes)))
	}
	if row.LateDays > 0 {
		lines = append(lines, bullet(fmt.Sprintf("Late arrivals: %d, %s in all", row.LateDays, HoursMinutes(row.LateMinutes))))
	}
	if row.OpenDays > 0 {
		lines = append(lines, bullet(fmt.Sprintf("Days with no check-out: %d — please send me those times", row.OpenDays)))
	}
	if row.Priced {
		lines = append(lines, "", bullet("Comes to: "+row.Gross))
		lines = append(lines, "", "That is this register's arithmetic, not a pay slip. Tell me if anything is wrong before payroll goes.")
	} else {
		lines = append(lines, "", "Tell me if anything is wrong before payroll goes.")
	}

	note := "Send this before you run payroll, not after. It is cheaper to settle a disputed day now."
	if row.Priced && len(sheet.OutOfDate) > 0 {
		note = "Do not send this amount yet: it still uses out-of-date pay settings. See the notice at the top of the page. " + note
	}
	return r.draftFor(MonthSummaryMessage, person, strings.Join(lines, "\n"), note), nil
}

// halvesText renders half days as "3½" or "4".
func halvesText(halves int) string {
	whole := halves / 2
	if halves%2 == 0 {
		return fmt.Sprint(whole)
	}
	if whole == 0 {
		return "½"
	}
	return fmt.Sprintf("%d½", whole)
}

// draftFor wraps a body in the envelope, filling in the link when the roster
// has a number and saying so plainly when it has not.
func (r *Register) draftFor(kind MessageKind, person Staff, text, note string) Draft {
	draft := Draft{
		Kind:  kind,
		To:    person.Name,
		Staff: person.Code,
		Phone: person.Phone,
		Text:  text + r.signature(),
		Note:  note,
	}
	draft.Link = person.WaMe(draft.Text)
	if draft.Link == "" {
		draft.Note = "There is no WhatsApp number against " + person.Name +
			", so there is no link. Copy the message instead, or add the number on the roster screen. " + note
	}
	return draft
}

// DayDrafts is every message the day suggests: the roster, plus one for each
// person with a missing check-out or an unrecorded day. It is what the owner
// works through at closing time.
func (r *Register) DayDrafts(on Date, site string, allSites bool, localAddress string) []Draft {
	out := []Draft{r.RosterDraft(on, site, allSites)}
	board := r.Day(on, site, allSites)
	for _, row := range board.Rows {
		switch row.Status {
		case Open:
			if draft, err := r.MissingPunchDraft(row.Staff, on); err == nil {
				out = append(out, draft)
			}
		case Absent:
			if draft, err := r.AbsentQueryDraft(row.Staff, on); err == nil {
				out = append(out, draft)
			}
		}
	}
	_ = localAddress
	return out
}

// WriteDrafts renders drafts as a plain text file the owner can keep, print or
// paste from. The wa.me address is written out in full so it survives being
// copied into anything.
func WriteDrafts(drafts []Draft, heading string) string {
	var out strings.Builder
	out.WriteString(heading + "\n")
	out.WriteString(strings.Repeat("=", len(heading)) + "\n\n")
	out.WriteString("Prepared by the Open MSME attendance and leave register. Nothing here has\n")
	out.WriteString("been sent. Copy a message into WhatsApp, or open the address under it, read\n")
	out.WriteString("what it has typed into the box, and press send yourself.\n")
	for _, draft := range drafts {
		out.WriteString("\n" + strings.Repeat("-", 68) + "\n")
		out.WriteString("To:   " + draft.To)
		if draft.Phone != "" {
			out.WriteString("  (+" + draft.Phone + ")")
		}
		out.WriteString("\n")
		out.WriteString("What: " + draft.Kind.Label() + "\n")
		if draft.Link != "" {
			out.WriteString("Open: " + draft.Link + "\n")
		}
		out.WriteString("\n" + draft.Text + "\n")
		if draft.Note != "" {
			out.WriteString("\n[" + draft.Note + "]\n")
		}
	}
	return out.String()
}
