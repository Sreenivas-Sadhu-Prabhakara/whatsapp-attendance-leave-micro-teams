package attendance

import (
	"strings"
	"testing"
	"time"
)

func TestNormaliseCodeTakesWhatSomebodyTypes(t *testing.T) {
	cases := map[string]string{
		"Ravi Kumar":  "ravi-kumar",
		"  MILA  ":    "mila",
		"ariel_s":     "ariel-s",
		"j.dela.cruz": "j-dela-cruz",
		"Ravi—Kumar":  "ravikumar",
		"--x--":       "x",
	}
	for raw, want := range cases {
		if got := NormaliseCode(raw); got != want {
			t.Errorf("NormaliseCode(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestACodeIsNeverSilentlyRenamed(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")

	// Changing the name is fine: a misspelt name is a misspelt name.
	person := mustStaff(t, r, "mila")
	person.Name = "Milagros Reyes"
	if _, err := r.PutStaff(person); err != nil {
		t.Fatal(err)
	}
	if got := r.NameOf("mila"); got != "Milagros Reyes" {
		t.Errorf("name = %q, want the correction to have taken", got)
	}

	// Saving under a new code makes a new person rather than renaming the old
	// one, so the punch that points at the old code is never orphaned. Trying
	// it with the same number is refused outright, which is the guard that
	// stops a "rename" quietly becoming a duplicate.
	renamed := person
	renamed.Code = "milagros"
	if _, err := r.PutStaff(renamed); err == nil {
		t.Fatal("a second row went in on the same WhatsApp number")
	}
	renamed.Phone = ""
	if _, err := r.PutStaff(renamed); err != nil {
		t.Fatal(err)
	}
	if len(r.Roster) != 3 {
		t.Fatalf("the roster holds %d rows, want the original code kept", len(r.Roster))
	}
	if got, _ := r.Event(1); got.Staff != "mila" {
		t.Errorf("the punch now points at %q", got.Staff)
	}
	if got := r.NameOf("mila"); got != "Milagros Reyes" {
		t.Errorf("the original row now reads %q", got)
	}
}

func TestTwoPeopleCannotShareOneWhatsAppNumber(t *testing.T) {
	r := testRegister(t)
	_, err := r.PutStaff(Staff{
		Code: "nina", Name: "Nina", Market: Philippines, Phone: "639171234567",
		SecondOff: NoSecondOff, WeeklyOff: time.Sunday,
	})
	if err == nil {
		t.Fatal("a second person was added on Mila's number; the messages would go to the wrong person")
	}
	if !strings.Contains(err.Error(), "Mila") {
		t.Errorf("the error %q does not say who already has it", err)
	}
}

func TestRosterRowsAreValidated(t *testing.T) {
	bad := []Staff{
		{Code: "", Name: "No Code", Market: India, SecondOff: NoSecondOff},
		{Code: "Nina Patel", Name: "Nina", Market: India, SecondOff: NoSecondOff},
		{Code: "nina", Name: "", Market: India, SecondOff: NoSecondOff},
		{Code: "nina", Name: "Nina", Market: "US", SecondOff: NoSecondOff},
		{Code: "nina", Name: "Nina", Market: India, SecondOff: NoSecondOff, WeeklyOff: 9},
		{Code: "nina", Name: "Nina", Market: India, SecondOff: 9},
		{Code: "nina", Name: "Nina", Market: India, SecondOff: NoSecondOff, DailyWageMinor: -1},
		{Code: "nina", Name: "Nina", Market: India, SecondOff: NoSecondOff, Phone: "09812345678"},
		{Code: "nina", Name: "Nina", Market: India, SecondOff: NoSecondOff,
			JoinedOn: MustParseDate("2026-03-01"), LeftOn: MustParseDate("2026-02-01")},
		{Code: "nina", Name: "Nina", Market: India, SecondOff: NoSecondOff,
			Entitlements: map[LeaveType]int{Casual: 400}},
		{Code: "nina", Name: "Nina", Market: India, SecondOff: NoSecondOff,
			Entitlements: map[LeaveType]int{"sabbatical": 2}},
	}
	for i, person := range bad {
		if err := person.Validate(); err == nil {
			t.Errorf("case %d: %+v was accepted", i, person)
		}
	}
}

func TestEmployedAndRestDayBoundTheRoster(t *testing.T) {
	person := Staff{
		Code: "nina", Name: "Nina", Market: India, SecondOff: int(time.Saturday),
		WeeklyOff: time.Sunday,
		JoinedOn:  MustParseDate("2026-02-01"), LeftOn: MustParseDate("2026-03-31"),
	}
	cases := map[string]bool{
		"2026-01-31": false,
		"2026-02-01": true, // the first day counts
		"2026-03-31": true, // and so does the last
		"2026-04-01": false,
	}
	for day, want := range cases {
		if got := person.Employed(MustParseDate(day)); got != want {
			t.Errorf("Employed(%s) = %t, want %t", day, got, want)
		}
	}
	// 2026-03-07 is a Saturday, 2026-03-08 a Sunday, 2026-03-09 a Monday.
	if !person.RestDay(MustParseDate("2026-03-07")) || !person.RestDay(MustParseDate("2026-03-08")) {
		t.Error("a five-day week should rest on both Saturday and Sunday")
	}
	if person.RestDay(MustParseDate("2026-03-09")) {
		t.Error("Monday is not a rest day")
	}
}

func TestRetireKeepsThePersonAndTheirDays(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")
	punch(t, r, "mila", "2026-03-03", CheckOut, "17:00")

	if _, err := r.RetireStaff("mila", MustParseDate("2026-01-01")); err == nil {
		t.Error("somebody left before they joined")
	}
	if _, err := r.RetireStaff("mila", Date{}); err == nil {
		t.Error("a last day of nothing was accepted")
	}
	if _, err := r.RetireStaff("nobody", MustParseDate("2026-03-31")); err == nil {
		t.Error("somebody who is not on the roster was retired")
	}
	if _, err := r.RetireStaff("mila", MustParseDate("2026-03-31")); err != nil {
		t.Fatal(err)
	}
	if _, found := r.Staff("mila"); !found {
		t.Fatal("retiring removed the person from the roster")
	}
	if got := dayRow(t, r, "mila", "2026-03-03").Minutes; got != 540 {
		t.Errorf("the day worked before leaving now reads %d minutes", got)
	}
	if got := dayRow(t, r, "mila", "2026-04-01").Status; got != NotEmployed {
		t.Errorf("the day after leaving is %s, want not-employed", got)
	}
}

func TestParamsAreValidated(t *testing.T) {
	good := DefaultParams(Philippines)
	if err := good.Validate(); err != nil {
		t.Fatalf("the Philippine defaults do not validate: %v", err)
	}
	if err := DefaultParams(India).Validate(); err != nil {
		t.Fatalf("the Indian defaults do not validate: %v", err)
	}

	mutations := []func(*Params){
		func(p *Params) { p.Market = "US" },
		func(p *Params) { p.NormalMinutes = 0 },
		func(p *Params) { p.NormalMinutes = 2000 },
		func(p *Params) { p.WeeklyMinutes = 60 },
		func(p *Params) { p.GraceMinutes = -1 },
		func(p *Params) { p.GraceMinutes = 500 },
		func(p *Params) { p.OvertimeBasisPoints = -1 },
		func(p *Params) { p.NightBasisPoints = 200000 },
		func(p *Params) { p.RetentionYears = 0 },
		func(p *Params) { p.Headcount = -2 },
		func(p *Params) { p.Currency = "a very long currency" },
	}
	for i, mutate := range mutations {
		candidate := good
		mutate(&candidate)
		if err := candidate.Validate(); err == nil {
			t.Errorf("mutation %d was accepted: %+v", i, candidate)
		}
	}
}

func TestParamsNormaliseFillsInAnEmptyFile(t *testing.T) {
	// What a data file written without these fields decodes to: zeroes, which
	// would mean every minute is overtime and the night window has no width.
	empty := Params{}.Normalise()
	if err := empty.Validate(); err != nil {
		t.Fatalf("a register with no settings does not validate after Normalise: %v", err)
	}
	if empty.NormalMinutes != DefaultNormalMinutes {
		t.Errorf("normal minutes = %d, want the eight-hour default", empty.NormalMinutes)
	}
	if empty.Market != India {
		t.Errorf("market = %q, want the fallback", empty.Market)
	}
	if empty.NightStart == empty.NightEnd {
		t.Error("the night window has no width")
	}
	if empty.Currency == "" {
		t.Error("no currency")
	}
}

func TestTheIndianDefaultsShipNoNightDifferential(t *testing.T) {
	// Several State Acts restrict night work rather than pricing it, and we
	// found no national figure, so the tool asserts none.
	india := DefaultParams(India)
	if india.NightBasisPoints != 0 {
		t.Errorf("night premium = %d basis points for India, want none asserted", india.NightBasisPoints)
	}
	if india.OvertimeBasisPoints != INOvertimeBasisPoints {
		t.Errorf("overtime premium = %d, want twice the ordinary rate", india.OvertimeBasisPoints)
	}
	ph := DefaultParams(Philippines)
	if ph.OvertimeBasisPoints != PHOvertimeBasisPoints || ph.RestDayOvertimeBasisPoints != PHRestDayOvertimeBasisPoints {
		t.Errorf("the Philippine premiums are %d and %d, want article 87's 25 and 30 per cent",
			ph.OvertimeBasisPoints, ph.RestDayOvertimeBasisPoints)
	}
	if ph.NightBasisPoints != PHNightDifferentialBasisPoints {
		t.Errorf("night premium = %d, want article 86's ten per cent", ph.NightBasisPoints)
	}
}

func TestLeaveTypesFollowTheMarket(t *testing.T) {
	india := LeaveTypesFor(India)
	for _, want := range []LeaveType{Casual, Sick, Earned} {
		if !contains(india, want) {
			t.Errorf("the Indian list %v is missing %s", india, want)
		}
	}
	if contains(india, ServiceIncentive) {
		t.Error("service incentive leave is offered on an Indian register")
	}
	ph := LeaveTypesFor(Philippines)
	if !contains(ph, ServiceIncentive) {
		t.Errorf("the Philippine list %v is missing service incentive leave", ph)
	}
	for _, market := range AllMarkets() {
		if !contains(LeaveTypesFor(market), Unpaid) {
			t.Errorf("%s has no unpaid leave", market)
		}
	}
	if Unpaid.Paid() || !Casual.Paid() {
		t.Error("whether a leave type is paid is the wrong way round")
	}
}

func contains(list []LeaveType, want LeaveType) bool {
	for _, candidate := range list {
		if candidate == want {
			return true
		}
	}
	return false
}

func TestSitesAndCodesComeBackInOrder(t *testing.T) {
	r := testRegister(t)
	if _, err := r.PutStaff(Staff{
		Code: "ben", Name: "Ben", Market: Philippines, Site: "van",
		SecondOff: NoSecondOff, WeeklyOff: time.Sunday,
	}); err != nil {
		t.Fatal(err)
	}
	sites := r.Sites()
	if len(sites) != 2 || sites[0] != "shop" || sites[1] != "van" {
		t.Errorf("sites = %v, want shop then van", sites)
	}
	if got := len(r.Codes()); got != 3 {
		t.Errorf("%d codes, want 3", got)
	}
	if got := r.NameOf("not-here"); got != "not-here" {
		t.Errorf("NameOf for an unknown code = %q, want the code back", got)
	}
}

func TestRetentionDefaultFollowsTheMarket(t *testing.T) {
	if got := DefaultParams(India).RetentionYears; got != 5 {
		t.Errorf("India keeps the register %d years, want 5", got)
	}
	if got := DefaultParams(Philippines).RetentionYears; got != 3 {
		t.Errorf("the Philippines keeps the register %d years, want 3", got)
	}
}

func TestOutOfDateFiguresAreNamedAndTakenOneAtATime(t *testing.T) {
	for _, market := range AllMarkets() {
		if left := DefaultParams(market).OutOfDate(); len(left) != 0 {
			t.Errorf("the %s defaults are reported out of date: %+v", market, left)
		}
	}

	old := DefaultParams(Philippines)
	old.RestDayBeyondBasisPoints, old.NightOnHourRate, old.OvertimeBasisPoints = 0, false, 4000
	if got := len(old.OutOfDate()); got != 2 {
		t.Fatalf("%d figures out of date, want 2", got)
	}
	taken, err := old.TakeFigure("rest-day-beyond")
	if err != nil {
		t.Fatal(err)
	}
	want := old
	want.RestDayBeyondBasisPoints = 3000
	if taken != want {
		t.Errorf("taking one figure changed something else:\n got %+v\nwant %+v", taken, want)
	}
	if _, err := taken.TakeFigure("rest-day-beyond"); err == nil {
		t.Error("a figure that is already current was taken again")
	}

	india := DefaultParams(India)
	india.RetentionYears = 3
	taken, err = india.TakeFigure("retention")
	if err != nil || taken.RetentionYears != 5 {
		t.Errorf("retention = %d, %v; want 5", taken.RetentionYears, err)
	}
}

// Picking the Philippines used to keep India's figures: double time by day and
// no night differential at all, with nothing said.
func TestARegisterHoldingTheOtherMarketsFiguresIsNamed(t *testing.T) {
	p := DefaultParams(India)
	p.Market, p.Business, p.GraceMinutes = Philippines, "Reyes Aircon", 5
	items := p.OutOfDate()
	if len(items) != 1 || items[0].Key != "other-market" || !items[0].Pay {
		t.Fatalf("got %+v, want the one other-market notice", items)
	}
	got, err := p.TakeFigure("other-market")
	if err != nil {
		t.Fatal(err)
	}
	want := DefaultParams(Philippines)
	want.Business, want.GraceMinutes, want.RetentionYears = "Reyes Aircon", 5, 5
	if got != want {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
	if left := got.OutOfDate(); len(left) != 0 {
		t.Errorf("still out of date: %+v", left)
	}

	p = DefaultParams(Philippines)
	p.Market = India
	if got, err = p.TakeFigure("other-market"); err != nil || got != DefaultParams(India) {
		t.Errorf("India: got %+v, %v", got, err)
	}
}

func TestPayBasisNamesTheRatesApplied(t *testing.T) {
	ph := DefaultParams(Philippines)
	want := "past 8h 00m on a working day 125%; weekly off 130% up to 8h 00m and 169% past it; 22:00 to 06:00 adds 10% of that hour's own rate"
	if got := ph.PayBasis(); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	want = "past 8h 00m on a working day 200%; weekly off 200% for every hour; no night differential"
	if got := DefaultParams(India).PayBasis(); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	ph.RestDayOvertimeBasisPoints, ph.NightOnHourRate = 3550, false
	if got := ph.PayBasis(); !strings.Contains(got, "135.5% up to 8h 00m and 176.15% past it") || !strings.Contains(got, "the plain hourly rate") {
		t.Errorf("got %q", got)
	}
}
