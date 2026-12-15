package attendance

import (
	"encoding/json"
	"testing"
	"time"
)

func TestParseDateRefusesADayThatDoesNotExist(t *testing.T) {
	for _, raw := range []string{"2026-02-30", "2027-02-29", "2026-13-01", "2026-00-10", "03/03/2026", "2026-3-3", "yesterday"} {
		if _, err := ParseDate(raw); err == nil {
			t.Errorf("ParseDate(%q) was accepted; a bad date on a time sheet must be refused", raw)
		}
	}
	if _, err := ParseDate("2028-02-29"); err != nil {
		t.Errorf("ParseDate(2028-02-29) = %v; 2028 is a leap year", err)
	}
	empty, err := ParseDate("  ")
	if err != nil || !empty.Zero() {
		t.Errorf("an empty date should parse to the zero date, got %v %v", empty, err)
	}
}

func TestDateRoundTripsThroughJSON(t *testing.T) {
	original := MustParseDate("2026-03-31")
	raw, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"2026-03-31"` {
		t.Fatalf("marshalled to %s, want the ISO string", raw)
	}
	var back Date
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if back != original {
		t.Fatalf("round trip gave %v, want %v", back, original)
	}
	// The zero date has to survive as "" so a date input will take it.
	raw, _ = json.Marshal(Date{})
	if string(raw) != `""` {
		t.Fatalf("the zero date marshalled to %s, want an empty string", raw)
	}
	var fromObject Date
	if err := json.Unmarshal([]byte(`{"year":2026,"month":3,"day":31}`), &fromObject); err != nil {
		t.Fatal(err)
	}
	if fromObject != original {
		t.Fatalf("the object form gave %v, want %v", fromObject, original)
	}
}

func TestDaysBetweenIsExactAcrossFebruary(t *testing.T) {
	cases := []struct {
		from, to string
		want     int
	}{
		{"2026-02-28", "2026-03-01", 1}, // not a leap year
		{"2028-02-28", "2028-03-01", 2}, // leap year
		{"2026-01-01", "2026-12-31", 364},
		{"2026-03-10", "2026-03-10", 0},
		{"2026-03-10", "2026-03-09", -1},
	}
	for _, c := range cases {
		got := DaysBetween(MustParseDate(c.from), MustParseDate(c.to))
		if got != c.want {
			t.Errorf("DaysBetween(%s, %s) = %d, want %d", c.from, c.to, got, c.want)
		}
	}
}

func TestMonthDaysCoversTheWholeMonth(t *testing.T) {
	february := MonthDays(2028, time.February)
	if len(february) != 29 {
		t.Fatalf("February 2028 has %d days, want 29", len(february))
	}
	if february[0].Day != 1 || february[28].Day != 29 {
		t.Fatalf("February 2028 runs %s to %s", february[0], february[28])
	}
	if got := len(MonthDays(2026, time.April)); got != 30 {
		t.Fatalf("April has %d days, want 30", got)
	}
}

func TestParseMinuteTakesWhatAPhoneSends(t *testing.T) {
	cases := map[string]Minute{
		"09:05":    9*60 + 5,
		"9:05":     9*60 + 5,
		"18:10:00": 18*60 + 10,
		"00:00":    0,
		"23:59":    23*60 + 59,
		"":         NoMinute,
	}
	for raw, want := range cases {
		got, err := ParseMinute(raw)
		if err != nil {
			t.Errorf("ParseMinute(%q) = %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("ParseMinute(%q) = %d, want %d", raw, got, want)
		}
	}
	for _, raw := range []string{"24:00", "09:60", "9", "9.05", "nine", "09:5", "-1:00", "090:5"} {
		if _, err := ParseMinute(raw); err == nil {
			t.Errorf("ParseMinute(%q) was accepted", raw)
		}
	}
}

func TestMinuteJSONIsTheClockString(t *testing.T) {
	raw, err := json.Marshal(MustParseMinute("09:05"))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `"09:05"` {
		t.Fatalf("marshalled to %s, want the clock string", raw)
	}
	if raw, _ := json.Marshal(NoMinute); string(raw) != `""` {
		t.Fatalf("the absent time marshalled to %s, want an empty string", raw)
	}
	var back Minute
	if err := json.Unmarshal([]byte(`545`), &back); err != nil {
		t.Fatal(err)
	}
	if back != 545 {
		t.Fatalf("a bare number of minutes gave %d, want 545", back)
	}
}

func TestHoursMinutesReadsLikeATimeSheet(t *testing.T) {
	cases := map[int]string{0: "0h 00m", -5: "0h 00m", 59: "0h 59m", 60: "1h 00m", 465: "7h 45m", 1440: "24h 00m"}
	for minutes, want := range cases {
		if got := HoursMinutes(minutes); got != want {
			t.Errorf("HoursMinutes(%d) = %q, want %q", minutes, got, want)
		}
	}
}
