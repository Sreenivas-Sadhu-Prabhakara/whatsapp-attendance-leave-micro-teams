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

	// DefaultWeeklyMinutes is forty-eight hours, the week beyond which the
	// Occupational Safety, Health and Working Conditions (Central) Rules, 2026
	// count overtime, under the OSH Code, 2020, in force 21 November 2025. The
	// same figure stood before that date in section 51 of the Factories Act,
	// 1948, and stands in most State Shops and Establishments Acts. Check your
	// own State's Act.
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

	// PHRestDayOvertimeBasisPoints is the premium article 93 of the Labor Code
	// requires for work on the scheduled rest day: at least thirty per cent of
	// the regular wage. It prices the first eight hours.
	PHRestDayOvertimeBasisPoints = 3000

	// PHRestDayBeyondBasisPoints is the further premium article 87 requires
	// for rest-day hours past eight: the rate of the first eight hours that
	// day plus at least thirty per cent of it, so 130% x 130% = 169% of the
	// ordinary hourly rate. A long-standing rule with no start date.
	// https://lawphil.net/statutes/presdecs/pd1974/pd_442_1974.html
	PHRestDayBeyondBasisPoints = 3000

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
	// section 27 of the OSH Code, 2020 (rule 69 of its Central Rules, 2026),
	// from 21 November 2025. Work before that date came under section 59 of the
	// Factories Act, 1948, and rule 25 of the Minimum Wages (Central) Rules,
	// 1950, at the same double rate. A shop or commercial establishment is
	// governed by its State's Shops and Establishments Act instead, and most
	// of those adopt twice the ordinary rate too. Check your State's Act.
	// https://prsindia.org/billtrack/the-occupational-safety-health-and-working-conditions-central-rules-2026
	INOvertimeBasisPoints = 10000

	// PHRetentionYears is how long a Philippine register is kept: three years
	// is the retention commonly cited for employment records under the Omnibus
	// Rules Implementing the Labor Code.
	PHRetentionYears = 3

	// INRetentionYears is how long an Indian wage or attendance register is
	// kept: five years after the last entry, under the Code on Wages (Central)
	// Rules, 2026 and the OSH (Central) Rules, 2026, notified 8 May 2026.
	// Those bind the central sphere; State rules follow one by one
	// (Maharashtra 5 November 2026, Delhi 20 November 2026).
	// https://www.taxmann.com/post/blog/wages-central-rules-2026-code-on-wages-chapter-wise-guide/
	INRetentionYears = 5

	// formerRetentionYears is the default both markets had in this tool before
	// 22 December 2026. An Indian register still holding it is told so.
	formerRetentionYears = 3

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
	// WeeklyMinutes is the owner's note of the weekly ceiling. Nothing uses it.
	WeeklyMinutes int `json:"weeklyMinutes"`
	// GraceMinutes is how late an arrival may be before it counts as late.
	GraceMinutes int `json:"graceMinutes"`

	// OvertimeBasisPoints is the premium over the ordinary rate, in basis
	// points: 2500 is plus twenty-five per cent, 10000 is double time.
	OvertimeBasisPoints int `json:"overtimeBasisPoints"`
	// RestDayOvertimeBasisPoints is the premium for hours worked on a weekly
	// off, up to a normal day's length.
	RestDayOvertimeBasisPoints int `json:"restDayOvertimeBasisPoints"`
	// RestDayBeyondBasisPoints is the further premium, taken on the rest-day
	// rate, for hours past a normal day on a weekly off. A register saved
	// before this field existed reads nought, which prices it as it always
	// was; OutOfDate says so and the owner decides.
	RestDayBeyondBasisPoints int `json:"restDayBeyondBasisPoints"`
	// NightBasisPoints is the night shift differential, added for each minute
	// inside the night window.
	NightBasisPoints int `json:"nightBasisPoints"`
	// NightOnHourRate takes the night differential on the rate the hour is
	// already paid at (overtime at night 125% x 110%) instead of on the plain
	// hourly rate. An older register reads false and is told so.
	NightOnHourRate bool `json:"nightOnHourRate"`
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
		RetentionYears: INRetentionYears,
	}
	switch market {
	case Philippines:
		p.OvertimeBasisPoints = PHOvertimeBasisPoints
		p.RestDayOvertimeBasisPoints = PHRestDayOvertimeBasisPoints
		p.RestDayBeyondBasisPoints = PHRestDayBeyondBasisPoints
		p.NightBasisPoints = PHNightDifferentialBasisPoints
		p.NightOnHourRate = true
		p.RetentionYears = PHRetentionYears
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
		"long rest day":    p.RestDayBeyondBasisPoints,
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

// Outdated is a saved figure that no longer matches the rule, with what the
// owner needs to decide about it. Nothing is changed until they take it.
type Outdated struct {
	Key string `json:"key"`
	// Text says what is saved, what the rule is and since when.
	Text string `json:"text"`
	// Action is the wording of the one button that takes the new figure.
	Action string `json:"action"`
	// Pay is true when the figure changes what the monthly sheet comes to.
	Pay bool `json:"pay"`
}

// OutOfDate lists the saved figures that an earlier version of this tool got
// wrong, or that belong to the other market.
func (p Params) OutOfDate() []Outdated {
	out := []Outdated{}
	// Until 22 December 2026 the settings screen kept the first market's
	// figures when the owner picked the other one, with no word about it.
	if other, found := p.otherMarketFigures(); found {
		return append(out, Outdated{
			Key: "other-market", Pay: true,
			Text: fmt.Sprintf("This register is set to %s, but its overtime, weekly-off and night figures are the ones this tool starts %s with. "+
				"An earlier version kept them when the market was changed, so check months already paid. "+
				"%s: %s.", p.Market.Label(), other.Market.Label(), p.Market.Label(), DefaultParams(p.Market).PayBasis()),
			Action: "Use the figures for " + p.Market.Label(),
		})
	}
	switch p.Market {
	case Philippines:
		if p.RestDayBeyondBasisPoints == 0 {
			out = append(out, Outdated{
				Key: "rest-day-beyond", Pay: true,
				Text: "These settings pay hours past a normal day on a weekly off at the same rate as the first eight. " +
					"Labor Code article 87 asks for at least 30% more on top of the rest-day rate for those hours: 130% x 130% = 169% of the hourly rate. " +
					"This was always the rule; this tool left it out until 22 December 2026, so check months already paid.",
				Action: "Pay 30% more past eight hours on a weekly off",
			})
		}
		if p.NightBasisPoints > 0 && !p.NightOnHourRate {
			out = append(out, Outdated{
				Key: "night-on-hour-rate", Pay: true,
				Text: "These settings take the night differential on the plain hourly rate, even for overtime and weekly-off hours. " +
					"The usual practice takes it on the rate that hour is already paid at, so overtime at night is 125% x 110% = 137.5%. " +
					"The Labor Code itself says only at least 10% of the regular wage; the higher reading is the safer one. This tool used the lower one until 22 December 2026.",
				Action: "Take the night differential on the hour's own rate",
			})
		}
	case India:
		if p.RetentionYears == formerRetentionYears {
			out = append(out, Outdated{
				Key: "retention",
				Text: "These settings keep the register for 3 years. The new wage and attendance register rules say 5 years after the last entry: " +
					"central rules since 8 May 2026, State rules following (Maharashtra 5 November 2026, Delhi 20 November 2026). " +
					"Destroy nothing older than 3 years until you have checked your State's rule.",
				Action: "Keep the register for 5 years",
			})
		}
	}
	return out
}

// otherMarketFigures is the other market's defaults, when this register's three
// premiums are exactly those.
func (p Params) otherMarketFigures() (Params, bool) {
	for _, market := range AllMarkets() {
		other := DefaultParams(market)
		if market != p.Market &&
			p.OvertimeBasisPoints == other.OvertimeBasisPoints &&
			p.RestDayOvertimeBasisPoints == other.RestDayOvertimeBasisPoints &&
			p.NightBasisPoints == other.NightBasisPoints {
			return other, true
		}
	}
	return Params{}, false
}

// PayBasis says in one line what the sheet's amounts are worked out at, so a
// reader can tell which rates were applied. Percentages are of the hourly rate.
func (p Params) PayBasis() string {
	percent := func(basisPoints int64) string {
		text := fmt.Sprintf("%d.%02d", basisPoints/100, basisPoints%100)
		return strings.TrimSuffix(strings.TrimRight(text, "0"), ".") + "%"
	}
	rest := 10000 + int64(p.RestDayOvertimeBasisPoints)
	day := HoursMinutes(p.NormalMinutes)
	text := fmt.Sprintf("past %s on a working day %s", day, percent(10000+int64(p.OvertimeBasisPoints)))
	if p.RestDayBeyondBasisPoints > 0 {
		text += fmt.Sprintf("; weekly off %s up to %s and %s past it",
			percent(rest), day, percent(rest*(10000+int64(p.RestDayBeyondBasisPoints))/10000))
	} else {
		text += fmt.Sprintf("; weekly off %s for every hour", percent(rest))
	}
	if p.NightBasisPoints == 0 {
		return text + "; no night differential"
	}
	on := "the plain hourly rate"
	if p.NightOnHourRate {
		on = "that hour's own rate"
	}
	return text + fmt.Sprintf("; %s to %s adds %s of %s", p.NightStart, p.NightEnd, percent(int64(p.NightBasisPoints)), on)
}

// TakeFigure replaces one out-of-date figure with the current one and leaves
// every other setting as it is.
func (p Params) TakeFigure(key string) (Params, error) {
	for _, item := range p.OutOfDate() {
		if item.Key != key {
			continue
		}
		switch key {
		case "other-market":
			// Hours, grace, business and headcount are the firm's own and stay.
			other, _ := p.otherMarketFigures()
			fresh := DefaultParams(p.Market)
			p.OvertimeBasisPoints = fresh.OvertimeBasisPoints
			p.RestDayOvertimeBasisPoints = fresh.RestDayOvertimeBasisPoints
			p.RestDayBeyondBasisPoints = fresh.RestDayBeyondBasisPoints
			p.NightBasisPoints = fresh.NightBasisPoints
			p.NightOnHourRate = fresh.NightOnHourRate
			if p.Currency == other.Currency {
				p.Currency = fresh.Currency
			}
			if p.RetentionYears < fresh.RetentionYears {
				p.RetentionYears = fresh.RetentionYears
			}
		case "rest-day-beyond":
			p.RestDayBeyondBasisPoints = PHRestDayBeyondBasisPoints
		case "night-on-hour-rate":
			p.NightOnHourRate = true
		case "retention":
			p.RetentionYears = INRetentionYears
		}
		return p, nil
	}
	return p, fmt.Errorf("%q is not a figure waiting to be updated", key)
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
