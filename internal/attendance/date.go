package attendance

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Date is a calendar day with no time and no zone. A working day is a day on a
// time sheet — "present on 3 March" — and a zone has no business near it.
// Comparing two time.Time values parsed in different zones is the classic way
// to put a punch on the wrong day, so the type carries only the three numbers.
type Date struct {
	Year  int        `json:"year"`
	Month time.Month `json:"month"`
	Day   int        `json:"day"`
}

// ISO is the only date format read or written: YYYY-MM-DD, which is what an
// <input type="date"> sends and what a spreadsheet sorts correctly.
const ISO = "2006-01-02"

// NewDate normalises as it builds, so NewDate(2026, 13, 1) is January 2027.
// Callers that need the stricter behaviour use ParseDate, which refuses a day
// that is not in its month.
func NewDate(year int, month time.Month, day int) Date {
	return fromTime(time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
}

func fromTime(t time.Time) Date {
	return Date{Year: t.Year(), Month: t.Month(), Day: t.Day()}
}

// Time is the midnight UTC instant of the day, used only as the engine for date
// arithmetic. It never escapes this package as a time.
func (d Date) Time() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, time.UTC)
}

// Zero reports whether the date was never set.
func (d Date) Zero() bool { return d.Year == 0 && d.Month == 0 && d.Day == 0 }

// String renders YYYY-MM-DD, or an empty string for a date that was never set.
func (d Date) String() string {
	if d.Zero() {
		return ""
	}
	return d.Time().Format(ISO)
}

func (d Date) Before(o Date) bool { return d.Time().Before(o.Time()) }
func (d Date) After(o Date) bool  { return d.Time().After(o.Time()) }
func (d Date) Equal(o Date) bool  { return d == o }

// Weekday is the day of the week the date falls on, used for weekly offs.
func (d Date) Weekday() time.Weekday { return d.Time().Weekday() }

// ParseDate reads YYYY-MM-DD and refuses a day that does not exist in its
// month, so 2026-02-30 and 2027-02-29 are errors rather than quietly becoming
// March. An empty string parses to the zero date without complaint, because
// "no date given" is a legitimate answer from a form.
func ParseDate(raw string) (Date, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return Date{}, nil
	}
	t, err := time.ParseInLocation(ISO, raw, time.UTC)
	if err != nil {
		return Date{}, fmt.Errorf("%q is not a date in YYYY-MM-DD form", raw)
	}
	// time.Parse normalises an impossible day instead of refusing it, so the
	// only reliable check is to format it back and compare.
	if t.Format(ISO) != raw {
		return Date{}, fmt.Errorf("%q is not a real date", raw)
	}
	return fromTime(t), nil
}

// MustParseDate is for tests and for literals in this repository, where a bad
// date is a bug rather than bad input.
func MustParseDate(raw string) Date {
	d, err := ParseDate(raw)
	if err != nil {
		panic(err)
	}
	return d
}

// MarshalJSON writes the date as the ISO string the interface expects, and the
// zero date as "" rather than an 0000-00-00 no date input will accept.
func (d Date) MarshalJSON() ([]byte, error) { return json.Marshal(d.String()) }

// UnmarshalJSON accepts the ISO string, and also the {year,month,day} object a
// data file written by an older build might hold.
func (d *Date) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		parsed, err := ParseDate(s)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	var shape struct {
		Year  int        `json:"year"`
		Month time.Month `json:"month"`
		Day   int        `json:"day"`
	}
	if err := json.Unmarshal(raw, &shape); err != nil {
		return fmt.Errorf("could not read a date from %s", string(raw))
	}
	if shape.Year == 0 && shape.Month == 0 && shape.Day == 0 {
		*d = Date{}
		return nil
	}
	*d = NewDate(shape.Year, shape.Month, shape.Day)
	return nil
}

// DaysBetween counts whole days from a to b, negative when b is earlier. It is
// exact across February in a leap year because it works in days of UTC
// midnight, where every day is the same length.
func DaysBetween(a, b Date) int {
	if a.Zero() || b.Zero() {
		return 0
	}
	return int(b.Time().Sub(a.Time()).Hours() / 24)
}

// AddDays moves a date by whole days.
func AddDays(d Date, days int) Date {
	if d.Zero() {
		return d
	}
	return fromTime(d.Time().AddDate(0, 0, days))
}

// DaysInMonth is the length of one month, 29 for February in a leap year.
func DaysInMonth(year int, month time.Month) int {
	// The zeroth day of the next month is the last day of this one.
	return time.Date(year, month+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// MonthDays lists every calendar day of a month, in order. The monthly sheet
// walks it rather than counting, because a weekly off and a holiday both need
// the actual weekday of each date.
func MonthDays(year int, month time.Month) []Date {
	last := DaysInMonth(year, month)
	out := make([]Date, 0, last)
	for day := 1; day <= last; day++ {
		out = append(out, Date{Year: year, Month: month, Day: day})
	}
	return out
}

// Today is the day on this machine, in this machine's own zone — the local day
// is the one a time sheet is kept in.
func Today() Date {
	now := time.Now()
	return NewDate(now.Year(), now.Month(), now.Day())
}

// Minute is a clock time as minutes since local midnight, 0 to 1439. A punch is
// a wall-clock reading — "checked in at 09:12" — and storing it as a count of
// minutes means no zone, no daylight saving and no seconds to round.
//
// A Minute of -1 means "no time given", which happens on a leave request or an
// owner's note, where there is no clock reading at all.
type Minute int

// NoMinute is the absent clock time.
const NoMinute Minute = -1

// MinutesInDay is the length of a day; a Minute is always below it.
const MinutesInDay = 24 * 60

// Set reports whether a clock time was given.
func (m Minute) Set() bool { return m >= 0 && m < MinutesInDay }

// String renders HH:MM, or an empty string when no time was given.
func (m Minute) String() string {
	if !m.Set() {
		return ""
	}
	return fmt.Sprintf("%02d:%02d", int(m)/60, int(m)%60)
}

// MarshalJSON writes HH:MM, and the absent time as "".
func (m Minute) MarshalJSON() ([]byte, error) { return json.Marshal(m.String()) }

// UnmarshalJSON accepts "HH:MM", "" and a bare number of minutes, so a data
// file written by hand in either shape still loads.
func (m *Minute) UnmarshalJSON(raw []byte) error {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		parsed, err := ParseMinute(s)
		if err != nil {
			return err
		}
		*m = parsed
		return nil
	}
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return fmt.Errorf("could not read a clock time from %s", string(raw))
	}
	if n < 0 || n >= MinutesInDay {
		*m = NoMinute
		return nil
	}
	*m = Minute(n)
	return nil
}

// ParseMinute reads a 24-hour clock time. It accepts "9:05" as well as "09:05"
// because a phone keyboard drops the leading zero, and "09:05:00" because a
// pasted time stamp carries seconds. An empty string is the absent time.
func ParseMinute(raw string) (Minute, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return NoMinute, nil
	}
	parts := strings.Split(raw, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return NoMinute, fmt.Errorf("%q is not a time in HH:MM form", raw)
	}
	var hour, minute int
	if _, err := fmt.Sscanf(parts[0], "%d", &hour); err != nil || len(parts[0]) == 0 || len(parts[0]) > 2 {
		return NoMinute, fmt.Errorf("%q is not a time in HH:MM form", raw)
	}
	if _, err := fmt.Sscanf(parts[1], "%d", &minute); err != nil || len(parts[1]) != 2 {
		return NoMinute, fmt.Errorf("%q is not a time in HH:MM form", raw)
	}
	if hour < 0 || hour > 23 || minute < 0 || minute > 59 {
		return NoMinute, fmt.Errorf("%q is not a time on a 24-hour clock", raw)
	}
	return Minute(hour*60 + minute), nil
}

// MustParseMinute is for tests and literals in this repository.
func MustParseMinute(raw string) Minute {
	m, err := ParseMinute(raw)
	if err != nil {
		panic(err)
	}
	return m
}

// Now is the clock time on this machine.
func Now() Minute {
	t := time.Now()
	return Minute(t.Hour()*60 + t.Minute())
}

// HoursMinutes renders a span of minutes as "7h 45m", which is how an owner
// reads a time sheet. Decimal hours are kept for the payroll columns only.
func HoursMinutes(minutes int) string {
	if minutes <= 0 {
		return "0h 00m"
	}
	return fmt.Sprintf("%dh %02dm", minutes/60, minutes%60)
}
