package attendance

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Money is kept in whole minor units — paise in India, centavos in the
// Philippines, a hundred to the major unit in both — and every amount in this
// package is an int64 of them. Nothing here is ever a float: a wage worked out
// in binary fractions is a wage that is a centavo out, and a time sheet that
// does not reconcile is worse than no time sheet.
//
// MinorPerMajor is the hundred.
const MinorPerMajor = 100

// MaxDailyWageMinor is the largest day's wage this tool will take. It is far
// above anything a micro-firm pays and exists to keep the multiplications in
// this file inside an int64 with room to spare.
const MaxDailyWageMinor int64 = 100_000_000

// roundDiv divides and rounds half away from zero, which is what a payroll
// clerk does with a fraction of a centavo. Integer division in Go truncates,
// which would shave a fraction off every overtime line in the sheet and leave
// the month a few units short.
func roundDiv(numerator, denominator int64) int64 {
	if denominator == 0 {
		return 0
	}
	if (numerator < 0) != (denominator < 0) {
		return (numerator - denominator/2) / denominator
	}
	return (numerator + denominator/2) / denominator
}

// FormatMinor renders an amount for the screen: "PHP 12,345.67". The grouping
// is plain thousands, which both markets read, and the two decimal places are
// always there because a wage slip has them.
func FormatMinor(minor int64, currency string) string {
	sign := ""
	if minor < 0 {
		sign = "-"
		minor = -minor
	}
	major := minor / MinorPerMajor
	rest := minor % MinorPerMajor
	digits := strconv.FormatInt(major, 10)
	var grouped strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(r)
	}
	amount := fmt.Sprintf("%s%s.%02d", sign, grouped.String(), rest)
	if currency = strings.TrimSpace(currency); currency != "" {
		return currency + " " + amount
	}
	return amount
}

// ParseMinor reads an amount typed as a decimal in major units — "1200.50" —
// into whole minor units, without ever making a float of it. More than two
// decimal places is an error rather than a silent rounding, because a wage
// entered as 1200.555 is a typing mistake somebody needs to see.
func ParseMinor(raw string) (int64, error) {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, ",", ""))
	if raw == "" {
		return 0, nil
	}
	negative := strings.HasPrefix(raw, "-")
	raw = strings.TrimPrefix(raw, "-")
	whole, fraction, _ := strings.Cut(raw, ".")
	if whole == "" {
		whole = "0"
	}
	major, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || major < 0 {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if len(fraction) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places, so it is not an amount in whole paise or centavos", raw)
	}
	for len(fraction) < 2 {
		fraction += "0"
	}
	minor, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not an amount", raw)
	}
	if major > MaxDailyWageMinor/MinorPerMajor {
		return 0, fmt.Errorf("%q is larger than this tool will take", raw)
	}
	total := major*MinorPerMajor + minor
	if negative {
		total = -total
	}
	return total, nil
}

// MonthRow is one person's month: the counts a roster gives, the hours the
// punches give, and — only when a day's wage has been entered — what the month
// comes to.
type MonthRow struct {
	Staff string `json:"staff"`
	Name  string `json:"name"`
	Site  string `json:"site"`
	Field bool   `json:"field"`

	// Expected is the working days in the month, rest days and days outside
	// employment taken out.
	Expected int `json:"expected"`
	// PresentDays, LeaveHalves, AbsentDays and RestDays account for every day.
	PresentDays int `json:"presentDays"`
	LeaveHalves int `json:"leaveHalves"`
	AbsentDays  int `json:"absentDays"`
	RestDays    int `json:"restDays"`
	// RestDaysWorked is weekly offs that were worked, which are paid at the
	// rest-day premium instead of counting as an ordinary present day.
	RestDaysWorked int `json:"restDaysWorked"`
	// OpenDays is days with a check-in and no check-out, which have no hours
	// against them and have to be settled before the sheet is used.
	OpenDays int `json:"openDays"`
	// BackDatedDays and CorrectedDays are days whose entries were written up
	// late or superseded by a correction. They are on the sheet because an
	// auditor will ask.
	BackDatedDays int `json:"backDatedDays"`
	CorrectedDays int `json:"correctedDays"`

	// WorkedMinutes is the hours on ordinary working days.
	WorkedMinutes int `json:"workedMinutes"`
	// RestWorkedMinutes is the hours worked on weekly offs.
	RestWorkedMinutes int `json:"restWorkedMinutes"`
	// RestBeyondMinutes is the part of those past a normal day's length,
	// counted day by day, which article 87 prices higher.
	RestBeyondMinutes int `json:"restBeyondMinutes"`
	// OvertimeMinutes is the part of the ordinary days beyond a normal day.
	OvertimeMinutes int `json:"overtimeMinutes"`
	// NightMinutes is the part of all of it inside the night window.
	NightMinutes int `json:"nightMinutes"`
	// NightOvertimeMinutes, NightRestMinutes and NightRestBeyondMinutes are
	// the parts of NightMinutes that were ordinary-day overtime, weekly-off
	// hours, and weekly-off hours past a normal day (inside the second).
	NightOvertimeMinutes   int `json:"nightOvertimeMinutes"`
	NightRestMinutes       int `json:"nightRestMinutes"`
	NightRestBeyondMinutes int `json:"nightRestBeyondMinutes"`
	// LateDays and LateMinutes are arrivals past the grace period.
	LateDays    int `json:"lateDays"`
	LateMinutes int `json:"lateMinutes"`
	// ShortMinutes is how far the present days fell short of full days.
	ShortMinutes int `json:"shortMinutes"`

	// Worked and Overtime are the minute totals in "7h 45m" form.
	Worked   string `json:"worked"`
	Overtime string `json:"overtime"`

	// PaidLeaveHalves is the part of LeaveHalves that is paid leave.
	PaidLeaveHalves int `json:"paidLeaveHalves"`

	// DailyWageMinor is the figure the pay columns are worked from.
	DailyWageMinor int64 `json:"dailyWageMinor"`
	// BasicMinor is present days and paid leave at the day's wage.
	BasicMinor int64 `json:"basicMinor"`
	// OvertimeMinor is the overtime hours at the ordinary rate plus the
	// overtime premium.
	OvertimeMinor int64 `json:"overtimeMinor"`
	// RestDayMinor is the hours worked on a weekly off at the ordinary rate
	// plus the rest-day premium, and the further premium past a normal day.
	RestDayMinor int64 `json:"restDayMinor"`
	// NightMinor is the night shift differential on top.
	NightMinor int64 `json:"nightMinor"`
	// GrossMinor is the four of them added up.
	GrossMinor int64 `json:"grossMinor"`
	// Gross is GrossMinor formatted with the currency.
	Gross string `json:"gross"`
	// Priced is false when no day's wage was entered, in which case the pay
	// columns are all nought and the sheet is hours and days only.
	Priced bool `json:"priced"`

	// Days is every day of the month in order, for the detail view.
	Days []DayRow `json:"days"`
}

// MonthSheet is the whole roster for one month: the sheet that feeds payroll.
type MonthSheet struct {
	Year  int        `json:"year"`
	Month time.Month `json:"month"`
	// Label is "March 2026".
	Label string     `json:"label"`
	Site  string     `json:"site"`
	Rows  []MonthRow `json:"rows"`

	// Totals across the roster.
	PresentDays   int    `json:"presentDays"`
	AbsentDays    int    `json:"absentDays"`
	LeaveHalves   int    `json:"leaveHalves"`
	WorkedMinutes int    `json:"workedMinutes"`
	Worked        string `json:"worked"`
	GrossMinor    int64  `json:"grossMinor"`
	Gross         string `json:"gross"`
	Currency      string `json:"currency"`

	// OpenDays and BackDatedDays across the roster, so the warning at the top
	// of the sheet is one number the owner can act on.
	OpenDays      int `json:"openDays"`
	BackDatedDays int `json:"backDatedDays"`
	// Chain is the state of the ledger the sheet was built from. A sheet built
	// on a ledger whose chain is broken says so on its face.
	Chain ChainCheck `json:"chain"`
	// PayBasis is the rates the amounts were worked out at, in words.
	PayBasis string `json:"payBasis"`
	// OutOfDate is the saved pay figures the sheet was worked out with that no
	// longer match the rule. A sheet built on them says so on its face.
	OutOfDate []Outdated `json:"outOfDate"`
}

// Month builds the monthly sheet. An empty site with allSites false narrows it
// to the unnamed main premises; allSites takes the whole firm.
func (r *Register) Month(year int, month time.Month, site string, allSites bool) MonthSheet {
	sheet := MonthSheet{
		Year:     year,
		Month:    month,
		Label:    fmt.Sprintf("%s %d", month.String(), year),
		Site:     site,
		Rows:     []MonthRow{},
		Currency: r.Params.Currency,
		Chain:    r.Verify(),

		PayBasis:  r.Params.PayBasis(),
		OutOfDate: []Outdated{},
	}
	for _, item := range r.Params.OutOfDate() {
		if item.Pay {
			sheet.OutOfDate = append(sheet.OutOfDate, item)
		}
	}
	days := MonthDays(year, month)

	for _, person := range r.Roster {
		if !allSites && person.Site != site {
			continue
		}
		row := r.monthRow(person, days)
		if row.Expected == 0 && row.PresentDays == 0 && row.RestDays == 0 && row.LeaveHalves == 0 {
			// Nobody who was not employed for a single day of the month.
			continue
		}
		sheet.Rows = append(sheet.Rows, row)
		sheet.PresentDays += row.PresentDays
		sheet.AbsentDays += row.AbsentDays
		sheet.LeaveHalves += row.LeaveHalves
		sheet.WorkedMinutes += row.WorkedMinutes + row.RestWorkedMinutes
		sheet.GrossMinor += row.GrossMinor
		sheet.OpenDays += row.OpenDays
		sheet.BackDatedDays += row.BackDatedDays
	}
	sheet.Worked = HoursMinutes(sheet.WorkedMinutes)
	sheet.Gross = FormatMinor(sheet.GrossMinor, r.Params.Currency)
	return sheet
}

func (r *Register) monthRow(person Staff, days []Date) MonthRow {
	row := MonthRow{
		Staff:          person.Code,
		Name:           person.Name,
		Site:           person.Site,
		Field:          person.Field,
		DailyWageMinor: person.DailyWageMinor,
		Days:           make([]DayRow, 0, len(days)),
	}

	for _, on := range days {
		day := r.DayRow(person, on)
		row.Days = append(row.Days, day)
		if day.Status == NotEmployed {
			continue
		}
		restDay := person.RestDay(on)
		if !restDay {
			row.Expected++
		}
		if day.BackDated {
			row.BackDatedDays++
		}
		if day.Corrected {
			row.CorrectedDays++
		}
		row.NightMinutes += day.NightMinutes
		if day.LateMinutes > 0 {
			row.LateDays++
			row.LateMinutes += day.LateMinutes
		}
		if day.Status == Open {
			row.OpenDays++
		}

		switch {
		case restDay && day.Minutes > 0:
			row.RestDaysWorked++
			row.RestWorkedMinutes += day.Minutes
			row.RestBeyondMinutes += day.OvertimeMinutes
			row.NightRestMinutes += day.NightMinutes
			row.NightRestBeyondMinutes += day.NightOverMinutes
		case restDay:
			row.RestDays++
		case day.Status == Present || day.Status == Open:
			row.PresentDays++
			row.WorkedMinutes += day.Minutes
			row.OvertimeMinutes += day.OvertimeMinutes
			row.NightOvertimeMinutes += day.NightOverMinutes
			row.ShortMinutes += day.ShortMinutes
		case day.Status == OnLeave:
			halves := 2
			if day.LeaveHalfDay {
				halves = 1
			}
			row.LeaveHalves += halves
			if day.LeaveType.Paid() {
				row.PaidLeaveHalves += halves
			}
			// A half day of leave is a half day worked, and the punches for it
			// are counted above only when there are any; a half day with no
			// punch is simply half a day of leave and half a day unaccounted
			// for, which the absent column does not claim either way.
		case day.Status == Absent:
			row.AbsentDays++
		}
	}

	row.Worked = HoursMinutes(row.WorkedMinutes + row.RestWorkedMinutes)
	row.Overtime = HoursMinutes(row.OvertimeMinutes)
	r.price(&row)
	return row
}

// price turns the hours into money, in whole minor units throughout.
//
// The basis is the day's wage, because that is the figure a micro-firm in
// either market actually has to hand. From it:
//
//   - a present day is a full day's wage. A day somebody worked short is still
//     a present day here, and the short time is reported in its own column for
//     the owner to decide about, because docking it is a decision about a
//     contract and not an arithmetic one this tool should make silently.
//   - paid leave is paid at the day's wage, a half day at half of it.
//   - an overtime minute is the day's wage split over a normal day's minutes,
//     plus the overtime premium.
//   - a minute worked on a weekly off is the same split, plus the rest-day
//     premium, and is not also counted as a present day. Past a normal day's
//     length on that day it earns the further premium on the rest-day rate.
//   - a minute inside the night window adds the night differential, taken on
//     the rate that minute is already paid at, or on the plain rate when the
//     settings say so.
func (r *Register) price(row *MonthRow) {
	wage := row.DailyWageMinor
	if wage <= 0 {
		return
	}
	if wage > MaxDailyWageMinor {
		wage = MaxDailyWageMinor
	}
	row.Priced = true
	normal := int64(r.Params.NormalMinutes)
	if normal <= 0 {
		normal = DefaultNormalMinutes
	}

	row.BasicMinor = wage*int64(row.PresentDays) + roundDiv(wage*int64(row.PaidLeaveHalves), 2)

	ordinary := func(minutes int) int64 { return roundDiv(wage*int64(minutes), normal) }
	part := func(amount int64, basisPoints int) int64 { return roundDiv(amount*int64(basisPoints), 10000) }
	// beyond is the further premium on weekly-off minutes past a normal day,
	// on top of the rest-day rate they already carry.
	beyond := func(minutes int) int64 {
		base := ordinary(minutes)
		return part(base+part(base, r.Params.RestDayOvertimeBasisPoints), r.Params.RestDayBeyondBasisPoints)
	}

	overtimeBase := ordinary(row.OvertimeMinutes)
	row.OvertimeMinor = overtimeBase + part(overtimeBase, r.Params.OvertimeBasisPoints)

	restBase := ordinary(row.RestWorkedMinutes)
	row.RestDayMinor = restBase + part(restBase, r.Params.RestDayOvertimeBasisPoints) + beyond(row.RestBeyondMinutes)

	nightBase := ordinary(row.NightMinutes)
	if r.Params.NightOnHourRate {
		nightBase += part(ordinary(row.NightOvertimeMinutes), r.Params.OvertimeBasisPoints) +
			part(ordinary(row.NightRestMinutes), r.Params.RestDayOvertimeBasisPoints) +
			beyond(row.NightRestBeyondMinutes)
	}
	row.NightMinor = part(nightBase, r.Params.NightBasisPoints)

	row.GrossMinor = row.BasicMinor + row.OvertimeMinor + row.RestDayMinor + row.NightMinor
	row.Gross = FormatMinor(row.GrossMinor, r.Params.Currency)
}
