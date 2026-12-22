package attendance

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// The register is kept so that it can be shown to somebody. Both markets
// expect employment records to be produced on demand — in the Philippines the
// Omnibus Rules Implementing the Labor Code require employment records to be
// kept at or about the workplace, and in India each State's Shops and
// Establishments Act carries a register-and-inspection duty of its own — so
// everything here comes out as a CSV any spreadsheet opens, with the ledger
// intact and the audit columns on it rather than tidied away.

// ledgerHeader is the full ledger export. It carries the columns an inspector
// or an accountant asks about: when the entry was written up as against the
// day it is for, who said so, and whether anything superseded it.
var ledgerHeader = []string{
	"seq", "kind", "staff_code", "staff_name", "on", "at",
	"recorded_on", "recorded_at", "late_days", "source",
	"place", "photo_reference", "reason", "corrects", "superseded_by",
	"leave_type", "leave_from", "leave_to", "leave_half_day",
	"decision_request", "decision_status", "decision_note", "text", "chain_sha256",
}

// WriteLedgerCSV writes the whole append-only ledger.
func WriteLedgerCSV(w io.Writer, r *Register) error {
	out := csv.NewWriter(w)
	check := r.Verify()
	if err := out.Write([]string{
		"# Open MSME attendance and leave register",
		"business=" + r.Params.Business,
		"market=" + string(r.Params.Market),
		fmt.Sprintf("entries=%d", check.Entries),
		fmt.Sprintf("chain_intact=%t", check.Intact),
		check.Problem,
	}); err != nil {
		return err
	}
	if err := out.Write(ledgerHeader); err != nil {
		return err
	}

	correctedBy := map[int]int{}
	for _, event := range r.Events {
		if event.Kind == Correction && event.Corrects > 0 {
			correctedBy[event.Corrects] = event.Seq
		}
	}

	for _, event := range r.Events {
		row := []string{
			strconv.Itoa(event.Seq),
			string(event.Kind),
			event.Staff,
			r.NameOf(event.Staff),
			event.On.String(),
			event.At.String(),
			event.RecordedOn.String(),
			event.RecordedAt.String(),
			strconv.Itoa(event.LateDays()),
			string(event.Source),
			event.Place,
			event.PhotoRef,
			event.Reason,
			zeroBlank(event.Corrects),
			zeroBlank(correctedBy[event.Seq]),
			"", "", "", "",
			"", "", "",
			event.Text,
			event.Chain,
		}
		if event.Leave != nil {
			row[15] = string(event.Leave.Type)
			row[16] = event.Leave.From.String()
			row[17] = event.Leave.To.String()
			row[18] = strconv.FormatBool(event.Leave.HalfDay)
		}
		if event.Decision != nil {
			row[19] = strconv.Itoa(event.Decision.RequestSeq)
			row[20] = string(event.Decision.Status)
			row[21] = event.Decision.Note
		}
		if err := out.Write(row); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

func zeroBlank(n int) string {
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// monthHeader is the payroll sheet. Days and hours first, because they are the
// facts; money last, because it is derived from a wage the owner typed in.
var monthHeader = []string{
	"staff_code", "staff_name", "site", "field_staff",
	"working_days", "days_present", "leave_days", "days_not_recorded",
	"weekly_offs", "weekly_offs_worked", "days_without_checkout",
	"hours_worked", "minutes_worked", "overtime_minutes", "rest_day_minutes",
	"night_minutes", "late_arrivals", "late_minutes", "short_minutes",
	"entries_written_up_late", "days_with_a_correction",
	"daily_wage", "basic", "overtime_pay", "rest_day_pay", "night_differential", "gross",
	// Added at the end so a spreadsheet that reads by position still works.
	"rest_day_minutes_past_normal_day",
}

// WriteMonthCSV writes the monthly sheet. Amounts are printed as decimals with
// exactly two places, converted from the whole minor units they were worked
// out in; nothing is rounded here because nothing needs to be.
func WriteMonthCSV(w io.Writer, sheet MonthSheet) error {
	out := csv.NewWriter(w)
	outdated := []string{}
	for _, item := range sheet.OutOfDate {
		outdated = append(outdated, item.Key)
	}
	if err := out.Write([]string{
		"# Open MSME attendance and leave register — monthly sheet",
		sheet.Label,
		"currency=" + sheet.Currency,
		fmt.Sprintf("days_without_checkout=%d", sheet.OpenDays),
		fmt.Sprintf("entries_written_up_late=%d", sheet.BackDatedDays),
		fmt.Sprintf("chain_intact=%t", sheet.Chain.Intact),
		sheet.Chain.Problem,
		"out_of_date_pay_figures=" + strings.Join(outdated, " "),
		"pay_basis=" + sheet.PayBasis,
	}); err != nil {
		return err
	}
	if err := out.Write(monthHeader); err != nil {
		return err
	}
	for _, row := range sheet.Rows {
		if err := out.Write([]string{
			row.Staff, row.Name, row.Site, strconv.FormatBool(row.Field),
			strconv.Itoa(row.Expected),
			strconv.Itoa(row.PresentDays),
			halvesText(row.LeaveHalves),
			strconv.Itoa(row.AbsentDays),
			strconv.Itoa(row.RestDays),
			strconv.Itoa(row.RestDaysWorked),
			strconv.Itoa(row.OpenDays),
			row.Worked,
			strconv.Itoa(row.WorkedMinutes + row.RestWorkedMinutes),
			strconv.Itoa(row.OvertimeMinutes),
			strconv.Itoa(row.RestWorkedMinutes),
			strconv.Itoa(row.NightMinutes),
			strconv.Itoa(row.LateDays),
			strconv.Itoa(row.LateMinutes),
			strconv.Itoa(row.ShortMinutes),
			strconv.Itoa(row.BackDatedDays),
			strconv.Itoa(row.CorrectedDays),
			decimal(row.DailyWageMinor),
			decimal(row.BasicMinor),
			decimal(row.OvertimeMinor),
			decimal(row.RestDayMinor),
			decimal(row.NightMinor),
			decimal(row.GrossMinor),
			strconv.Itoa(row.RestBeyondMinutes),
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// decimal prints whole minor units as a plain decimal with two places and no
// grouping, which is what a spreadsheet will read back as a number.
func decimal(minor int64) string {
	if minor == 0 {
		return "0.00"
	}
	sign := ""
	if minor < 0 {
		sign, minor = "-", -minor
	}
	return fmt.Sprintf("%s%d.%02d", sign, minor/MinorPerMajor, minor%MinorPerMajor)
}

// rosterHeader is the roster in and out. It is the one file this tool imports,
// because typing thirty people in twice is how a register gets abandoned.
var rosterHeader = []string{
	"code", "name", "phone", "market", "site", "field_staff",
	"joined_on", "left_on", "shift_start", "shift_end",
	"weekly_off", "second_off", "daily_wage", "notes",
}

// WriteRosterCSV writes the roster.
func WriteRosterCSV(w io.Writer, r *Register) error {
	out := csv.NewWriter(w)
	if err := out.Write(rosterHeader); err != nil {
		return err
	}
	for _, person := range r.Roster {
		second := ""
		if person.SecondOff != NoSecondOff {
			second = time.Weekday(person.SecondOff).String()
		}
		if err := out.Write([]string{
			person.Code, person.Name, person.Phone, string(person.Market), person.Site,
			strconv.FormatBool(person.Field),
			person.JoinedOn.String(), person.LeftOn.String(),
			person.ShiftStart.String(), person.ShiftEnd.String(),
			person.WeeklyOff.String(), second,
			decimal(person.DailyWageMinor),
			person.Notes,
		}); err != nil {
			return err
		}
	}
	out.Flush()
	return out.Error()
}

// ReadRosterCSV reads a roster back. A bad row produces a warning naming the
// line and is skipped; the rest of the file still comes in, because one wrong
// phone number should not cost the owner the other twenty-nine rows.
func ReadRosterCSV(reader io.Reader) ([]Staff, []string, error) {
	in := csv.NewReader(reader)
	in.FieldsPerRecord = -1
	in.TrimLeadingSpace = true

	records, err := in.ReadAll()
	if err != nil {
		return nil, nil, fmt.Errorf("that file is not a CSV this tool can read: %w", err)
	}
	if len(records) == 0 {
		return nil, nil, fmt.Errorf("that file is empty")
	}

	index := map[string]int{}
	header := records[0]
	for position, name := range header {
		index[strings.ToLower(strings.TrimSpace(name))] = position
	}
	if _, ok := index["code"]; !ok {
		if _, ok := index["name"]; !ok {
			return nil, nil, fmt.Errorf("that file has no code or name column, so it is not a roster")
		}
	}

	field := func(row []string, name string) string {
		position, ok := index[name]
		if !ok || position >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[position])
	}

	warnings := []string{}
	out := []Staff{}
	for line, row := range records[1:] {
		number := line + 2
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		person := Staff{
			Code:      field(row, "code"),
			Name:      field(row, "name"),
			Phone:     field(row, "phone"),
			Market:    Market(field(row, "market")),
			Site:      field(row, "site"),
			Field:     truthy(field(row, "field_staff")),
			SecondOff: NoSecondOff,
		}
		if person.Code == "" {
			person.Code = NormaliseCode(person.Name)
		}
		if person.Name == "" {
			person.Name = person.Code
		}
		if raw := field(row, "phone"); raw != "" {
			phone, err := NormalisePhone(raw)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("line %d: %v — the row came in without a number", number, err))
			}
			person.Phone = phone
		}
		for _, pair := range []struct {
			column string
			target *Date
		}{{"joined_on", &person.JoinedOn}, {"left_on", &person.LeftOn}} {
			parsed, err := ParseDate(field(row, pair.column))
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("line %d, %s: %v", number, pair.column, err))
				continue
			}
			*pair.target = parsed
		}
		for _, pair := range []struct {
			column string
			target *Minute
		}{{"shift_start", &person.ShiftStart}, {"shift_end", &person.ShiftEnd}} {
			parsed, err := ParseMinute(field(row, pair.column))
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("line %d, %s: %v", number, pair.column, err))
				parsed = NoMinute
			}
			*pair.target = parsed
		}
		weekday, err := parseWeekday(field(row, "weekly_off"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v — Sunday assumed", number, err))
			weekday = time.Sunday
		}
		person.WeeklyOff = weekday
		if raw := field(row, "second_off"); raw != "" {
			if second, err := parseWeekday(raw); err == nil {
				person.SecondOff = int(second)
			} else {
				warnings = append(warnings, fmt.Sprintf("line %d: %v — no second weekly off set", number, err))
			}
		}
		wage, err := ParseMinor(field(row, "daily_wage"))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d, daily wage: %v — left at nought", number, err))
		}
		person.DailyWageMinor = wage
		person.Notes = field(row, "notes")

		person = person.Normalise()
		if err := person.Validate(); err != nil {
			warnings = append(warnings, fmt.Sprintf("line %d: %v — the row was skipped", number, err))
			continue
		}
		out = append(out, person)
	}
	return out, warnings, nil
}

func truthy(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "true", "yes", "y", "1":
		return true
	}
	return false
}

// parseWeekday reads a day of the week by name, three-letter abbreviation or
// number, because a spreadsheet exported in any of those forms is still a
// roster. An empty value is Sunday, which is the weekly off in both markets
// far more often than not.
func parseWeekday(raw string) (time.Weekday, error) {
	raw = strings.ToLower(strings.TrimSpace(raw))
	if raw == "" {
		return time.Sunday, nil
	}
	for day := time.Sunday; day <= time.Saturday; day++ {
		name := strings.ToLower(day.String())
		if raw == name || raw == name[:3] {
			return day, nil
		}
	}
	if number, err := strconv.Atoi(raw); err == nil && number >= 0 && number <= 6 {
		return time.Weekday(number), nil
	}
	return time.Sunday, fmt.Errorf("%q is not a day of the week", raw)
}
