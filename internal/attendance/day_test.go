package attendance

import (
	"strings"
	"testing"
)

// punch is shorthand for appending a punch on a day, recorded the same day.
func punch(t *testing.T, r *Register, code string, day string, kind EventKind, at string) Event {
	t.Helper()
	return mustAppend(t, r, Event{
		Kind: kind, Staff: code, On: MustParseDate(day), At: MustParseMinute(at), Source: FromWhatsApp,
	}, Clock{On: MustParseDate(day), At: MustParseMinute("23:59")})
}

func hasFlag(flags []string, want string) bool {
	for _, flag := range flags {
		if strings.Contains(flag, want) {
			return true
		}
	}
	return false
}

func dayRow(t *testing.T, r *Register, code, day string) DayRow {
	t.Helper()
	person, found := r.Staff(code)
	if !found {
		t.Fatalf("%s is not on the roster", code)
	}
	return r.DayRow(person, MustParseDate(day))
}

func TestAnOrdinaryDayIsOneSession(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "07:58")
	punch(t, r, "mila", "2026-03-03", CheckOut, "17:02")

	row := dayRow(t, r, "mila", "2026-03-03")
	if row.Status != Present {
		t.Fatalf("status %s, want present", row.Status)
	}
	if len(row.Sessions) != 1 || !row.Sessions[0].Closed {
		t.Fatalf("sessions = %+v, want one closed session", row.Sessions)
	}
	if row.Minutes != 544 {
		t.Errorf("minutes = %d, want 544 (07:58 to 17:02)", row.Minutes)
	}
	if row.Worked != "9h 04m" {
		t.Errorf("worked = %q, want 9h 04m", row.Worked)
	}
	if row.OvertimeMinutes != 64 {
		t.Errorf("overtime = %d, want 64 past the eight-hour day", row.OvertimeMinutes)
	}
	if row.LateMinutes != 0 {
		t.Errorf("late by %d minutes for arriving two minutes early", row.LateMinutes)
	}
}

func TestAFieldDayIsSeveralSessions(t *testing.T) {
	r := testRegister(t)
	for _, p := range []struct {
		kind EventKind
		at   string
	}{{CheckIn, "08:30"}, {CheckOut, "12:00"}, {CheckIn, "13:00"}, {CheckOut, "16:45"}} {
		punch(t, r, "ariel", "2026-03-03", p.kind, p.at)
	}
	row := dayRow(t, r, "ariel", "2026-03-03")
	if len(row.Sessions) != 2 {
		t.Fatalf("sessions = %d, want 2", len(row.Sessions))
	}
	if row.Minutes != 210+225 {
		t.Errorf("minutes = %d, want 435", row.Minutes)
	}
	if row.FirstIn != MustParseMinute("08:30") || row.LastOut != MustParseMinute("16:45") {
		t.Errorf("day ran %s to %s, want 08:30 to 16:45", row.FirstIn, row.LastOut)
	}
	if row.ShortMinutes != 45 {
		t.Errorf("short by %d minutes, want 45 of the eight-hour day", row.ShortMinutes)
	}
}

func TestAMissingCheckOutIsNeverGuessed(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")

	row := dayRow(t, r, "mila", "2026-03-03")
	if row.Status != Open {
		t.Fatalf("status %s, want open", row.Status)
	}
	if row.Minutes != 0 {
		t.Errorf("minutes = %d, want nought: an end time nobody gave must never be invented", row.Minutes)
	}
	if row.LastOut.Set() {
		t.Errorf("LastOut = %s, want nothing", row.LastOut)
	}
	if !hasFlag(row.Flags, "no check-out") {
		t.Errorf("flags = %v, want one naming the missing check-out", row.Flags)
	}
}

func TestACheckOutWithNoCheckInIsKept(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckOut, "17:00")
	row := dayRow(t, r, "mila", "2026-03-03")
	if len(row.Sessions) != 1 {
		t.Fatalf("sessions = %+v, want the orphan check-out kept", row.Sessions)
	}
	if row.Sessions[0].In.Set() || row.Sessions[0].Closed {
		t.Errorf("session = %+v, want an open session with no start", row.Sessions[0])
	}
	if row.Minutes != 0 || row.Status != Open {
		t.Errorf("minutes %d, status %s: an orphan check-out buys no hours", row.Minutes, row.Status)
	}
}

func TestANightShiftCrossesMidnight(t *testing.T) {
	r := testRegister(t)
	// Recorded the next morning, which makes it a back-dated entry only for
	// the shift's own day — the check-in is on the day itself.
	punch(t, r, "ariel", "2026-03-03", CheckIn, "22:00")
	mustAppend(t, r, Event{
		Kind: CheckOut, Staff: "ariel", On: MustParseDate("2026-03-03"), At: MustParseMinute("06:00"),
		Reason: "night job at the hotel, written up when he got back in the morning",
	}, clockAt("2026-03-04", "08:00"))

	row := dayRow(t, r, "ariel", "2026-03-03")
	if len(row.Sessions) != 1 || !row.Sessions[0].Overnight {
		t.Fatalf("sessions = %+v, want one overnight session", row.Sessions)
	}
	if row.Minutes != 8*60 {
		t.Errorf("minutes = %d, want 480 across midnight rather than a negative", row.Minutes)
	}
	// Twenty-two to six is the whole of article 86's night window.
	if row.NightMinutes != 8*60 {
		t.Errorf("night minutes = %d, want the whole 480", row.NightMinutes)
	}
	if !row.BackDated {
		t.Error("the day is not marked as written up late")
	}
}

func TestNightMinutesCountOnlyTheWindow(t *testing.T) {
	r := testRegister(t)
	// 20:00 to 02:00: two hours before the window, four inside it.
	punch(t, r, "ariel", "2026-03-03", CheckIn, "20:00")
	mustAppend(t, r, Event{
		Kind: CheckOut, Staff: "ariel", On: MustParseDate("2026-03-03"), At: MustParseMinute("02:00"),
		Reason: "finished the job after midnight, written up the next day",
	}, clockAt("2026-03-04", "09:00"))

	row := dayRow(t, r, "ariel", "2026-03-03")
	if row.Minutes != 6*60 {
		t.Fatalf("minutes = %d, want 360", row.Minutes)
	}
	if row.NightMinutes != 4*60 {
		t.Errorf("night minutes = %d, want 240 (22:00 to 02:00)", row.NightMinutes)
	}

	// An Indian register ships no night differential, so nothing is counted.
	r.Params = DefaultParams(India)
	if got := r.DayRow(mustStaff(t, r, "ariel"), MustParseDate("2026-03-03")).NightMinutes; got != 0 {
		t.Errorf("night minutes = %d with no differential set, want 0", got)
	}
}

func mustStaff(t *testing.T, r *Register, code string) Staff {
	t.Helper()
	person, found := r.Staff(code)
	if !found {
		t.Fatalf("%s is not on the roster", code)
	}
	return person
}

func TestLateArrivalRespectsTheGracePeriod(t *testing.T) {
	r := testRegister(t) // Mila starts at 08:00, grace is ten minutes
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:10")
	if got := dayRow(t, r, "mila", "2026-03-03").LateMinutes; got != 0 {
		t.Errorf("late by %d at exactly the end of the grace period, want 0", got)
	}

	fresh := testRegister(t)
	punch(t, fresh, "mila", "2026-03-04", CheckIn, "08:41")
	row := dayRow(t, fresh, "mila", "2026-03-04")
	if row.LateMinutes != 31 {
		t.Errorf("late by %d, want 31 minutes past the grace period", row.LateMinutes)
	}
	if !hasFlag(row.Flags, "after the 08:00 start") {
		t.Errorf("flags = %v, want the arrival explained against the shift", row.Flags)
	}
}

func TestADayWithNothingOnItIsAbsentAndARestDayIsNot(t *testing.T) {
	r := testRegister(t)
	// 2026-03-03 is a Tuesday; 2026-03-08 is a Sunday; Ariel also has Saturday.
	if got := dayRow(t, r, "mila", "2026-03-03").Status; got != Absent {
		t.Errorf("a working day with nothing on it is %s, want absent", got)
	}
	if got := dayRow(t, r, "mila", "2026-03-08").Status; got != RestDay {
		t.Errorf("Sunday is %s, want the weekly off", got)
	}
	if got := dayRow(t, r, "ariel", "2026-03-07").Status; got != RestDay {
		t.Errorf("Ariel's Saturday is %s, want the weekly off", got)
	}
	if got := dayRow(t, r, "mila", "2026-03-07").Status; got != Absent {
		t.Errorf("Mila works Saturdays, so %s should be absent, got %s", "2026-03-07", got)
	}
	if got := dayRow(t, r, "mila", "2026-01-02").Status; got != NotEmployed {
		t.Errorf("a day before Mila joined is %s, want not-employed", got)
	}
}

func TestWorkingTheWeeklyOffIsCountedAndFlagged(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-08", CheckIn, "09:00") // a Sunday
	punch(t, r, "mila", "2026-03-08", CheckOut, "13:00")

	row := dayRow(t, r, "mila", "2026-03-08")
	if row.Status != Present {
		t.Errorf("status %s, want present: the hours are real", row.Status)
	}
	if row.Minutes != 240 {
		t.Errorf("minutes = %d, want 240", row.Minutes)
	}
	if row.LateMinutes != 0 {
		t.Errorf("late by %d on a rest day, want nothing measured against a shift", row.LateMinutes)
	}
	if !hasFlag(row.Flags, "weekly off") {
		t.Errorf("flags = %v, want the weekly off named", row.Flags)
	}
}

func TestACorrectedPunchLeavesTheDayOnTheCorrectedFigure(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")
	wrong := punch(t, r, "mila", "2026-03-03", CheckOut, "17:00")
	now := clockAt("2026-03-03", "23:59")
	mustAppend(t, r, Event{
		Kind: Correction, Staff: "mila", On: MustParseDate("2026-03-03"), Corrects: wrong.Seq,
		Reason: "typed 17:00, she actually left at 18:15",
	}, now)
	mustAppend(t, r, Event{
		Kind: CheckOut, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute("18:15"),
	}, now)

	row := dayRow(t, r, "mila", "2026-03-03")
	if row.Minutes != 615 {
		t.Errorf("minutes = %d, want 615 (08:00 to 18:15)", row.Minutes)
	}
	if !row.Corrected {
		t.Error("the day does not say an entry was corrected")
	}
	if len(row.Entries) != 4 {
		t.Errorf("the day shows %d entries, want all 4 including the superseded one", len(row.Entries))
	}
}

func TestTheDayBoardCountsTheWholeRoster(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")
	punch(t, r, "mila", "2026-03-03", CheckOut, "17:00")
	punch(t, r, "ariel", "2026-03-03", CheckIn, "09:00")

	board := r.Day(MustParseDate("2026-03-03"), "", true)
	if len(board.Rows) != 2 {
		t.Fatalf("%d rows, want 2", len(board.Rows))
	}
	if board.Count.Present != 1 || board.Count.Open != 1 {
		t.Errorf("counts = %+v, want one present and one open", board.Count)
	}
	if board.Minutes != 540 {
		t.Errorf("total minutes = %d, want 540: the open day adds nothing", board.Minutes)
	}
	// Narrowing to a site nobody is at gives an empty board, not everybody.
	if got := len(r.Day(MustParseDate("2026-03-03"), "van", false).Rows); got != 0 {
		t.Errorf("the van site has %d rows, want 0", got)
	}
	if got := len(r.Day(MustParseDate("2026-03-03"), "shop", false).Rows); got != 2 {
		t.Errorf("the shop has %d rows, want 2", got)
	}
}

func TestAnOrphanCheckOutDoesNotWipeTheDaysFirstIn(t *testing.T) {
	// A real day: Mila checks in, checks out, and the owner records the same
	// check-out again from a second message. The duplicate has no check-in in
	// front of it, so it becomes a session with no start — and must not be
	// read as the day starting at no time at all.
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:04")
	punch(t, r, "mila", "2026-03-03", CheckOut, "17:40")
	punch(t, r, "mila", "2026-03-03", CheckOut, "17:40")

	row := dayRow(t, r, "mila", "2026-03-03")
	if row.FirstIn != MustParseMinute("08:04") {
		t.Errorf("first in = %q, want 08:04: the duplicate check-out erased it", row.FirstIn)
	}
	if row.LastOut != MustParseMinute("17:40") {
		t.Errorf("last out = %q, want 17:40", row.LastOut)
	}
	if row.Minutes != 576 {
		t.Errorf("minutes = %d, want 576 counted once", row.Minutes)
	}
	if row.Status != Open {
		t.Errorf("status = %s, want open: the stray check-out is still unmatched", row.Status)
	}
	if row.LateMinutes != 0 {
		t.Errorf("late by %d, want 0 inside the grace period", row.LateMinutes)
	}
}
