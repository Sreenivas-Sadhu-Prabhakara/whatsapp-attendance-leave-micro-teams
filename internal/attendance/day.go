package attendance

import "fmt"

// DayStatus is where one person stood on one day.
type DayStatus string

const (
	// Present is a day with a complete in-and-out.
	Present DayStatus = "present"
	// Open is a day with a check-in and no check-out yet — normal at four in
	// the afternoon, a problem the next morning.
	Open DayStatus = "open"
	// OnLeave is a day covered by an approved leave request.
	OnLeave DayStatus = "leave"
	// RestDay is the weekly off. Hours worked on one are still counted and
	// still shown, because they are the hours that attract the rest-day
	// premium.
	RestDay DayStatus = "rest"
	// Absent is a working day with nothing recorded against it.
	Absent DayStatus = "absent"
	// NotEmployed is a day before somebody joined or after they left.
	NotEmployed DayStatus = "not-employed"
)

// Label is how a status reads on screen.
func (s DayStatus) Label() string {
	switch s {
	case Present:
		return "Present"
	case Open:
		return "Checked in, no check-out"
	case OnLeave:
		return "On approved leave"
	case RestDay:
		return "Weekly off"
	case Absent:
		return "Absent"
	case NotEmployed:
		return "Not employed"
	}
	return string(s)
}

// Tone maps a status to the colour the interface paints it, so the mapping
// lives next to the statuses rather than in the JavaScript.
func (s DayStatus) Tone() string {
	switch s {
	case Present:
		return "green"
	case Open:
		return "amber"
	case Absent:
		return "red"
	case OnLeave:
		return "amber"
	}
	return "grey"
}

// Session is one in-and-out pair.
type Session struct {
	In  Minute `json:"in"`
	Out Minute `json:"out"`
	// Minutes is the length of the session. An open session has none.
	Minutes int `json:"minutes"`
	// Closed is false while there is no check-out.
	Closed bool `json:"closed"`
	// Overnight marks a session whose check-out time is earlier on the clock
	// than its check-in, which means the shift ran past midnight.
	Overnight bool `json:"overnight"`
	// InPlace and OutPlace are the location stamps as given.
	InPlace  string `json:"inPlace"`
	OutPlace string `json:"outPlace"`
	// InSeq and OutSeq point back into the ledger.
	InSeq  int `json:"inSeq"`
	OutSeq int `json:"outSeq"`
}

// DayRow is one person's day, derived from the ledger.
type DayRow struct {
	Staff  string    `json:"staff"`
	Name   string    `json:"name"`
	Site   string    `json:"site"`
	Field  bool      `json:"field"`
	Status DayStatus `json:"status"`
	Tone   string    `json:"tone"`

	Sessions []Session `json:"sessions"`
	// FirstIn and LastOut are the ends of the day.
	FirstIn Minute `json:"firstIn"`
	LastOut Minute `json:"lastOut"`
	// Minutes is the total worked, counting closed sessions only.
	Minutes int `json:"minutes"`
	// Worked is that total as "7h 45m".
	Worked string `json:"worked"`
	// OvertimeMinutes is the part beyond a normal working day.
	OvertimeMinutes int `json:"overtimeMinutes"`
	// NightMinutes is the part inside the night window.
	NightMinutes int `json:"nightMinutes"`
	// NightOverMinutes is the part of NightMinutes worked after a normal
	// day's minutes were already done, so that hour's own rate is known.
	NightOverMinutes int `json:"nightOverMinutes"`
	// LateMinutes is how far past the expected start the first check-in was,
	// after the grace period. Nought when on time or when nothing is expected.
	LateMinutes int `json:"lateMinutes"`
	// ShortMinutes is how far a present day fell short of a normal day.
	ShortMinutes int `json:"shortMinutes"`

	// LeaveType is the leave covering the day, when the status is leave.
	LeaveType LeaveType `json:"leaveType"`
	// LeaveHalfDay marks a half day of leave.
	LeaveHalfDay bool `json:"leaveHalfDay"`

	// Flags are the things an owner needs to see about the day: a missing
	// check-out, a back-dated entry, a corrected entry.
	Flags []string `json:"flags"`
	// BackDated is true when any live entry for the day was written up later.
	BackDated bool `json:"backDated"`
	// Corrected is true when any entry for the day has been superseded.
	Corrected bool `json:"corrected"`
	// Entries is every ledger entry for the day, corrections and superseded
	// entries included, because "this was changed" is part of the record.
	Entries []Event `json:"entries"`
}

// DayBoard is the whole roster on one day.
type DayBoard struct {
	On    Date     `json:"on"`
	Site  string   `json:"site"`
	Rows  []DayRow `json:"rows"`
	Count struct {
		Present int `json:"present"`
		Open    int `json:"open"`
		Leave   int `json:"leave"`
		Rest    int `json:"rest"`
		Absent  int `json:"absent"`
	} `json:"count"`
	// Minutes is everybody's worked minutes added up.
	Minutes int    `json:"minutes"`
	Worked  string `json:"worked"`
}

// Day builds the roster for one day. An empty site means the whole firm; a
// named one narrows it to that branch.
func (r *Register) Day(on Date, site string, allSites bool) DayBoard {
	board := DayBoard{On: on, Site: site, Rows: []DayRow{}}
	for _, person := range r.Roster {
		if !allSites && person.Site != site {
			continue
		}
		row := r.DayRow(person, on)
		if row.Status == NotEmployed {
			continue
		}
		board.Rows = append(board.Rows, row)
		board.Minutes += row.Minutes
		switch row.Status {
		case Present:
			board.Count.Present++
		case Open:
			board.Count.Open++
		case OnLeave:
			board.Count.Leave++
		case RestDay:
			board.Count.Rest++
		case Absent:
			board.Count.Absent++
		}
	}
	board.Worked = HoursMinutes(board.Minutes)
	return board
}

// DayRow works one person's day out of the ledger.
func (r *Register) DayRow(person Staff, on Date) DayRow {
	row := DayRow{
		Staff:    person.Code,
		Name:     person.Name,
		Site:     person.Site,
		Field:    person.Field,
		FirstIn:  NoMinute,
		LastOut:  NoMinute,
		Sessions: []Session{},
		Flags:    []string{},
		Entries:  r.EventsFor(person.Code, on),
	}
	if !person.Employed(on) {
		row.Status = NotEmployed
		row.Tone = row.Status.Tone()
		return row
	}

	superseded := r.Superseded()
	punches := []Event{}
	for _, event := range row.Entries {
		if superseded[event.Seq] {
			row.Corrected = true
			continue
		}
		if event.BackDated() {
			row.BackDated = true
		}
		if event.Punch() {
			punches = append(punches, event)
		}
	}
	sortPunches(punches)
	row.Sessions = pairSessions(punches)

	for _, session := range row.Sessions {
		// A session with no start is an orphan check-out. It must not become
		// the day's first check-in: the absent time sorts below every real
		// one, so comparing it unguarded would wipe out a start time somebody
		// actually sent.
		if session.In.Set() && (row.FirstIn == NoMinute || session.In < row.FirstIn) {
			row.FirstIn = session.In
		}
		if session.Closed {
			row.NightOverMinutes += nightMinutes(session, r.Params, max(0, r.Params.NormalMinutes-row.Minutes))
			row.Minutes += session.Minutes
			if row.LastOut == NoMinute || session.Out > row.LastOut {
				row.LastOut = session.Out
			}
			row.NightMinutes += nightMinutes(session, r.Params, 0)
		}
	}
	row.Worked = HoursMinutes(row.Minutes)

	open := false
	for _, session := range row.Sessions {
		if !session.Closed {
			open = true
		}
	}

	leave, onLeave := r.LeaveOn(person.Code, on)
	switch {
	case open:
		row.Status = Open
		row.Flags = append(row.Flags, "checked in with no check-out against it")
	case len(row.Sessions) > 0:
		row.Status = Present
	case onLeave:
		row.Status = OnLeave
	case person.RestDay(on):
		row.Status = RestDay
	default:
		row.Status = Absent
	}
	// A rest day somebody actually worked stays Present or Open — the hours are
	// real and they attract the rest-day premium — but the flag says so.
	if person.RestDay(on) && len(row.Sessions) > 0 {
		row.Flags = append(row.Flags, "worked on the weekly off")
	}
	if onLeave {
		row.LeaveType = leave.Span.Type
		row.LeaveHalfDay = leave.Span.HalfDay
		if len(row.Sessions) > 0 {
			row.Flags = append(row.Flags, fmt.Sprintf("worked while on approved %s", leave.Span.Type.Label()))
		}
	}

	if row.Minutes > r.Params.NormalMinutes {
		row.OvertimeMinutes = row.Minutes - r.Params.NormalMinutes
	}
	if row.Status == Present && row.Minutes < r.Params.NormalMinutes {
		row.ShortMinutes = r.Params.NormalMinutes - row.Minutes
	}
	if row.FirstIn.Set() && !person.RestDay(on) {
		expected := person.ExpectedStart()
		if late := int(row.FirstIn) - int(expected) - r.Params.GraceMinutes; late > 0 {
			row.LateMinutes = late
			row.Flags = append(row.Flags, fmt.Sprintf("in at %s, %s after the %s start",
				row.FirstIn, HoursMinutes(int(row.FirstIn)-int(expected)), expected))
		}
	}
	if row.BackDated {
		row.Flags = append(row.Flags, "written up after the day it is for")
	}
	if row.Corrected {
		row.Flags = append(row.Flags, "an earlier entry for this day was corrected")
	}
	row.Tone = row.Status.Tone()
	return row
}

// pairSessions turns an ordered run of punches into in-and-out pairs.
//
// The shapes a real day produces, and what each becomes:
//
//   - in, out — one closed session.
//   - in, out, in, out — two sessions, which is an ordinary field day: site,
//     lunch, second site.
//   - in with no out — an open session, counted as no minutes and flagged.
//     Guessing an end time would be inventing hours onto somebody's time sheet.
//   - out with no in before it — a session of its own with no start, open and
//     flagged, rather than dropped. A punch somebody made is not thrown away.
//   - two ins in a row — the first is closed by nothing and stays open; the
//     second starts a fresh session.
//   - an out earlier on the clock than its in — a shift that crossed midnight,
//     measured through the night rather than as a negative.
func pairSessions(punches []Event) []Session {
	out := []Session{}
	var current *Session
	for _, punch := range punches {
		switch punch.Kind {
		case CheckIn:
			if current != nil {
				out = append(out, *current)
			}
			current = &Session{In: punch.At, Out: NoMinute, InPlace: punch.Place, InSeq: punch.Seq}
		case CheckOut:
			if current == nil {
				// A check-out nobody checked in for. Keep it, open, with no
				// start, so it is visible and nothing is quietly dropped.
				out = append(out, Session{In: NoMinute, Out: punch.At, OutPlace: punch.Place, OutSeq: punch.Seq})
				continue
			}
			current.Out = punch.At
			current.OutPlace = punch.Place
			current.OutSeq = punch.Seq
			current.Closed = true
			minutes := int(punch.At) - int(current.In)
			if minutes < 0 {
				// The shift ran past midnight.
				minutes += MinutesInDay
				current.Overnight = true
			}
			current.Minutes = minutes
			out = append(out, *current)
			current = nil
		}
	}
	if current != nil {
		out = append(out, *current)
	}
	return out
}

// nightMinutes is how much of a closed session fell inside the night window.
// In the Philippines that window is article 86's ten in the evening to six in
// the morning, and the minutes inside it carry the night shift differential.
//
// The window wraps midnight, so the session is walked as a span of absolute
// minutes from its start and each minute tested against the window, which is
// exact for an overnight shift and for a window set to anything else. The
// first skip minutes of the session are left out of the count.
func nightMinutes(session Session, params Params, skip int) int {
	if !session.Closed || session.Minutes <= 0 || params.NightBasisPoints <= 0 {
		return 0
	}
	if !session.In.Set() {
		return 0
	}
	start, end := int(params.NightStart), int(params.NightEnd)
	if start == end {
		return 0
	}
	inside := func(minute int) bool {
		minute %= MinutesInDay
		if start < end {
			return minute >= start && minute < end
		}
		// The window wraps midnight: 22:00 to 06:00.
		return minute >= start || minute < end
	}
	count := 0
	for offset := skip; offset < session.Minutes; offset++ {
		if inside(int(session.In) + offset) {
			count++
		}
	}
	return count
}
