package attendance

import (
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

// readBack parses a CSV this package wrote, dropping the leading comment row
// and returning the header and the data rows.
func readBack(t *testing.T, raw string) ([]string, [][]string) {
	t.Helper()
	reader := csv.NewReader(strings.NewReader(raw))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("the file this tool wrote does not parse as a CSV: %v", err)
	}
	if len(records) < 2 {
		t.Fatalf("the file has %d rows, want at least a comment and a header", len(records))
	}
	return records[1], records[2:]
}

func column(header []string, name string) int {
	for i, candidate := range header {
		if candidate == name {
			return i
		}
	}
	return -1
}

func TestTheLedgerExportKeepsTheAuditTrail(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")
	wrong := punch(t, r, "mila", "2026-03-03", CheckOut, "17:00")
	now := clockAt("2026-03-05", "09:00")
	mustAppend(t, r, Event{
		Kind: Correction, Staff: "mila", On: MustParseDate("2026-03-03"), Corrects: wrong.Seq,
		Reason: "typed 17:00, she left at 18:15",
	}, now)
	mustAppend(t, r, Event{
		Kind: CheckOut, Staff: "mila", On: MustParseDate("2026-03-03"), At: MustParseMinute("18:15"),
		Reason: "replacing the entry corrected above",
	}, now)

	var out strings.Builder
	if err := WriteLedgerCSV(&out, r); err != nil {
		t.Fatal(err)
	}
	raw := out.String()
	if !strings.Contains(raw, "chain_intact=true") {
		t.Errorf("the export does not state the chain is intact:\n%s", raw)
	}

	header, rows := readBack(t, raw)
	if len(rows) != 4 {
		t.Fatalf("%d rows, want all four entries including the superseded one", len(rows))
	}
	seq := column(header, "seq")
	late := column(header, "late_days")
	supersededBy := column(header, "superseded_by")
	reason := column(header, "reason")
	chain := column(header, "chain_sha256")
	for _, index := range []int{seq, late, supersededBy, reason, chain} {
		if index < 0 {
			t.Fatalf("a column is missing from %v", header)
		}
	}
	if rows[1][supersededBy] != "3" {
		t.Errorf("the corrected entry points at %q, want entry 3", rows[1][supersededBy])
	}
	if rows[3][late] != "2" {
		t.Errorf("the replacement entry is %q days late, want 2", rows[3][late])
	}
	if rows[3][reason] == "" {
		t.Error("the back-dated entry went out with no reason on it")
	}
	if len(rows[0][chain]) != 64 {
		t.Errorf("the hash column holds %q, want a SHA-256 hex digest", rows[0][chain])
	}
}

func TestTheLedgerExportAnnouncesABrokenChain(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")
	r.Events[0].At = MustParseMinute("07:00")

	var out strings.Builder
	if err := WriteLedgerCSV(&out, r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "chain_intact=false") {
		t.Errorf("an edited ledger exported as intact:\n%s", out.String())
	}
}

func TestTheMonthlySheetIsAPayrollSheet(t *testing.T) {
	r := marchRegister(t)
	var out strings.Builder
	if err := WriteMonthCSV(&out, r.Month(2026, time.March, "shop", false)); err != nil {
		t.Fatal(err)
	}
	raw := out.String()
	if !strings.Contains(raw, "March 2026") || !strings.Contains(raw, "currency=PHP") {
		t.Errorf("the sheet has no heading:\n%s", raw)
	}

	header, rows := readBack(t, raw)
	gross := column(header, "gross")
	present := column(header, "days_present")
	if gross < 0 || present < 0 {
		t.Fatalf("columns missing from %v", header)
	}
	for _, row := range rows {
		if row[0] != "mila" {
			continue
		}
		if row[present] != "5" {
			t.Errorf("days present = %q, want 5", row[present])
		}
		// Printed as a plain decimal a spreadsheet reads as a number — no
		// currency symbol, no thousands separator.
		if row[gross] != "3050.00" {
			t.Errorf("gross = %q, want 3050.00", row[gross])
		}
	}
}

func TestTheRosterRoundTripsThroughCSV(t *testing.T) {
	r := testRegister(t)
	var out strings.Builder
	if err := WriteRosterCSV(&out, r); err != nil {
		t.Fatal(err)
	}

	people, warnings, err := ReadRosterCSV(strings.NewReader(out.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(warnings) != 0 {
		t.Errorf("a file this tool wrote came back with warnings: %v", warnings)
	}
	if len(people) != 2 {
		t.Fatalf("%d people came back, want 2", len(people))
	}
	for _, person := range people {
		original, _ := r.Staff(person.Code)
		if person.Name != original.Name || person.Phone != original.Phone ||
			person.ShiftStart != original.ShiftStart || person.WeeklyOff != original.WeeklyOff ||
			person.SecondOff != original.SecondOff || person.DailyWageMinor != original.DailyWageMinor ||
			person.Field != original.Field || person.JoinedOn != original.JoinedOn {
			t.Errorf("%s came back as %+v, want %+v", person.Code, person, original)
		}
	}
}

func TestABadRosterRowWarnsAndTheRestStillComesIn(t *testing.T) {
	file := strings.Join([]string{
		"code,name,phone,market,site,joined_on,shift_start,weekly_off,daily_wage",
		"rahul,Rahul Nair,919812345678,IN,shop,2026-01-05,09:30,sunday,650.00",
		"priya,Priya Das,09812345678,IN,shop,2026-01-05,09:30,sun,650",
		"bad,Bad Row,919812345679,IN,shop,2026-02-30,25:00,someday,1200.555",
		",,,,,,,,",
		"nina,Nina K,,XX,van,2026-01-05,,Tuesday,0",
	}, "\n")

	people, warnings, err := ReadRosterCSV(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(people) != 4 {
		t.Fatalf("%d people came in, want all four readable rows: %+v", len(people), people)
	}
	if len(warnings) < 4 {
		t.Errorf("warnings = %v, want one for the local number, the date, the time, the weekday and the wage", warnings)
	}
	// The local number is dropped and warned about rather than used.
	for _, person := range people {
		if person.Code == "priya" && person.Phone != "" {
			t.Errorf("a local number came in as %q", person.Phone)
		}
		// An unknown market falls back rather than losing the row.
		if person.Code == "nina" && person.Market != India {
			t.Errorf("nina's market = %q, want the fallback", person.Market)
		}
	}
	joined := false
	for _, warning := range warnings {
		if strings.Contains(warning, "line 3") {
			joined = true
		}
	}
	if !joined {
		t.Errorf("warnings do not name the line they came from: %v", warnings)
	}
}

func TestReadRosterRefusesSomethingThatIsNotARoster(t *testing.T) {
	if _, _, err := ReadRosterCSV(strings.NewReader("")); err == nil {
		t.Error("an empty file was read as a roster")
	}
	if _, _, err := ReadRosterCSV(strings.NewReader("date,amount\n2026-01-01,500")); err == nil {
		t.Error("a bank statement was read as a roster")
	}
}

func TestParseWeekdayTakesWhateverASpreadsheetWrote(t *testing.T) {
	cases := map[string]time.Weekday{
		"Sunday": time.Sunday, "sunday": time.Sunday, "sun": time.Sunday,
		"Tue": time.Tuesday, "tuesday": time.Tuesday, "0": time.Sunday, "6": time.Saturday,
		"": time.Sunday,
	}
	for raw, want := range cases {
		got, err := parseWeekday(raw)
		if err != nil {
			t.Errorf("parseWeekday(%q) = %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("parseWeekday(%q) = %s, want %s", raw, got, want)
		}
	}
	if _, err := parseWeekday("someday"); err == nil {
		t.Error("\"someday\" was read as a day of the week")
	}
}
