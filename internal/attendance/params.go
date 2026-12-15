package attendance

import (
	"fmt"
	"strings"
)

// Market is the country whose labour rules the owner is working under. It
// changes the wording, the default working-time figures and the leave types on
// offer — nothing else. A register can hold staff in either market.
type Market string

const (
	India       Market = "IN"
	Philippines Market = "PH"
)

// Label is the market's name for a dropdown.
func (m Market) Label() string {
	switch m {
	case India:
		return "India"
	case Philippines:
		return "Philippines"
	}
	return string(m)
}

// AllMarkets is every market this tool knows, in the order they are offered.
func AllMarkets() []Market { return []Market{India, Philippines} }

// ParseMarket reads a market code from a form or a CSV.
func ParseMarket(raw string) (Market, error) {
	switch Market(strings.ToUpper(strings.TrimSpace(raw))) {
	case India:
		return India, nil
	case Philippines:
		return Philippines, nil
	case "":
		return "", fmt.Errorf("a market is needed: IN or PH")
	}
	return "", fmt.Errorf("%q is not a market this tool knows: use IN or PH", raw)
}

// Working-time defaults. Every one of them is editable, because the rule that
// actually binds a micro-firm is a state Act in India and a Labor Code article
// read against an exemption in the Philippines, and neither resolves to a
// single number this tool could assert for everybody.
const (
	// DefaultNormalMinutes is eight hours. In the Philippines that is article
	// 83 of the Labor Code (Presidential Decree No. 442, as amended): the
	// normal hours of work shall not exceed eight hours a day. In India the
	// daily ceiling is set by each State's Shops and Establishments Act, and
	// eight is the common figure rather than a national one.
	DefaultNormalMinutes = 8 * 60

	// DefaultWeeklyMinutes is forty-eight hours, which is the weekly ceiling
	// in the Factories Act, 1948 (section 51) and in most State Shops and
	// Establishments Acts. Check your own State's Act.
	DefaultWeeklyMinutes = 48 * 60

	// DefaultGraceMinutes is how late an arrival may be before the sheet calls
	// it late. It is this tool's own convention and no law fixes it.
	DefaultGraceMinutes = 10

	// DefaultShiftStart is the time an arrival is measured against when a staff
	// member has no shift of their own.
	DefaultShiftStart = 9 * 60

	// PHOvertimeBasisPoints is the Philippine overtime premium on an ordinary
	// working day: article 87 of the Labor Code requires the regular wage plus
	// at least twenty-five per cent of it for work beyond eight hours.
	PHOvertimeBasisPoints = 2500

	// PHRestDayOvertimeBasisPoints is the premium article 87 requires for
	// overtime worked on a rest day or a holiday: at least thirty per cent.
	PHRestDayOvertimeBasisPoints = 3000

	// PHNightDifferentialBasisPoints is article 86: not less than ten per cent
	// of the regular wage for each hour of work between ten in the evening and
	// six in the morning.
	PHNightDifferentialBasisPoints = 1000

	// PHNightStart and PHNightEnd bound the night shift differential window of
	// article 86, as minutes of the clock.
	PHNightStart = 22 * 60
	PHNightEnd   = 6 * 60

	// PHServiceIncentiveLeaveDays is article 95: five days of leave with pay a
	// year after one year of service. Article 95(b) exempts establishments
	// regularly employing fewer than ten employees, which is most of the teams
	// this tool is built for — see SmallEstablishmentCeiling.
	PHServiceIncentiveLeaveDays = 5

	// SmallEstablishmentCeiling is the headcount below which the Philippine
	// service incentive leave does not apply under article 95(b). It is a
	// count of employees, not of this register's rows.
	SmallEstablishmentCeiling = 10

	// INOvertimeBasisPoints is a doubling of the ordinary rate — the figure in
	// section 59 of the Factories Act, 1948, and in rule 25 of the Minimum
	// Wages (Central) Rules, 1950. A shop or commercial establishment is
	// governed by its State's Shops and Establishments Act instead, and most
	// of those adopt twice the ordinary rate too. Check your State's Act.
	INOvertimeBasisPoints = 10000

	// DefaultRetentionYears is how long the register is kept. Three years is
	// the retention commonly cited for employment records under the Omnibus
	// Rules Implementing the Labor Code of the Philippines; India's period is
	// set State by State. Check the current rule where you are.
	DefaultRetentionYears = 3

	// MinReasonLength is the shortest reason this tool accepts for a late or
	// corrective entry. "ok" explains nothing to an inspector.
	MinReasonLength = 6
)

// Params are the working-time figures the sheet is computed with. They sit in
// the data file so an owner sets them once.
type Params struct {
	Market Market `json:"market"`

	// Business is what the owner calls the firm, printed on the sheet and used
	// in the prepared messages.
	Business string `json:"business"`

	// NormalMinutes is a full working day; anything beyond it is overtime.
	NormalMinutes int `json:"normalMinutes"`
	// WeeklyMinutes is the weekly ceiling, reported but not enforced.
	WeeklyMinutes int `json:"weeklyMinutes"`
	// GraceMinutes is how late an arrival may be before it counts as late.
	GraceMinutes int `json:"graceMinutes"`

	// OvertimeBasisPoints is the premium over the ordinary rate, in basis
	// points: 2500 is plus twenty-five per cent, 10000 is double time.
	OvertimeBasisPoints int `json:"overtimeBasisPoints"`
	// RestDayOvertimeBasisPoints is the premium for hours worked on a weekly
	// off or a holiday.
	RestDayOvertimeBasisPoints int `json:"restDayOvertimeBasisPoints"`
	// NightBasisPoints is the night shift differential, added for each minute
	// inside the night window.
	NightBasisPoints int `json:"nightBasisPoints"`
	// NightStart and NightEnd bound the night window, as clock minutes.
	NightStart Minute `json:"nightStart"`
	NightEnd   Minute `json:"nightEnd"`

	// Currency is the symbol printed beside an amount. The arithmetic itself
	// is in whole paise or centavos and never in a decimal.
	Currency string `json:"currency"`

	// RetentionYears is how long the register is to be kept, shown as a
	// reminder on the data screen.
	RetentionYears int `json:"retentionYears"`

	// Headcount is the number of employees the establishment regularly
	// employs, which decides whether the Philippine service incentive leave
	// applies at all. Left at nought, the register's own active headcount is
	// used.
	Headcount int `json:"headcount"`
}

// DefaultParams are the figures a new register starts with.
func DefaultParams(market Market) Params {
	p := Params{
		Market:         market,
		NormalMinutes:  DefaultNormalMinutes,
		WeeklyMinutes:  DefaultWeeklyMinutes,
		GraceMinutes:   DefaultGraceMinutes,
		NightStart:     Minute(PHNightStart),
		NightEnd:       Minute(PHNightEnd),
		RetentionYears: DefaultRetentionYears,
	}
	switch market {
	case Philippines:
		p.OvertimeBasisPoints = PHOvertimeBasisPoints
		p.RestDayOvertimeBasisPoints = PHRestDayOvertimeBasisPoints
		p.NightBasisPoints = PHNightDifferentialBasisPoints
		p.Currency = "PHP"
	default:
		p.Market = India
		p.OvertimeBasisPoints = INOvertimeBasisPoints
		p.RestDayOvertimeBasisPoints = INOvertimeBasisPoints
		// India has no national night differential. Several State Acts restrict
		// night work rather than pricing it, so this tool asserts no figure.
		p.NightBasisPoints = 0
		p.Currency = "INR"
	}
	return p
}

// Validate refuses figures that would make the sheet nonsense. A premium is
// taken in basis points precisely so that a rate typed as 25 instead of 2500
// is a visible quarter of one per cent rather than a silent disaster, and the
// interface says so beside the field.
func (p Params) Validate() error {
	if _, err := ParseMarket(string(p.Market)); err != nil {
		return err
	}
	if p.NormalMinutes < 60 || p.NormalMinutes > MinutesInDay {
		return fmt.Errorf("a normal working day of %d minutes is not a working day", p.NormalMinutes)
	}
	if p.WeeklyMinutes < p.NormalMinutes || p.WeeklyMinutes > 7*MinutesInDay {
		return fmt.Errorf("a working week of %d minutes is shorter than a working day", p.WeeklyMinutes)
	}
	if p.GraceMinutes < 0 || p.GraceMinutes > 240 {
		return fmt.Errorf("a grace period of %d minutes is not a grace period", p.GraceMinutes)
	}
	for name, bp := range map[string]int{
		"overtime":         p.OvertimeBasisPoints,
		"rest day":         p.RestDayOvertimeBasisPoints,
		"night difference": p.NightBasisPoints,
	} {
		if bp < 0 || bp > 100000 {
			return fmt.Errorf("a %s premium of %d basis points is outside 0 to 100000", name, bp)
		}
	}
	if !p.NightStart.Set() || !p.NightEnd.Set() {
		return fmt.Errorf("the night window needs a start and an end on the clock")
	}
	if p.RetentionYears < 1 || p.RetentionYears > 50 {
		return fmt.Errorf("a retention period of %d years is not a retention period", p.RetentionYears)
	}
	if p.Headcount < 0 || p.Headcount > 100000 {
		return fmt.Errorf("a headcount of %d is not a headcount", p.Headcount)
	}
	if len(p.Currency) > 8 {
		return fmt.Errorf("%q is too long to be a currency", p.Currency)
	}
	return nil
}

// Normalise fills in anything a hand-edited or older data file left out, so a
// missing figure becomes the default rather than a zero that silently makes
// every day overtime.
func (p Params) Normalise() Params {
	defaults := DefaultParams(p.Market)
	if _, err := ParseMarket(string(p.Market)); err != nil {
		defaults = DefaultParams(India)
		p.Market = India
	}
	if p.NormalMinutes <= 0 {
		p.NormalMinutes = defaults.NormalMinutes
	}
	if p.WeeklyMinutes <= 0 {
		p.WeeklyMinutes = defaults.WeeklyMinutes
	}
	if p.GraceMinutes < 0 {
		p.GraceMinutes = defaults.GraceMinutes
	}
	if p.RetentionYears <= 0 {
		p.RetentionYears = defaults.RetentionYears
	}
	// A window of no width is the shape a data file written without these
	// fields takes, because Go's zero value for a clock time is midnight. It
	// is not a window, so it becomes the default one; an owner who wants no
	// night differential sets the premium to nought instead.
	if !p.NightStart.Set() || !p.NightEnd.Set() || p.NightStart == p.NightEnd {
		p.NightStart = defaults.NightStart
		p.NightEnd = defaults.NightEnd
	}
	if strings.TrimSpace(p.Currency) == "" {
		p.Currency = defaults.Currency
	}
	p.Business = strings.TrimSpace(p.Business)
	p.Currency = strings.TrimSpace(p.Currency)
	return p
}
