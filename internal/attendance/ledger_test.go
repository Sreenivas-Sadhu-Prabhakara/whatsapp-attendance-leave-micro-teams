package attendance

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// testRegister is a small Philippine team: a shop hand on a Sunday off and a
// field technician on a five-day week. Every ledger test works from it.
func testRegister(t *testing.T) *Register {
	t.Helper()
	r := New()
	r.Params = DefaultParams(Philippines)
	r.Params.Business = "Dela Cruz Aircon Services"
	for _, person := range []Staff{
		{
			Code: "mila", Name: "Mila Reyes", Phone: "639171234567", Market: Philippines,
			Site: "shop", JoinedOn: MustParseDate("2026-01-05"),
			ShiftStart: MustParseMinute("08:00"), ShiftEnd: MustParseMinute("17:00"),
			WeeklyOff: time.Sunday, SecondOff: NoSecondOff, DailyWageMinor: 61000,
		},
		{
			Code: "ariel", Name: "Ariel Santos", Phone: "639181112222", Market: Philippines,
			Site: "shop", Field: true, JoinedOn: MustParseDate("2026-01-05"),
			ShiftStart: MustParseMinute("09:00"),
			WeeklyOff:  time.Sunday, SecondOff: int(time.Saturday), DailyWageMinor: 75000,
		},
	} {
		if _, err := r.PutStaff(person); err != nil {
			t.Fatalf("seeding %s: %v", person.Code, err)
		}
	}
	return r
}

func clockAt(day, clock string) Clock {
	return Clock{On: MustParseDate(day), At: MustParseMinute(clock)}
}

func mustAppend(t *testing.T, r *Register, in Event, now Clock) Event {
	t.Helper()
	out, err := r.Append(in, now)
	if err != nil {
		t.Fatalf("Append(%s %s %s): %v", in.Kind, in.Staff, in.On, err)
	}
	return out
}

func TestAppendStampsTheRecordedTimeItself(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-03", "09:12")
	// A caller trying to dress the entry up with its own sequence number and
	// its own recorded-on date gets neither.
	saved := mustAppend(t, r, Event{
		Kind: CheckIn, Staff: "mila", On: MustParseDate("2026-03-03"),
		At: MustParseMinute("09:10"), Source: FromWhatsApp, Place: "Shop",
		Seq: 99, RecordedOn: MustParseDate("2020-01-01"), Chain: "pretend",
	}, now)

	if saved.Seq != 1 {
		t.Errorf("Seq = %d, want 1: the register assigns it, not the caller", saved.Seq)
	}
	if saved.RecordedOn != now.On || saved.RecordedAt != now.At {
		t.Errorf("recorded %s %s, want %s %s: the stamp comes from the clock",
			saved.RecordedOn, saved.RecordedAt, now.On, now.At)
	}
	if saved.Chain == "pretend" || saved.Chain == "" {
		t.Errorf("Chain = %q, want a hash this tool computed", saved.Chain)
	}
}

func TestAppendRefusesADayThatHasNotHappened(t *testing.T) {
	r := testRegister(t)
	_, err := r.Append(Event{
		Kind: CheckIn, Staff: "mila", On: MustParseDate("2026-03-04"), At: MustParseMinute("09:00"),
	}, clockAt("2026-03-03", "10:00"))
	if err == nil {
		t.Fatal("attendance was recorded for tomorrow")
	}
	if !strings.Contains(err.Error(), "has not happened yet") {
		t.Errorf("error was %q, want it to say the day has not happened", err)
	}
}

func TestAppendRefusesAPunchLaterThanTheClock(t *testing.T) {
	r := testRegister(t)
	_, err := r.Append(Event{
		Kind: CheckOut, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute("18:00"),
	}, clockAt("2026-03-03", "14:00"))
	if err == nil {
		t.Fatal("a check-out four hours in the future was accepted")
	}
}

func TestBackDatingNeedsAReasonAndIsMarked(t *testing.T) {
	r := testRegister(t)
	entry := Event{
		Kind: CheckIn, Staff: "mila", On: MustParseDate("2026-02-28"),
		At: MustParseMinute("08:05"), Source: FromOwner,
	}

	if _, err := r.Append(entry, clockAt("2026-03-03", "09:00")); err == nil {
		t.Fatal("a back-dated entry went in with no reason at all")
	}
	entry.Reason = "late"
	if _, err := r.Append(entry, clockAt("2026-03-03", "09:00")); err == nil {
		t.Fatal("a four-character reason was accepted as an explanation")
	}

	entry.Reason = "Mila sent the time on WhatsApp on Saturday; shop was shut Sunday and Monday"
	saved := mustAppend(t, r, entry, clockAt("2026-03-03", "09:00"))
	if !saved.BackDated() {
		t.Error("the entry is not marked as back-dated")
	}
	if saved.LateDays() != 3 {
		t.Errorf("LateDays = %d, want 3", saved.LateDays())
	}

	// And a same-day entry needs nothing.
	sameDay := mustAppend(t, r, Event{
		Kind: CheckIn, Staff: "ariel", On: MustParseDate("2026-03-03"), At: MustParseMinute("09:02"),
	}, clockAt("2026-03-03", "09:03"))
	if sameDay.BackDated() || sameDay.LateDays() != 0 {
		t.Error("a same-day entry was marked as back-dated")
	}
}

func TestNothingIsEverRemovedOnlySuperseded(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-03", "18:30")
	wrong := mustAppend(t, r, Event{
		Kind: CheckOut, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute("17:00"),
	}, now)

	if _, err := r.Append(Event{
		Kind: Correction, Staff: "mila", On: MustParseDate("2026-03-03"), Corrects: wrong.Seq,
	}, now); err == nil {
		t.Fatal("a correction with no reason was accepted")
	}
	if _, err := r.Append(Event{
		Kind: Correction, Staff: "ariel", On: MustParseDate("2026-03-03"), Corrects: wrong.Seq,
		Reason: "typed against the wrong person entirely",
	}, now); err == nil {
		t.Fatal("one person's entry was corrected under another person's name")
	}

	fix := mustAppend(t, r, Event{
		Kind: Correction, Staff: "mila", On: MustParseDate("2026-03-03"), Corrects: wrong.Seq,
		Reason: "I typed 17:00 but Mila left at 18:15; replaced below",
	}, now)
	mustAppend(t, r, Event{
		Kind: CheckOut, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute("18:15"),
	}, now)

	if len(r.Events) != 3 {
		t.Fatalf("the ledger holds %d entries, want 3: nothing is deleted", len(r.Events))
	}
	if got, ok := r.Event(wrong.Seq); !ok || got.At != MustParseMinute("17:00") {
		t.Error("the superseded entry was changed or removed")
	}
	if !r.Superseded()[wrong.Seq] {
		t.Error("the corrected entry is not marked superseded")
	}
	live := r.Live()
	for _, event := range live {
		if event.Seq == wrong.Seq {
			t.Error("the superseded entry is still being counted")
		}
	}
	if len(live) != 2 {
		t.Fatalf("Live() returned %d entries, want 2", len(live))
	}

	// A correction cannot itself be corrected: the chain of blame has to stop.
	if _, err := r.Append(Event{
		Kind: Correction, Staff: "mila", On: MustParseDate("2026-03-03"), Corrects: fix.Seq,
		Reason: "trying to undo the correction itself",
	}, now); err == nil {
		t.Fatal("a correction of a correction was accepted")
	}
}

func TestChainDetectsAnEditMadeOutsideTheTool(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-03", "18:30")
	mustAppend(t, r, Event{Kind: CheckIn, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute("08:00")}, now)
	mustAppend(t, r, Event{Kind: CheckOut, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute("17:00")}, now)
	mustAppend(t, r, Event{Kind: CheckIn, Staff: "ariel", On: MustParseDate("2026-03-03"), At: MustParseMinute("09:00")}, now)

	if check := r.Verify(); !check.Intact || check.Entries != 3 {
		t.Fatalf("a freshly written ledger does not verify: %+v", check)
	}

	// Somebody opens the JSON file and nudges a check-in half an hour earlier
	// to hide a late arrival. The entry still looks perfectly ordinary.
	r.Events[0].At = MustParseMinute("07:30")

	check := r.Verify()
	if check.Intact {
		t.Fatal("an edited entry verified as intact")
	}
	if check.BrokenAt != 1 {
		t.Errorf("BrokenAt = %d, want 1", check.BrokenAt)
	}
	if !strings.Contains(check.Problem, "edited outside this tool") {
		t.Errorf("Problem = %q, want it to name the cause", check.Problem)
	}
}

func TestChainDetectsADeletedEntry(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-03", "18:30")
	for _, at := range []string{"08:00", "12:00", "13:00", "17:00"} {
		kind := CheckIn
		if at == "12:00" || at == "17:00" {
			kind = CheckOut
		}
		mustAppend(t, r, Event{Kind: kind, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute(at)}, now)
	}
	// Cutting the middle out of the ledger renumbers nothing, so the sequence
	// check catches it before the hashes even come into it.
	r.Events = append(r.Events[:1], r.Events[2:]...)
	check := r.Verify()
	if check.Intact {
		t.Fatal("a ledger with an entry cut out of it verified as intact")
	}
	if check.BrokenAt != 2 {
		t.Errorf("BrokenAt = %d, want 2", check.BrokenAt)
	}
}

func TestChainCoversEveryFieldThatCarriesMeaning(t *testing.T) {
	// If a field is added to Event and not to canonical(), an edit to it would
	// leave the chain intact — which is exactly the hole this test guards.
	base := Event{
		Seq: 1, Kind: CheckIn, Staff: "mila", On: MustParseDate("2026-03-03"),
		At: MustParseMinute("08:00"), RecordedOn: MustParseDate("2026-03-03"),
		RecordedAt: MustParseMinute("08:01"), Source: FromWhatsApp,
		Place: "Shop", PhotoRef: "photos/mila.jpg", Reason: "none", Corrects: 0,
		Leave:    &LeaveSpan{Type: Vacation, From: MustParseDate("2026-04-01"), To: MustParseDate("2026-04-02")},
		Decision: &LeaveDecisionBody{RequestSeq: 4, Status: Approved, Note: "fine"},
		Text:     "a note",
	}
	original := chainOf(base, "")

	mutations := map[string]func(*Event){
		"kind":            func(e *Event) { e.Kind = CheckOut },
		"staff":           func(e *Event) { e.Staff = "ariel" },
		"on":              func(e *Event) { e.On = MustParseDate("2026-03-04") },
		"at":              func(e *Event) { e.At = MustParseMinute("07:30") },
		"recordedOn":      func(e *Event) { e.RecordedOn = MustParseDate("2026-03-04") },
		"recordedAt":      func(e *Event) { e.RecordedAt = MustParseMinute("09:00") },
		"source":          func(e *Event) { e.Source = FromOwner },
		"place":           func(e *Event) { e.Place = "Somewhere else" },
		"photoRef":        func(e *Event) { e.PhotoRef = "photos/other.jpg" },
		"reason":          func(e *Event) { e.Reason = "changed" },
		"corrects":        func(e *Event) { e.Corrects = 7 },
		"leave dates":     func(e *Event) { e.Leave.To = MustParseDate("2026-04-09") },
		"decision status": func(e *Event) { e.Decision.Status = Rejected },
		"text":            func(e *Event) { e.Text = "a different note" },
		"seq":             func(e *Event) { e.Seq = 2 },
	}
	for name, mutate := range mutations {
		altered := base
		leave := *base.Leave
		decision := *base.Decision
		altered.Leave, altered.Decision = &leave, &decision
		mutate(&altered)
		if chainOf(altered, "") == original {
			t.Errorf("changing %s left the hash unchanged: that field is outside the chain", name)
		}
	}
	// And the entry before it is part of it, so inserting one breaks the rest.
	if chainOf(base, "something-else") == original {
		t.Error("the previous entry's hash is not part of this one")
	}
}

func TestAppendRefusesAPersonWhoIsNotOnTheRoster(t *testing.T) {
	r := testRegister(t)
	if _, err := r.Append(Event{
		Kind: CheckIn, Staff: "nobody", On: MustParseDate("2026-03-03"), At: MustParseMinute("09:00"),
	}, clockAt("2026-03-03", "09:01")); err == nil {
		t.Fatal("a punch was recorded for somebody who does not exist")
	}
}

func TestAppendRefusesADayOutsideEmployment(t *testing.T) {
	r := testRegister(t)
	if _, err := r.Append(Event{
		Kind: CheckIn, Staff: "mila", On: MustParseDate("2026-01-02"), At: MustParseMinute("09:00"),
		Reason: "writing up the first week from the notebook",
	}, clockAt("2026-03-03", "09:01")); err == nil {
		t.Fatal("a punch was recorded for a day before Mila joined")
	}

	if _, err := r.RetireStaff("ariel", MustParseDate("2026-02-28")); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Append(Event{
		Kind: CheckIn, Staff: "ariel", On: MustParseDate("2026-03-03"), At: MustParseMinute("09:00"),
	}, clockAt("2026-03-03", "09:01")); err == nil {
		t.Fatal("a punch was recorded for somebody who had left")
	}
	// The days Ariel did work are still there.
	if _, found := r.Staff("ariel"); !found {
		t.Fatal("retiring somebody removed them from the roster")
	}
}

func TestEachKindInsistsOnWhatItNeeds(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-03", "10:00")
	on := MustParseDate("2026-03-03")

	cases := []struct {
		what  string
		event Event
	}{
		{"a check-in with no clock time", Event{Kind: CheckIn, Staff: "mila", On: on, At: NoMinute}},
		{"a leave request with no dates", Event{Kind: LeaveRequest, Staff: "mila", On: on}},
		{"a decision with no request", Event{Kind: LeaveDecision, Staff: "mila", On: on}},
		{"a note with nothing in it", Event{Kind: Note, Staff: "mila", On: on}},
		{"a correction naming nothing", Event{Kind: Correction, Staff: "mila", On: on, Reason: "something went wrong"}},
		{"an entry with no working day", Event{Kind: CheckIn, Staff: "mila", At: MustParseMinute("09:00")}},
		{"a leave request whose end is before its start", Event{Kind: LeaveRequest, Staff: "mila", On: on,
			Leave: &LeaveSpan{Type: Vacation, From: MustParseDate("2026-04-09"), To: MustParseDate("2026-04-01")}}},
		{"a half day spread over three", Event{Kind: LeaveRequest, Staff: "mila", On: on,
			Leave: &LeaveSpan{Type: Vacation, From: MustParseDate("2026-04-01"), To: MustParseDate("2026-04-03"), HalfDay: true}}},
		{"an entry of no known kind", Event{Kind: "teleported", Staff: "mila", On: on}},
	}
	for _, c := range cases {
		if _, err := r.Append(c.event, now); err == nil {
			t.Errorf("%s was accepted", c.what)
		}
	}
	if len(r.Events) != 0 {
		t.Fatalf("%d rejected entries still went into the ledger", len(r.Events))
	}
}

func TestRecentAndEventsForNarrowToOnePerson(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-03", "18:00")
	on := MustParseDate("2026-03-03")
	mustAppend(t, r, Event{Kind: CheckIn, Staff: "mila", On: on, At: MustParseMinute("08:00")}, now)
	mustAppend(t, r, Event{Kind: CheckIn, Staff: "ariel", On: on, At: MustParseMinute("09:00")}, now)
	mustAppend(t, r, Event{Kind: CheckOut, Staff: "mila", On: on, At: MustParseMinute("17:00")}, now)

	recent := r.Recent("mila", 0)
	if len(recent) != 2 || recent[0].Seq != 3 {
		t.Fatalf("Recent(mila) = %d entries starting at %d, want 2 starting at 3", len(recent), recent[0].Seq)
	}
	if got := len(r.Recent("", 2)); got != 2 {
		t.Fatalf("Recent with a limit of 2 returned %d", got)
	}
	if got := len(r.EventsFor("ariel", on)); got != 1 {
		t.Fatalf("EventsFor(ariel) returned %d entries, want 1", got)
	}
}

func TestAnEntryWithNoClockTimeInTheJSONIsRefused(t *testing.T) {
	// Go's zero value for a clock time is midnight, so a request that simply
	// leaves "at" out would otherwise arrive as a punch at 00:00 and be taken
	// for one. The decoder has to make the omission visible.
	var decoded Event
	if err := json.Unmarshal([]byte(`{"kind":"in","staff":"mila","on":"2026-03-03"}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.At.Set() {
		t.Fatalf("a missing clock time decoded as %s, want the absent time", decoded.At)
	}
	r := testRegister(t)
	if _, err := r.Append(decoded, clockAt("2026-03-03", "10:00")); err == nil {
		t.Fatal("a punch with no time on it was recorded")
	}

	// Midnight itself is a real punch time on a night shift and must still work.
	if err := json.Unmarshal([]byte(`{"kind":"in","staff":"mila","on":"2026-03-03","at":"00:00"}`), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.At.Set() || decoded.At != 0 {
		t.Fatalf("00:00 decoded as %v, want midnight", decoded.At)
	}
	if _, err := r.Append(decoded, clockAt("2026-03-03", "10:00")); err != nil {
		t.Fatalf("a midnight check-in was refused: %v", err)
	}

	// And a misspelt field is still an error rather than a dropped value.
	if err := json.Unmarshal([]byte(`{"kind":"in","staff":"mila","on":"2026-03-03","tme":"09:00"}`), &decoded); err == nil {
		t.Fatal("a misspelt field was accepted")
	}
}

func TestARosterRowWithNoShiftDoesNotStartAtMidnight(t *testing.T) {
	var person Staff
	if err := json.Unmarshal([]byte(`{"code":"nina","name":"Nina","market":"IN"}`), &person); err != nil {
		t.Fatal(err)
	}
	if person.ShiftStart.Set() {
		t.Errorf("a missing shift start decoded as %s, want the absent time", person.ShiftStart)
	}
	if person.SecondOff != NoSecondOff {
		t.Errorf("SecondOff = %d, want a six-day week", person.SecondOff)
	}
	if got := person.ExpectedStart(); got != Minute(DefaultShiftStart) {
		t.Errorf("ExpectedStart = %s, want the %s default", got, Minute(DefaultShiftStart))
	}
}
