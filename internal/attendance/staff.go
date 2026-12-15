package attendance

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Staff is one person on the roster. The roster is a directory, not a ledger:
// a wrong spelling is corrected in place. What is never changed is the code,
// because every punch in the ledger points at it, and a person is never
// deleted — they are given a last working day, so the days they did work stay
// attributable to a named person.
type Staff struct {
	// Code is the short handle used in the ledger and in a WhatsApp message.
	// Lower case, hyphens, no spaces.
	Code string `json:"code"`
	// Name is what the person is called.
	Name string `json:"name"`
	// Phone is the WhatsApp number in international form, digits only, with
	// the country code and no plus. It is only ever used to build a wa.me
	// address for the owner to click.
	Phone string `json:"phone"`
	// Market decides which country's rules the person is read against.
	Market Market `json:"market"`
	// Site is the shop, branch or area they are attached to.
	Site string `json:"site"`
	// Field marks somebody who works away from the premises. In the
	// Philippines article 82 of the Labor Code excludes field personnel from
	// the hours-of-work provisions when their hours in the field cannot be
	// determined with reasonable certainty; keeping this register is one of
	// the things that can make them determinable. The flag is a label on the
	// sheet, not a rule the tool applies.
	Field bool `json:"field"`

	// JoinedOn is the first working day; days before it are not absences.
	JoinedOn Date `json:"joinedOn"`
	// LeftOn is the last working day, empty while they are still employed.
	LeftOn Date `json:"leftOn"`

	// ShiftStart and ShiftEnd are the expected clock times, used to measure a
	// late arrival and to word a reminder. Either may be unset.
	ShiftStart Minute `json:"shiftStart"`
	ShiftEnd   Minute `json:"shiftEnd"`

	// WeeklyOff is the rest day. Article 91 of the Philippine Labor Code
	// requires a rest period of not less than twenty-four consecutive hours
	// after every six consecutive normal working days; Indian State Shops and
	// Establishments Acts require a weekly holiday too. Sunday by default.
	WeeklyOff time.Weekday `json:"weeklyOff"`
	// SecondOff is an optional second rest day for a five-day week. A value of
	// -1 means there is not one.
	SecondOff int `json:"secondOff"`

	// DailyWageMinor is the day's wage in whole paise or centavos. Nought
	// means the sheet reports hours and days only and no money at all.
	DailyWageMinor int64 `json:"dailyWageMinor"`

	// Entitlements is the paid leave allowed in a year, by leave type. It is
	// whatever the contract or the State Act gives; this tool ships no figure
	// it cannot name a source for.
	Entitlements map[LeaveType]int `json:"entitlements"`

	// Notes is the owner's own note against the person.
	Notes string `json:"notes"`
}

// NoSecondOff is the SecondOff value for a six-day week.
const NoSecondOff = -1

// UnmarshalJSON decodes a roster row with the absent clock time, not midnight,
// as the starting value for the shift times, and a six-day week as the
// starting value for the second weekly off.
//
// Go's zero value for Minute is 00:00 and for SecondOff is Sunday, so a row
// that simply leaves the shift out would arrive claiming a midnight start —
// and every arrival after ten past midnight would be reported as hours late.
// The absent value has to be the default, not the start of the clock.
func (s *Staff) UnmarshalJSON(raw []byte) error {
	type wire Staff // a distinct type, so this method is not called again
	shadow := wire{ShiftStart: NoMinute, ShiftEnd: NoMinute, SecondOff: NoSecondOff}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&shadow); err != nil {
		return err
	}
	*s = Staff(shadow)
	return nil
}

var codePattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// NormaliseCode lower-cases a code and turns spaces and underscores into
// hyphens, so "Ravi Kumar" typed into the code box becomes "ravi-kumar"
// instead of being refused.
func NormaliseCode(raw string) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	raw = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			return r
		case r == ' ', r == '_', r == '-', r == '.':
			return '-'
		}
		return -1
	}, raw)
	for strings.Contains(raw, "--") {
		raw = strings.ReplaceAll(raw, "--", "-")
	}
	return strings.Trim(raw, "-")
}

// NormalisePhone keeps the digits of a number and drops everything an owner
// might type around them — a plus, spaces, brackets, hyphens. WhatsApp's own
// address format wants the country code and no plus, and a number saved
// locally as 09171234567 is not that, so a leading zero is refused with an
// explanation rather than quietly sent somewhere else.
func NormalisePhone(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	var digits strings.Builder
	for _, r := range raw {
		switch {
		case r >= '0' && r <= '9':
			digits.WriteRune(r)
		case r == '+', r == ' ', r == '-', r == '(', r == ')', r == '.':
			// punctuation an owner types around a number
		default:
			return "", fmt.Errorf("%q has a %q in it, which is not part of a phone number", raw, string(r))
		}
	}
	out := digits.String()
	if out == "" {
		return "", fmt.Errorf("%q has no digits in it", raw)
	}
	if strings.HasPrefix(out, "0") {
		return "", fmt.Errorf("%q starts with a nought, so it is a local number: write it with the country code instead, like 63 or 91 followed by the rest", raw)
	}
	if len(out) < 8 || len(out) > 15 {
		// E.164 allows fifteen digits at most, and no country's number is
		// shorter than eight once the country code is on the front.
		return "", fmt.Errorf("%q is %d digits, which is not a number with a country code on it", raw, len(out))
	}
	return out, nil
}

// Validate checks one roster row.
func (s Staff) Validate() error {
	if !codePattern.MatchString(s.Code) {
		return fmt.Errorf("%q is not a short code: use lower case letters, numbers and hyphens", s.Code)
	}
	if strings.TrimSpace(s.Name) == "" {
		return fmt.Errorf("%s has no name", s.Code)
	}
	if _, err := ParseMarket(string(s.Market)); err != nil {
		return err
	}
	if s.Phone != "" {
		if _, err := NormalisePhone(s.Phone); err != nil {
			return err
		}
	}
	if s.WeeklyOff < time.Sunday || s.WeeklyOff > time.Saturday {
		return fmt.Errorf("%s has a weekly off that is not a day of the week", s.Code)
	}
	if s.SecondOff != NoSecondOff && (s.SecondOff < int(time.Sunday) || s.SecondOff > int(time.Saturday)) {
		return fmt.Errorf("%s has a second off that is not a day of the week", s.Code)
	}
	if s.DailyWageMinor < 0 {
		return fmt.Errorf("%s has a negative day's wage", s.Code)
	}
	if !s.LeftOn.Zero() && !s.JoinedOn.Zero() && s.LeftOn.Before(s.JoinedOn) {
		return fmt.Errorf("%s left on %s, before joining on %s", s.Code, s.LeftOn, s.JoinedOn)
	}
	for leave, days := range s.Entitlements {
		if _, err := ParseLeaveType(string(leave)); err != nil {
			return fmt.Errorf("%s: %w", s.Code, err)
		}
		if days < 0 || days > 365 {
			return fmt.Errorf("%s has %d days of %s leave, which is not a year's entitlement", s.Code, days, leave)
		}
	}
	return nil
}

// Normalise tidies a row read from a form, a CSV or an older data file.
func (s Staff) Normalise() Staff {
	s.Code = NormaliseCode(s.Code)
	s.Name = strings.TrimSpace(s.Name)
	s.Site = strings.TrimSpace(s.Site)
	s.Notes = strings.TrimSpace(s.Notes)
	if phone, err := NormalisePhone(s.Phone); err == nil {
		s.Phone = phone
	}
	if _, err := ParseMarket(string(s.Market)); err != nil {
		s.Market = India
	} else {
		s.Market = Market(strings.ToUpper(strings.TrimSpace(string(s.Market))))
	}
	if s.SecondOff == int(s.WeeklyOff) {
		// A second off on the same day as the first is not a second off.
		s.SecondOff = NoSecondOff
	}
	if s.Entitlements == nil {
		s.Entitlements = map[LeaveType]int{}
	}
	return s
}

// Employed reports whether the person was on the books on a day. Days before
// they joined and after they left are not absences, and the roster says so
// rather than leaving a column of red in somebody's first month.
func (s Staff) Employed(on Date) bool {
	if !s.JoinedOn.Zero() && on.Before(s.JoinedOn) {
		return false
	}
	if !s.LeftOn.Zero() && on.After(s.LeftOn) {
		return false
	}
	return true
}

// RestDay reports whether a day is the person's weekly off.
func (s Staff) RestDay(on Date) bool {
	weekday := on.Weekday()
	if weekday == s.WeeklyOff {
		return true
	}
	return s.SecondOff != NoSecondOff && int(weekday) == s.SecondOff
}

// ExpectedStart is the clock time an arrival is measured against.
func (s Staff) ExpectedStart() Minute {
	if s.ShiftStart.Set() {
		return s.ShiftStart
	}
	return Minute(DefaultShiftStart)
}

// WaMe is the WhatsApp address for a prepared message, for the owner to click.
// It is a string this tool hands over and nothing more: no request is made from
// here, and the message is not sent until the owner presses send in WhatsApp.
func (s Staff) WaMe(text string) string {
	if s.Phone == "" {
		return ""
	}
	return WaMeLink(s.Phone, text)
}
