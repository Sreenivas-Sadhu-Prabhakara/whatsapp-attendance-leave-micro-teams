package attendance

import (
	"testing"
	"time"
)

func TestRoundDivRoundsHalfAway(t *testing.T) {
	cases := []struct {
		num, den, want int64
	}{
		{10, 4, 3},   // 2.5 rounds to 3, not down to 2
		{14, 4, 4},   // 3.5 rounds to 4
		{9, 4, 2},    // 2.25
		{-10, 4, -3}, // and symmetrically below zero
		{7, 0, 0},    // a nought denominator never panics
		{0, 8, 0},
	}
	for _, c := range cases {
		if got := roundDiv(c.num, c.den); got != c.want {
			t.Errorf("roundDiv(%d, %d) = %d, want %d", c.num, c.den, got, c.want)
		}
	}
}

func TestParseMinorNeverMakesAFloatOfMoney(t *testing.T) {
	cases := map[string]int64{
		"":         0,
		"0":        0,
		"1200":     120000,
		"1200.50":  120050,
		"1200.5":   120050,
		"0.07":     7,
		"1,250.25": 125025,
		".99":      99,
	}
	for raw, want := range cases {
		got, err := ParseMinor(raw)
		if err != nil {
			t.Errorf("ParseMinor(%q) = %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("ParseMinor(%q) = %d, want %d minor units", raw, got, want)
		}
	}
	for _, raw := range []string{"1200.555", "twelve", "1200.5.5", "1e3", "9999999.99"} {
		if _, err := ParseMinor(raw); err == nil {
			t.Errorf("ParseMinor(%q) was accepted; a wage with three decimals is a typing mistake", raw)
		}
	}
}

func TestFormatMinorReadsLikeAWageSlip(t *testing.T) {
	cases := []struct {
		minor    int64
		currency string
		want     string
	}{
		{0, "PHP", "PHP 0.00"},
		{7, "PHP", "PHP 0.07"},
		{120050, "PHP", "PHP 1,200.50"},
		{123456789, "INR", "INR 1,234,567.89"},
		{-5000, "", "-50.00"},
	}
	for _, c := range cases {
		if got := FormatMinor(c.minor, c.currency); got != c.want {
			t.Errorf("FormatMinor(%d, %q) = %q, want %q", c.minor, c.currency, got, c.want)
		}
	}
}

func TestMinorRoundTripsThroughTheDecimalForm(t *testing.T) {
	// Up to the largest day's wage the tool takes; a month's gross can be
	// larger and is only ever printed, never read back.
	for _, minor := range []int64{0, 1, 99, 100, 120050, MaxDailyWageMinor} {
		back, err := ParseMinor(decimal(minor))
		if err != nil {
			t.Fatalf("decimal(%d) = %q did not parse back: %v", minor, decimal(minor), err)
		}
		if back != minor {
			t.Errorf("%d -> %q -> %d", minor, decimal(minor), back)
		}
	}
}

// marchRegister is Mila's March 2026, a month chosen because it starts on a
// Sunday and holds five of them.
func marchRegister(t *testing.T) *Register {
	t.Helper()
	r := testRegister(t)
	// Monday 2 March to Friday 6 March, a full eight-hour day each.
	for _, day := range []string{"2026-03-02", "2026-03-03", "2026-03-04", "2026-03-05", "2026-03-06"} {
		punch(t, r, "mila", day, CheckIn, "08:00")
		punch(t, r, "mila", day, CheckOut, "16:00")
	}
	return r
}

func TestAFullWeekIsFiveDaysAtTheDaysWage(t *testing.T) {
	r := marchRegister(t)
	sheet := r.Month(2026, time.March, "", true)

	var mila MonthRow
	for _, row := range sheet.Rows {
		if row.Staff == "mila" {
			mila = row
		}
	}
	if mila.PresentDays != 5 {
		t.Fatalf("present days = %d, want 5", mila.PresentDays)
	}
	if mila.WorkedMinutes != 5*8*60 {
		t.Errorf("worked = %d minutes, want 2400", mila.WorkedMinutes)
	}
	if mila.OvertimeMinutes != 0 {
		t.Errorf("overtime = %d on exact eight-hour days, want 0", mila.OvertimeMinutes)
	}
	// Mila is on 610.00 a day; five full days and nothing else.
	if mila.BasicMinor != 5*61000 {
		t.Errorf("basic = %d, want %d", mila.BasicMinor, 5*61000)
	}
	if mila.GrossMinor != 5*61000 {
		t.Errorf("gross = %d, want the basic with no premiums", mila.GrossMinor)
	}
	if mila.Gross != "PHP 3,050.00" {
		t.Errorf("gross reads %q, want PHP 3,050.00", mila.Gross)
	}
	// March 2026 has 31 days and five Sundays, so 26 working days; Mila was
	// present for five of them and absent for the rest.
	if mila.Expected != 26 {
		t.Errorf("working days = %d, want 26", mila.Expected)
	}
	if mila.RestDays != 5 {
		t.Errorf("weekly offs = %d, want 5", mila.RestDays)
	}
	if mila.AbsentDays != 21 {
		t.Errorf("days not recorded = %d, want 21", mila.AbsentDays)
	}
}

func TestOvertimeIsPricedAtTheOrdinaryRatePlusThePremium(t *testing.T) {
	r := testRegister(t)
	// A ten-hour day: eight ordinary, two over. Mila's day is PHP 610.00, so
	// a minute is 61000/480 and two hours over is 120 of them.
	punch(t, r, "mila", "2026-03-02", CheckIn, "08:00")
	punch(t, r, "mila", "2026-03-02", CheckOut, "18:00")

	sheet := r.Month(2026, time.March, "shop", false)
	var mila MonthRow
	for _, row := range sheet.Rows {
		if row.Staff == "mila" {
			mila = row
		}
	}
	if mila.OvertimeMinutes != 120 {
		t.Fatalf("overtime = %d minutes, want 120", mila.OvertimeMinutes)
	}
	// Ordinary rate for 120 minutes: 61000 * 120 / 480 = 15250.
	// Article 87 adds at least twenty-five per cent: 15250 + 3813 (3812.5
	// rounded half up) = 19063.
	if mila.OvertimeMinor != 19063 {
		t.Errorf("overtime pay = %d, want 19063 minor units", mila.OvertimeMinor)
	}
	if mila.BasicMinor != 61000 {
		t.Errorf("basic = %d, want one day's wage", mila.BasicMinor)
	}
	if mila.GrossMinor != 61000+19063 {
		t.Errorf("gross = %d, want %d", mila.GrossMinor, 61000+19063)
	}
}

func TestWorkOnAWeeklyOffIsPricedAtTheRestDayPremium(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-08", CheckIn, "09:00") // Sunday
	punch(t, r, "mila", "2026-03-08", CheckOut, "13:00")

	sheet := r.Month(2026, time.March, "shop", false)
	var mila MonthRow
	for _, row := range sheet.Rows {
		if row.Staff == "mila" {
			mila = row
		}
	}
	if mila.PresentDays != 0 || mila.RestDaysWorked != 1 {
		t.Fatalf("present %d, rest days worked %d: a worked rest day is not an ordinary present day",
			mila.PresentDays, mila.RestDaysWorked)
	}
	if mila.RestWorkedMinutes != 240 {
		t.Fatalf("rest minutes = %d, want 240", mila.RestWorkedMinutes)
	}
	// 61000 * 240 / 480 = 30500, plus thirty per cent = 30500 + 9150 = 39650.
	if mila.RestDayMinor != 39650 {
		t.Errorf("rest day pay = %d, want 39650", mila.RestDayMinor)
	}
	if mila.BasicMinor != 0 {
		t.Errorf("basic = %d, want nought: the rest day is not also a basic day", mila.BasicMinor)
	}
}

func TestPaidLeaveIsPaidAndUnpaidLeaveIsNot(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-01", "09:00")
	for _, leave := range []struct {
		kind LeaveType
		from string
		to   string
	}{
		{Vacation, "2026-03-02", "2026-03-03"},
		{Unpaid, "2026-03-04", "2026-03-04"},
	} {
		request := mustAppend(t, r, Event{
			Kind: LeaveRequest, Staff: "mila", On: MustParseDate("2026-03-01"),
			Leave: &LeaveSpan{Type: leave.kind, From: MustParseDate(leave.from), To: MustParseDate(leave.to)},
		}, now)
		mustAppend(t, r, Event{
			Kind: LeaveDecision, Staff: "mila", On: MustParseDate("2026-03-01"),
			Decision: &LeaveDecisionBody{RequestSeq: request.Seq, Status: Approved},
		}, now)
	}

	sheet := r.Month(2026, time.March, "shop", false)
	var mila MonthRow
	for _, row := range sheet.Rows {
		if row.Staff == "mila" {
			mila = row
		}
	}
	if mila.LeaveHalves != 6 {
		t.Fatalf("leave = %d halves, want 6 (three days)", mila.LeaveHalves)
	}
	if mila.PaidLeaveHalves != 4 {
		t.Fatalf("paid leave = %d halves, want 4: leave without pay is not paid", mila.PaidLeaveHalves)
	}
	if mila.BasicMinor != 2*61000 {
		t.Errorf("basic = %d, want two days' wage", mila.BasicMinor)
	}
	if mila.AbsentDays != 23 {
		t.Errorf("absences = %d, want 23: leave days are not absences", mila.AbsentDays)
	}
}

func TestAHalfDayOfLeaveIsHalfADaysWage(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-01", "09:00")
	request := mustAppend(t, r, Event{
		Kind: LeaveRequest, Staff: "ariel", On: MustParseDate("2026-03-01"),
		Leave: &LeaveSpan{Type: Vacation, From: MustParseDate("2026-03-02"),
			To: MustParseDate("2026-03-02"), HalfDay: true},
	}, now)
	mustAppend(t, r, Event{
		Kind: LeaveDecision, Staff: "ariel", On: MustParseDate("2026-03-01"),
		Decision: &LeaveDecisionBody{RequestSeq: request.Seq, Status: Approved},
	}, now)

	sheet := r.Month(2026, time.March, "shop", false)
	for _, row := range sheet.Rows {
		if row.Staff != "ariel" {
			continue
		}
		if row.LeaveHalves != 1 {
			t.Fatalf("leave = %d halves, want 1", row.LeaveHalves)
		}
		// Ariel is on 750.00; half of it is 375.00, exactly.
		if row.BasicMinor != 37500 {
			t.Errorf("basic = %d, want 37500 for half a day", row.BasicMinor)
		}
	}
}

func TestNoWageMeansNoMoneyColumnsAtAll(t *testing.T) {
	r := marchRegister(t)
	person := mustStaff(t, r, "mila")
	person.DailyWageMinor = 0
	if _, err := r.PutStaff(person); err != nil {
		t.Fatal(err)
	}
	sheet := r.Month(2026, time.March, "shop", false)
	for _, row := range sheet.Rows {
		if row.Staff != "mila" {
			continue
		}
		if row.Priced || row.GrossMinor != 0 {
			t.Errorf("priced=%t gross=%d; with no wage the sheet is hours and days only", row.Priced, row.GrossMinor)
		}
		if row.PresentDays != 5 {
			t.Errorf("present days = %d, want the days still counted", row.PresentDays)
		}
	}
}

func TestTheSheetCarriesTheAuditColumns(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-02", CheckIn, "08:00") // left open
	mustAppend(t, r, Event{
		Kind: CheckIn, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute("08:00"),
		Reason: "written up from the notebook on the Friday",
	}, clockAt("2026-03-06", "17:00"))
	mustAppend(t, r, Event{
		Kind: CheckOut, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute("17:00"),
		Reason: "written up from the notebook on the Friday",
	}, clockAt("2026-03-06", "17:00"))

	sheet := r.Month(2026, time.March, "shop", false)
	if sheet.OpenDays != 1 {
		t.Errorf("open days = %d, want 1 on the face of the sheet", sheet.OpenDays)
	}
	if sheet.BackDatedDays != 1 {
		t.Errorf("back-dated days = %d, want 1", sheet.BackDatedDays)
	}
	if !sheet.Chain.Intact {
		t.Errorf("the chain reads broken on a sheet built from a clean ledger: %+v", sheet.Chain)
	}

	// And a sheet built over a tampered ledger says so on its face.
	r.Events[0].At = MustParseMinute("07:00")
	if r.Month(2026, time.March, "shop", false).Chain.Intact {
		t.Error("a sheet over an edited ledger still claims the chain is intact")
	}
}

func TestSomebodyWhoLeftMidMonthStillHasTheirDays(t *testing.T) {
	r := marchRegister(t)
	if _, err := r.RetireStaff("mila", MustParseDate("2026-03-06")); err != nil {
		t.Fatal(err)
	}
	sheet := r.Month(2026, time.March, "shop", false)
	for _, row := range sheet.Rows {
		if row.Staff != "mila" {
			continue
		}
		if row.PresentDays != 5 {
			t.Errorf("present days = %d, want the five she worked", row.PresentDays)
		}
		// Days after she left are not working days and not absences: 2 to 6
		// March is five working days, with 1 March a Sunday.
		if row.Expected != 5 {
			t.Errorf("working days = %d, want 5 up to her last day", row.Expected)
		}
		if row.AbsentDays != 0 {
			t.Errorf("absences = %d, want none after she left", row.AbsentDays)
		}
	}
}

// milaRow is Mila's line on the March 2026 sheet.
func milaRow(t *testing.T, r *Register) MonthRow {
	t.Helper()
	for _, row := range r.Month(2026, time.March, "shop", false).Rows {
		if row.Staff == "mila" {
			return row
		}
	}
	t.Fatal("mila is not on the sheet")
	return MonthRow{}
}

func TestRestDayHoursPastEightArePaidAt169PerCent(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-08", CheckIn, "08:00") // Sunday, ten hours
	punch(t, r, "mila", "2026-03-08", CheckOut, "18:00")
	// A four-hour Sunday as well: hours past eight are counted day by day, and
	// a short Sunday must not absorb the two extra hours of a long one.
	punch(t, r, "mila", "2026-03-15", CheckIn, "08:00")
	punch(t, r, "mila", "2026-03-15", CheckOut, "12:00")

	mila := milaRow(t, r)
	if mila.RestWorkedMinutes != 840 || mila.RestBeyondMinutes != 120 {
		t.Fatalf("rest minutes %d, past eight %d, want 840 and 120", mila.RestWorkedMinutes, mila.RestBeyondMinutes)
	}
	// 14 h at 130%: 61000 x 840/480 x 1.3 = 138775. Two of them at a further
	// 30% of the 130% rate: 15250 x 1.3 x 0.3 = 5947.5, rounded to 5948.
	if mila.RestDayMinor != 138775+5948 {
		t.Errorf("rest day pay = %d, want 144723", mila.RestDayMinor)
	}

	// Exactly eight hours earns nothing extra.
	eight := testRegister(t)
	punch(t, eight, "mila", "2026-03-08", CheckIn, "08:00")
	punch(t, eight, "mila", "2026-03-08", CheckOut, "16:00")
	if got := milaRow(t, eight).RestDayMinor; got != 79300 {
		t.Errorf("eight hours on a rest day = %d, want 79300 (130%%)", got)
	}
}

func TestAnIndianRestDayStaysAtDoubleHoweverLong(t *testing.T) {
	r := testRegister(t)
	r.Params = DefaultParams(India)
	punch(t, r, "mila", "2026-03-08", CheckIn, "08:00")
	punch(t, r, "mila", "2026-03-08", CheckOut, "18:00")
	if got := milaRow(t, r).RestDayMinor; got != 2*76250 {
		t.Errorf("ten hours = %d, want 152500, twice the ordinary rate throughout", got)
	}
}

func TestNightDifferentialFollowsTheRateOfTheHour(t *testing.T) {
	r := testRegister(t)
	// Monday 14:00 to 01:00: eight ordinary hours to 22:00, then three hours
	// that are both overtime and night.
	punch(t, r, "mila", "2026-03-02", CheckIn, "14:00")
	punch(t, r, "mila", "2026-03-02", CheckOut, "01:00")
	mila := milaRow(t, r)
	if mila.NightMinutes != 180 || mila.NightOvertimeMinutes != 180 {
		t.Fatalf("night %d, of it overtime %d, want 180 and 180", mila.NightMinutes, mila.NightOvertimeMinutes)
	}
	// 22875 for the three plain hours; 10% of 125% of it = 2859.4.
	if mila.NightMinor != 2859 {
		t.Errorf("night pay = %d, want 2859 (10%% of the overtime rate)", mila.NightMinor)
	}

	// Sunday 14:00 to 01:00: the same three hours at 10% of 169%.
	sunday := testRegister(t)
	punch(t, sunday, "mila", "2026-03-08", CheckIn, "14:00")
	punch(t, sunday, "mila", "2026-03-08", CheckOut, "01:00")
	if got := milaRow(t, sunday).NightMinor; got != 3866 { // 22875 x 1.69 x 0.1
		t.Errorf("rest-day night pay = %d, want 3866", got)
	}

	// Two sessions: only the night minutes after the eighth hour are overtime.
	split := testRegister(t)
	punch(t, split, "mila", "2026-03-02", CheckIn, "08:00")
	punch(t, split, "mila", "2026-03-02", CheckOut, "15:00")
	punch(t, split, "mila", "2026-03-02", CheckIn, "22:00")
	punch(t, split, "mila", "2026-03-02", CheckOut, "01:00")
	row := milaRow(t, split)
	if row.NightMinutes != 180 || row.NightOvertimeMinutes != 120 {
		t.Errorf("night %d, of it overtime %d, want 180 and 120", row.NightMinutes, row.NightOvertimeMinutes)
	}
}
