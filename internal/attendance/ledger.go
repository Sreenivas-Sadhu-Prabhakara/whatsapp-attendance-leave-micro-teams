package attendance

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// EventKind is what an entry in the ledger says happened.
type EventKind string

const (
	// CheckIn and CheckOut are the punches.
	CheckIn  EventKind = "in"
	CheckOut EventKind = "out"
	// LeaveRequest is somebody asking for leave; LeaveDecision is the owner
	// answering. Both are entries in the same ledger so the order of events is
	// one order and not two.
	LeaveRequest  EventKind = "leave-request"
	LeaveDecision EventKind = "leave-decision"
	// Correction supersedes an earlier entry without removing it.
	Correction EventKind = "correction"
	// Note is the owner recording something against a day — a half-day sent
	// home, a site visit, a dispute.
	Note EventKind = "note"
)

// AllEventKinds is every kind, for a dropdown and for validation.
func AllEventKinds() []EventKind {
	return []EventKind{CheckIn, CheckOut, LeaveRequest, LeaveDecision, Correction, Note}
}

// ParseEventKind reads a kind from a form or a CSV.
func ParseEventKind(raw string) (EventKind, error) {
	candidate := EventKind(strings.ToLower(strings.TrimSpace(raw)))
	for _, kind := range AllEventKinds() {
		if candidate == kind {
			return kind, nil
		}
	}
	return "", fmt.Errorf("%q is not an entry this register keeps", raw)
}

// Source is where an entry came from. It is recorded because an entry the
// owner typed and an entry the staff member sent are different evidence, and a
// register that blurs them is worth less when it is questioned.
type Source string

const (
	// FromWhatsApp is a message the staff member sent, transcribed by the
	// owner. This tool reads no messages: somebody typed it in from the chat.
	FromWhatsApp Source = "whatsapp"
	// FromLink is the staff member filling in the check-in page themselves on
	// the same local network.
	FromLink Source = "link"
	// FromOwner is the owner entering it on the staff member's behalf.
	FromOwner Source = "owner"
	// FromImport is a row brought in from a spreadsheet.
	FromImport Source = "import"
)

// AllSources is every source, for a dropdown.
func AllSources() []Source { return []Source{FromWhatsApp, FromLink, FromOwner, FromImport} }

// ParseSource reads a source from a form or a CSV.
func ParseSource(raw string) (Source, error) {
	candidate := Source(strings.ToLower(strings.TrimSpace(raw)))
	if candidate == "" {
		return FromOwner, nil
	}
	for _, source := range AllSources() {
		if candidate == source {
			return source, nil
		}
	}
	return "", fmt.Errorf("%q is not a source: use whatsapp, link, owner or import", raw)
}

// Label is how a source is described on screen.
func (s Source) Label() string {
	switch s {
	case FromWhatsApp:
		return "sent on WhatsApp"
	case FromLink:
		return "entered by the staff member"
	case FromOwner:
		return "entered by the owner"
	case FromImport:
		return "imported from a sheet"
	}
	return string(s)
}

// Event is one entry in the register. Entries are only ever appended: there is
// no method on this package that edits or deletes one, because an attendance
// and leave register is an employment record, and a record that can be quietly
// rewritten is not a record. A mistake is fixed by appending a Correction that
// names the entry it supersedes and says why.
type Event struct {
	// Seq is the position in the ledger, from one, assigned on append and
	// never reused.
	Seq int `json:"seq"`
	// Kind is what happened.
	Kind EventKind `json:"kind"`
	// Staff is the code of the person it is about.
	Staff string `json:"staff"`
	// On is the working day the entry belongs to.
	On Date `json:"on"`
	// At is the clock time of a punch. Unset on a leave entry or a note.
	At Minute `json:"at"`

	// RecordedOn and RecordedAt are when the entry was appended, taken from
	// the machine's clock rather than from the form. The pair of them against
	// On is what makes a back-dated entry visible instead of silent.
	RecordedOn Date   `json:"recordedOn"`
	RecordedAt Minute `json:"recordedAt"`

	// Source is where the entry came from.
	Source Source `json:"source"`
	// Place is the location stamp exactly as the staff member gave it: a
	// site name, a landmark, or a pair of coordinates they pasted from their
	// phone. This tool never asks a device for a position and never looks one
	// up.
	Place string `json:"place"`
	// PhotoRef is where a selfie is kept on the owner's own machine — a path
	// or a note. No image is ever stored in this register or uploaded
	// anywhere.
	PhotoRef string `json:"photoRef"`

	// Reason explains a late entry or a correction. It is required for both.
	Reason string `json:"reason"`
	// Corrects is the Seq of the entry a correction supersedes.
	Corrects int `json:"corrects"`

	// Leave carries the dates of a leave request.
	Leave *LeaveSpan `json:"leave,omitempty"`
	// Decision carries the answer to one.
	Decision *LeaveDecisionBody `json:"decision,omitempty"`

	// Text is the body of a note.
	Text string `json:"text"`

	// Chain is the hash of this entry and every entry before it. A hand edit
	// to the data file leaves the chain broken from that entry onwards, which
	// the tool reports rather than hiding.
	Chain string `json:"chain"`
}

// UnmarshalJSON decodes an entry with the absent clock time, not midnight, as
// the starting value for At.
//
// Go's zero value for Minute is 00:00, which is a real time on a night shift.
// A request that leaves "at" out altogether would otherwise arrive as a punch
// at midnight and be accepted as one, which is how a register quietly acquires
// hours nobody worked. Pre-seeding At to the absent time makes the omission
// visible, and Append then refuses the punch for having no time on it.
//
// The inner decode keeps DisallowUnknownFields, so a misspelt field in a
// request is still an error rather than a silently dropped value.
func (e *Event) UnmarshalJSON(raw []byte) error {
	type wire Event // a distinct type, so this method is not called again
	shadow := wire{At: NoMinute, RecordedAt: NoMinute}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&shadow); err != nil {
		return err
	}
	*e = Event(shadow)
	return nil
}

// LateDays is how many days before the day it was recorded the entry is for.
// Nought is same-day. A positive number is a back-dated entry, which this
// register will take — somebody has to be able to write up Saturday on Monday —
// but never silently: it carries a reason and the sheet marks it.
func (e Event) LateDays() int {
	if e.On.Zero() || e.RecordedOn.Zero() {
		return 0
	}
	days := DaysBetween(e.On, e.RecordedOn)
	if days < 0 {
		return 0
	}
	return days
}

// BackDated reports whether the entry was written up after the day it is for.
func (e Event) BackDated() bool { return e.LateDays() > 0 }

// Punch reports whether the entry is a check-in or a check-out.
func (e Event) Punch() bool { return e.Kind == CheckIn || e.Kind == CheckOut }

// canonical is the text the chain hashes: every field that carries meaning,
// in a fixed order, with the previous entry's chain on the front. Adding a
// field to Event without adding it here would leave that field unprotected,
// which is why the test asserts the shape of this string.
func (e Event) canonical(previous string) string {
	var leave, decision string
	if e.Leave != nil {
		leave = fmt.Sprintf("%s|%s|%s|%t", e.Leave.Type, e.Leave.From, e.Leave.To, e.Leave.HalfDay)
	}
	if e.Decision != nil {
		decision = fmt.Sprintf("%d|%s|%s", e.Decision.RequestSeq, e.Decision.Status, e.Decision.Note)
	}
	return strings.Join([]string{
		previous,
		fmt.Sprint(e.Seq),
		string(e.Kind),
		e.Staff,
		e.On.String(),
		e.At.String(),
		e.RecordedOn.String(),
		e.RecordedAt.String(),
		string(e.Source),
		e.Place,
		e.PhotoRef,
		e.Reason,
		fmt.Sprint(e.Corrects),
		leave,
		decision,
		e.Text,
	}, "\x1f")
}

// chainOf is the hash of an entry given the one before it.
func chainOf(e Event, previous string) string {
	sum := sha256.Sum256([]byte(e.canonical(previous)))
	return hex.EncodeToString(sum[:])
}

// Clock is the present moment, passed in so that the tests are not at the
// mercy of the machine's calendar. The server passes the real clock.
type Clock struct {
	On Date
	At Minute
}

// SystemClock reads this machine's own date and time.
func SystemClock() Clock { return Clock{On: Today(), At: Now()} }

// Append adds an entry to the ledger. It is the only way in.
//
// The rules it enforces are the ones that make the register worth keeping:
//
//   - the sequence number and the recorded-at stamp come from here, not from
//     the caller, so neither can be dressed up;
//   - an entry for a day that has not happened yet is refused outright;
//   - an entry for a day already past is accepted and marked, and will not go
//     in without a reason — this is the no-silent-back-dating rule;
//   - a correction has to name an entry that exists, for the same person, and
//     has to say why;
//   - nothing is ever removed, so a correction supersedes rather than replaces.
func (r *Register) Append(in Event, now Clock) (Event, error) {
	if now.On.Zero() {
		return Event{}, fmt.Errorf("the register needs to know today's date to record anything")
	}
	kind, err := ParseEventKind(string(in.Kind))
	if err != nil {
		return Event{}, err
	}
	source, err := ParseSource(string(in.Source))
	if err != nil {
		return Event{}, err
	}

	code := NormaliseCode(in.Staff)
	person, found := r.Staff(code)
	if !found {
		return Event{}, fmt.Errorf("%q is not on the roster: add the person first", in.Staff)
	}

	out := Event{
		Kind:       kind,
		Staff:      code,
		On:         in.On,
		At:         in.At,
		RecordedOn: now.On,
		RecordedAt: now.At,
		Source:     source,
		Place:      strings.TrimSpace(in.Place),
		PhotoRef:   strings.TrimSpace(in.PhotoRef),
		Reason:     strings.TrimSpace(in.Reason),
		Corrects:   in.Corrects,
		Text:       strings.TrimSpace(in.Text),
	}

	if out.On.Zero() {
		return Event{}, fmt.Errorf("every entry needs the working day it is about")
	}
	if out.On.After(now.On) {
		return Event{}, fmt.Errorf("%s has not happened yet: this register does not take attendance in advance", out.On)
	}
	if !person.Employed(out.On) {
		switch {
		case !person.JoinedOn.Zero() && out.On.Before(person.JoinedOn):
			return Event{}, fmt.Errorf("%s joined on %s, so there is nothing to record for %s", person.Name, person.JoinedOn, out.On)
		default:
			return Event{}, fmt.Errorf("%s left on %s, so there is nothing to record for %s", person.Name, person.LeftOn, out.On)
		}
	}

	switch kind {
	case CheckIn, CheckOut:
		if !out.At.Set() {
			return Event{}, fmt.Errorf("a check-%s needs the time on the clock", map[EventKind]string{CheckIn: "in", CheckOut: "out"}[kind])
		}
		out.Leave, out.Decision = nil, nil
	case LeaveRequest:
		if in.Leave == nil {
			return Event{}, fmt.Errorf("a leave request needs the dates it covers")
		}
		span, err := in.Leave.Normalise()
		if err != nil {
			return Event{}, err
		}
		out.Leave = &span
		out.At = NoMinute
	case LeaveDecision:
		if in.Decision == nil {
			return Event{}, fmt.Errorf("a leave decision needs to say which request it answers")
		}
		decision := *in.Decision
		status, err := ParseLeaveStatus(string(decision.Status))
		if err != nil {
			return Event{}, err
		}
		decision.Status = status
		decision.Note = strings.TrimSpace(decision.Note)
		request, ok := r.Event(decision.RequestSeq)
		if !ok || request.Kind != LeaveRequest {
			return Event{}, fmt.Errorf("entry %d is not a leave request", decision.RequestSeq)
		}
		if request.Staff != code {
			return Event{}, fmt.Errorf("entry %d is %s's leave request, not %s's", decision.RequestSeq, request.Staff, code)
		}
		out.Decision = &decision
		out.At = NoMinute
		out.Leave = nil
	case Correction:
		if out.Corrects <= 0 {
			return Event{}, fmt.Errorf("a correction has to name the entry it corrects")
		}
		out.Leave, out.Decision = nil, nil
	case Note:
		if out.Text == "" {
			return Event{}, fmt.Errorf("a note needs something written in it")
		}
		out.At = NoMinute
		out.Leave, out.Decision = nil, nil
	}

	if out.Corrects > 0 {
		target, ok := r.Event(out.Corrects)
		if !ok {
			return Event{}, fmt.Errorf("there is no entry %d to correct", out.Corrects)
		}
		if target.Staff != code {
			return Event{}, fmt.Errorf("entry %d is %s's, not %s's", out.Corrects, target.Staff, code)
		}
		if target.Kind == Correction {
			return Event{}, fmt.Errorf("entry %d is itself a correction: correct the entry it points at, or append a fresh one", out.Corrects)
		}
		if len(out.Reason) < MinReasonLength {
			return Event{}, fmt.Errorf("a correction needs a reason of at least %d characters saying what was wrong", MinReasonLength)
		}
	}

	// The no-silent-back-dating rule. Writing up a past day is ordinary — a
	// shop does not stop to type on a Saturday — but it is never invisible:
	// the entry carries the day it was written up, a reason, and a mark on
	// every sheet it appears on.
	if out.BackDated() && len(out.Reason) < MinReasonLength {
		return Event{}, fmt.Errorf(
			"this entry is for %s but today is %s, %d day(s) later: a back-dated entry needs a reason of at least %d characters",
			out.On, now.On, out.LateDays(), MinReasonLength)
	}

	if out.At.Set() && out.On.Equal(now.On) && out.At > now.At+1 {
		// A punch on today's date cannot be in the future. One minute of slack
		// covers the clock ticking over between the form and the append.
		return Event{}, fmt.Errorf("%s is later than the time now, %s", out.At, now.At)
	}

	out.Seq = len(r.Events) + 1
	previous := ""
	if n := len(r.Events); n > 0 {
		previous = r.Events[n-1].Chain
	}
	out.Chain = chainOf(out, previous)
	r.Events = append(r.Events, out)
	return out, nil
}

// Event finds one entry by its sequence number.
func (r *Register) Event(seq int) (Event, bool) {
	if seq < 1 || seq > len(r.Events) {
		return Event{}, false
	}
	event := r.Events[seq-1]
	if event.Seq != seq {
		// A hand-edited file could renumber. Fall back to a search rather
		// than returning the wrong entry.
		for _, candidate := range r.Events {
			if candidate.Seq == seq {
				return candidate, true
			}
		}
		return Event{}, false
	}
	return event, true
}

// Superseded is the set of sequence numbers that a later correction has
// replaced. They stay in the ledger and stay visible; they are simply left out
// of the day and month arithmetic.
func (r *Register) Superseded() map[int]bool {
	out := map[int]bool{}
	for _, event := range r.Events {
		if event.Kind == Correction && event.Corrects > 0 {
			out[event.Corrects] = true
		}
	}
	return out
}

// Live is every entry that has not been superseded, oldest first.
func (r *Register) Live() []Event {
	superseded := r.Superseded()
	out := make([]Event, 0, len(r.Events))
	for _, event := range r.Events {
		if superseded[event.Seq] {
			continue
		}
		out = append(out, event)
	}
	return out
}

// EventsFor is every entry about one person on one day, superseded ones
// included, in the order they were appended. The day screen shows them all,
// because "this was corrected" is part of the record.
func (r *Register) EventsFor(code string, on Date) []Event {
	code = NormaliseCode(code)
	out := []Event{}
	for _, event := range r.Events {
		if event.Staff == code && event.On.Equal(on) {
			out = append(out, event)
		}
	}
	return out
}

// Recent is the tail of the ledger, newest first, optionally for one person.
// A limit of nought or less means every entry.
func (r *Register) Recent(code string, limit int) []Event {
	code = NormaliseCode(code)
	out := []Event{}
	for i := len(r.Events) - 1; i >= 0; i-- {
		event := r.Events[i]
		if code != "" && event.Staff != code {
			continue
		}
		out = append(out, event)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// ChainCheck is the result of verifying the ledger against its own hashes.
type ChainCheck struct {
	// Entries is how many entries were checked.
	Entries int `json:"entries"`
	// Intact is true when every entry hashes to the value stored against it.
	Intact bool `json:"intact"`
	// BrokenAt is the sequence number of the first entry whose hash does not
	// match, or nought when the ledger is intact.
	BrokenAt int `json:"brokenAt"`
	// Problem says what is wrong, in words.
	Problem string `json:"problem"`
}

// Verify re-hashes the whole ledger and reports the first entry that does not
// match. The data file is a plain JSON file on the owner's machine and they
// can of course edit it; the point of the chain is that an edit cannot be
// quiet. Changing one entry changes its hash and every hash after it.
//
// This is tamper evidence, not tamper proofing. Somebody who rewrites the file
// with this tool's own code could rebuild the chain. It catches the realistic
// case — a date nudged in a text editor — and it makes the honest register
// provably unaltered since it was written.
func (r *Register) Verify() ChainCheck {
	out := ChainCheck{Entries: len(r.Events), Intact: true}
	previous := ""
	for index, event := range r.Events {
		if event.Seq != index+1 {
			out.Intact = false
			out.BrokenAt = index + 1
			out.Problem = fmt.Sprintf("entry %d is numbered %d: the ledger has been renumbered", index+1, event.Seq)
			return out
		}
		if event.Chain == "" {
			out.Intact = false
			out.BrokenAt = event.Seq
			out.Problem = fmt.Sprintf("entry %d carries no hash, so it was not written by this tool", event.Seq)
			return out
		}
		if want := chainOf(event, previous); want != event.Chain {
			out.Intact = false
			out.BrokenAt = event.Seq
			out.Problem = fmt.Sprintf("entry %d does not match its own hash: it, or an entry before it, has been edited outside this tool", event.Seq)
			return out
		}
		previous = event.Chain
	}
	return out
}

// There is deliberately no method here that recomputes the chain. A tool that
// offers to "repair" a broken ledger offers to hide an edit, so a broken chain
// is reported and left broken; the owner keeps the file they have and the
// register says, on every sheet, that it was altered outside this tool.

// sortPunches puts a day's punches into the order they happened.
//
// Clock order alone is wrong for a night shift: a shift that runs 22:00 to
// 06:00 would sort the check-out first and leave the day looking like an
// orphan check-out followed by an unclosed check-in. So the day is anchored at
// its earliest check-in and every punch is ordered by how far it is from that
// anchor, going forwards round the clock. A day shift sorts exactly as it did;
// a night shift sorts into the order somebody actually worked it.
//
// Punches at the same offset keep the order the ledger has them in, and a day
// with no check-in at all falls back to plain clock order.
func sortPunches(events []Event) {
	anchor := NoMinute
	for _, event := range events {
		if event.Kind == CheckIn && event.At.Set() && (anchor == NoMinute || event.At < anchor) {
			anchor = event.At
		}
	}
	if anchor == NoMinute {
		anchor = 0
	}
	offset := func(e Event) int {
		return (int(e.At) - int(anchor) + MinutesInDay) % MinutesInDay
	}
	sort.SliceStable(events, func(i, j int) bool {
		a, b := offset(events[i]), offset(events[j])
		if a != b {
			return a < b
		}
		return events[i].Seq < events[j].Seq
	})
}
