package attendance

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestWaMeLinkIsTheClickToChatFormat(t *testing.T) {
	link := WaMeLink("+63 917 123 4567", "IN 09:05 at the shop & yard")
	if !strings.HasPrefix(link, "https://wa.me/639171234567?text=") {
		t.Fatalf("link = %q, want the number with no plus and no spaces", link)
	}
	parsed, err := url.Parse(link)
	if err != nil {
		t.Fatalf("the link does not parse: %v", err)
	}
	if got := parsed.Query().Get("text"); got != "IN 09:05 at the shop & yard" {
		t.Errorf("the message came back as %q after encoding", got)
	}
	if got := WaMeLink("639171234567", ""); got != "https://wa.me/639171234567" {
		t.Errorf("with no message the link is %q, want the bare chat address", got)
	}
	if got := WaMeLink("", "anything"); got != "" {
		t.Errorf("with no number the link is %q, want nothing", got)
	}
}

func TestNormalisePhoneRefusesALocalNumber(t *testing.T) {
	// A number saved on a Philippine phone as 09171234567 is not the
	// international form, and a link built from it opens the wrong chat.
	if _, err := NormalisePhone("09171234567"); err == nil {
		t.Error("a local number with a leading nought was accepted")
	}
	for _, raw := range []string{"+63 (917) 123-4567", "63 917 123 4567", "639171234567"} {
		got, err := NormalisePhone(raw)
		if err != nil {
			t.Errorf("NormalisePhone(%q) = %v", raw, err)
			continue
		}
		if got != "639171234567" {
			t.Errorf("NormalisePhone(%q) = %q, want 639171234567", raw, got)
		}
	}
	for _, raw := range []string{"63917", "6391712345678901234", "nine one seven", "639171234567x"} {
		if _, err := NormalisePhone(raw); err == nil {
			t.Errorf("NormalisePhone(%q) was accepted", raw)
		}
	}
	if got, err := NormalisePhone(""); err != nil || got != "" {
		t.Errorf("an empty number should be allowed: %q %v", got, err)
	}
}

func TestTheRosterMessageNamesWhoIsWhere(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")
	punch(t, r, "mila", "2026-03-03", CheckOut, "17:30")
	punch(t, r, "ariel", "2026-03-03", CheckIn, "09:00")

	draft := r.RosterDraft(MustParseDate("2026-03-03"), "", true)
	for _, want := range []string{
		"Tuesday", "2026-03-03",
		"Mila Reyes", "08:00–17:30", "9h 30m", "+1h 30m over",
		"Ariel Santos", "no check-out yet",
		"Total hours: 9h 30m",
		"Dela Cruz Aircon Services",
	} {
		if !strings.Contains(draft.Text, want) {
			t.Errorf("the roster message does not contain %q:\n%s", want, draft.Text)
		}
	}
	if draft.Link != "" {
		t.Errorf("the roster message has a link to %q; it goes to whoever the owner chooses", draft.Link)
	}
}

func TestTheMissingCheckOutMessageOnlyExistsWhenOneIsMissing(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")

	draft, err := r.MissingPunchDraft("mila", MustParseDate("2026-03-03"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(draft.Text, "08:00") || !strings.Contains(draft.Text, "Mila") {
		t.Errorf("the message does not say what is missing:\n%s", draft.Text)
	}
	if draft.Phone != "639171234567" {
		t.Errorf("phone = %q", draft.Phone)
	}
	if !strings.HasPrefix(draft.Link, "https://wa.me/639171234567?text=") {
		t.Errorf("link = %q", draft.Link)
	}
	// The message must say the entry will be marked as written up late, so
	// nobody is told their reply will be slipped in as if it were on the day.
	if !strings.Contains(draft.Text, "written up on") {
		t.Errorf("the message does not admit the entry will be back-dated:\n%s", draft.Text)
	}

	punch(t, r, "mila", "2026-03-03", CheckOut, "17:00")
	if _, err := r.MissingPunchDraft("mila", MustParseDate("2026-03-03")); err == nil {
		t.Error("a message was prepared for a day with nothing missing")
	}
	if _, err := r.MissingPunchDraft("nobody", MustParseDate("2026-03-03")); err == nil {
		t.Error("a message was prepared for somebody not on the roster")
	}
}

func TestAMessageWithNoNumberSaysSoRatherThanBuildingABadLink(t *testing.T) {
	r := testRegister(t)
	person := mustStaff(t, r, "mila")
	person.Phone = ""
	if _, err := r.PutStaff(person); err != nil {
		t.Fatal(err)
	}
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")

	draft, err := r.MissingPunchDraft("mila", MustParseDate("2026-03-03"))
	if err != nil {
		t.Fatal(err)
	}
	if draft.Link != "" {
		t.Errorf("link = %q, want nothing when there is no number", draft.Link)
	}
	if !strings.Contains(draft.Note, "no WhatsApp number") {
		t.Errorf("note = %q, want it to say why there is no link", draft.Note)
	}
	if draft.Text == "" {
		t.Error("the message body was dropped along with the link")
	}
}

func TestTheAbsenceMessageDoesNotAccuse(t *testing.T) {
	r := testRegister(t)
	draft, err := r.AbsentQueryDraft("mila", MustParseDate("2026-03-03"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(draft.Text, "nothing recorded") {
		t.Errorf("the message does not say the register is simply empty:\n%s", draft.Text)
	}
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")
	if _, err := r.AbsentQueryDraft("mila", MustParseDate("2026-03-03")); err == nil {
		t.Error("an absence message was prepared for a day that has a punch on it")
	}
}

func TestTheLeaveDecisionMessageQuotesTheDecision(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-02", "10:00")
	request := requestLeave(t, r, "mila", LeaveSpan{
		Type: Vacation, From: MustParseDate("2026-03-10"), To: MustParseDate("2026-03-12"),
	}, now)

	pending, err := r.LeaveDecisionDraft(request.Seq)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(pending.Text, "not decided yet") {
		t.Errorf("an undecided request reads as decided:\n%s", pending.Text)
	}

	decide(t, r, "mila", request.Seq, Approved, "Take it, ask Ariel to cover", now)
	draft, err := r.LeaveDecisionDraft(request.Seq)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Vacation leave", "2026-03-10 to 2026-03-12", "approved", "ask Ariel to cover"} {
		if !strings.Contains(draft.Text, want) {
			t.Errorf("the message does not contain %q:\n%s", want, draft.Text)
		}
	}
	if _, err := r.LeaveDecisionDraft(99); err == nil {
		t.Error("a message was prepared for an entry that does not exist")
	}
}

func TestTheMonthSummaryIsTheOnePeopleArgueAbout(t *testing.T) {
	r := marchRegister(t)
	draft, err := r.MonthSummaryDraft("mila", 2026, time.March)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Mila Reyes", "March 2026", "Days present: 5 of 26", "40h 00m", "PHP 3,050.00"} {
		if !strings.Contains(draft.Text, want) {
			t.Errorf("the summary does not contain %q:\n%s", want, draft.Text)
		}
	}
	if !strings.Contains(draft.Text, "not a pay slip") {
		t.Errorf("the summary does not say what it is not:\n%s", draft.Text)
	}
}

func TestTheDayDraftsAreTheClosingTimeList(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00") // open, needs chasing
	// Ariel has nothing at all, so he needs asking.

	drafts := r.DayDrafts(MustParseDate("2026-03-03"), "", true, "http://127.0.0.1:8080/")
	if len(drafts) != 3 {
		t.Fatalf("%d drafts, want the roster plus one each for Mila and Ariel", len(drafts))
	}
	if drafts[0].Kind != RosterMessage {
		t.Errorf("the first draft is %s, want the roster", drafts[0].Kind)
	}
	kinds := map[MessageKind]bool{}
	for _, draft := range drafts {
		kinds[draft.Kind] = true
	}
	if !kinds[MissingPunchMessage] || !kinds[AbsentQueryMessage] {
		t.Errorf("drafts = %v, want both a chase and a query", kinds)
	}
}

func TestTheExportedFileSaysNothingWasSent(t *testing.T) {
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")
	text := WriteDrafts(r.DayDrafts(MustParseDate("2026-03-03"), "", true, "http://127.0.0.1:8080/"),
		"WhatsApp messages prepared 2026-03-03")

	for _, want := range []string{
		"WhatsApp messages prepared 2026-03-03",
		"Nothing here has",
		"press send yourself",
		"https://wa.me/639171234567?text=",
		"+639171234567",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the exported file does not contain %q", want)
		}
	}
}

func TestHalvesReadAsHalfDays(t *testing.T) {
	cases := map[int]string{0: "0", 1: "½", 2: "1", 3: "1½", 7: "3½", 10: "5"}
	for halves, want := range cases {
		if got := halvesText(halves); got != want {
			t.Errorf("halvesText(%d) = %q, want %q", halves, got, want)
		}
	}
}

func TestNoSendingPathExists(t *testing.T) {
	// The guarantee this tool makes is that it prepares messages and never
	// sends them. A draft is a string and a link; asking for one must never
	// produce anything that has been transmitted.
	r := testRegister(t)
	punch(t, r, "mila", "2026-03-03", CheckIn, "08:00")
	for _, draft := range r.DayDrafts(MustParseDate("2026-03-03"), "", true, "http://127.0.0.1:8080/") {
		if draft.Link != "" && !strings.HasPrefix(draft.Link, "https://wa.me/") {
			t.Errorf("a draft points somewhere other than WhatsApp's own click-to-chat address: %q", draft.Link)
		}
	}
}
