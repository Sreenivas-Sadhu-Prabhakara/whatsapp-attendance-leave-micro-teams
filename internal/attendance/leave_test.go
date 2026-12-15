package attendance

import (
	"strings"
	"testing"
)

func requestLeave(t *testing.T, r *Register, code string, span LeaveSpan, now Clock) Event {
	t.Helper()
	return mustAppend(t, r, Event{
		Kind: LeaveRequest, Staff: code, On: now.On, Leave: &span, Source: FromWhatsApp,
	}, now)
}

func decide(t *testing.T, r *Register, code string, seq int, status LeaveStatus, note string, now Clock) Event {
	t.Helper()
	return mustAppend(t, r, Event{
		Kind: LeaveDecision, Staff: code, On: now.On,
		Decision: &LeaveDecisionBody{RequestSeq: seq, Status: status, Note: note},
	}, now)
}

func TestADecisionIsAppendedNotWrittenOverTheRequest(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-02", "10:00")
	request := requestLeave(t, r, "mila", LeaveSpan{
		Type: Vacation, From: MustParseDate("2026-03-10"), To: MustParseDate("2026-03-12"),
		Note: "my sister's wedding",
	}, now)

	records := r.Leave("mila")
	if len(records) != 1 || records[0].Status != Requested {
		t.Fatalf("records = %+v, want one request awaiting an answer", records)
	}

	decide(t, r, "mila", request.Seq, Approved, "Take it, ask Ariel to cover", clockAt("2026-03-02", "11:00"))
	records = r.Leave("mila")
	if records[0].Status != Approved {
		t.Fatalf("status = %s, want approved", records[0].Status)
	}
	if records[0].Note != "Take it, ask Ariel to cover" {
		t.Errorf("note = %q, want the decision's note", records[0].Note)
	}
	if len(r.Events) != 2 {
		t.Errorf("the ledger holds %d entries, want both the request and the decision", len(r.Events))
	}
	if got, _ := r.Event(request.Seq); got.Leave.Note != "my sister's wedding" {
		t.Error("the decision overwrote what the staff member originally wrote")
	}

	// Cancelling later is another entry again, and the last one wins.
	decide(t, r, "mila", request.Seq, Cancelled, "Wedding postponed", clockAt("2026-03-05", "09:00"))
	if got := r.Leave("mila")[0].Status; got != Cancelled {
		t.Errorf("status = %s, want cancelled", got)
	}
	if len(r.Events) != 3 {
		t.Errorf("the ledger holds %d entries, want all three decisions kept", len(r.Events))
	}
}

func TestOnlyApprovedLeaveKeepsSomebodyOffTheAbsentList(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-02", "10:00")
	span := LeaveSpan{Type: Vacation, From: MustParseDate("2026-03-10"), To: MustParseDate("2026-03-12")}
	request := requestLeave(t, r, "mila", span, now)

	if _, covered := r.LeaveOn("mila", MustParseDate("2026-03-11")); covered {
		t.Error("an unanswered request already counts as leave")
	}
	if got := dayRow(t, r, "mila", "2026-03-11").Status; got != Absent {
		t.Errorf("status = %s with the request unanswered, want absent", got)
	}

	decide(t, r, "mila", request.Seq, Approved, "", now)
	if _, covered := r.LeaveOn("mila", MustParseDate("2026-03-11")); !covered {
		t.Error("approved leave is not covering the day")
	}
	if got := dayRow(t, r, "mila", "2026-03-11").Status; got != OnLeave {
		t.Errorf("status = %s, want on leave", got)
	}
	if _, covered := r.LeaveOn("mila", MustParseDate("2026-03-13")); covered {
		t.Error("leave is covering a day outside its span")
	}

	decide(t, r, "mila", request.Seq, Rejected, "Too short notice", now)
	if got := dayRow(t, r, "mila", "2026-03-11").Status; got != Absent {
		t.Errorf("status = %s after a rejection, want absent", got)
	}
}

func TestLeaveSpansAreChecked(t *testing.T) {
	bad := []LeaveSpan{
		{Type: Vacation}, // no first day
		{Type: "sabbatical", From: MustParseDate("2026-03-10")}, // not a leave type
		{Type: Vacation, From: MustParseDate("2026-03-10"), To: MustParseDate("2026-03-09")},
		{Type: Vacation, From: MustParseDate("2026-03-10"), To: MustParseDate("2027-06-10")},
	}
	for _, span := range bad {
		if _, err := span.Normalise(); err == nil {
			t.Errorf("%+v was accepted", span)
		}
	}
	// A single day with no end date becomes a one-day span.
	one, err := LeaveSpan{Type: Sick, From: MustParseDate("2026-03-10")}.Normalise()
	if err != nil {
		t.Fatal(err)
	}
	if !one.To.Equal(one.From) || one.Halves() != 2 {
		t.Errorf("a one-day span = %+v with %d halves, want one whole day", one, one.Halves())
	}
	half, _ := LeaveSpan{Type: Sick, From: MustParseDate("2026-03-10"), HalfDay: true}.Normalise()
	if half.Halves() != 1 {
		t.Errorf("a half day = %d halves, want 1", half.Halves())
	}
	three, _ := LeaveSpan{Type: Sick, From: MustParseDate("2026-03-10"), To: MustParseDate("2026-03-12")}.Normalise()
	if three.Halves() != 6 {
		t.Errorf("three days = %d halves, want 6", three.Halves())
	}
}

func TestLeaveBalancesCountApprovedAndPendingApart(t *testing.T) {
	r := testRegister(t)
	person := mustStaff(t, r, "mila")
	person.Entitlements = map[LeaveType]int{Vacation: 5}
	if _, err := r.PutStaff(person); err != nil {
		t.Fatal(err)
	}
	now := clockAt("2026-03-02", "10:00")

	taken := requestLeave(t, r, "mila", LeaveSpan{
		Type: Vacation, From: MustParseDate("2026-03-10"), To: MustParseDate("2026-03-12"),
	}, now)
	decide(t, r, "mila", taken.Seq, Approved, "", now)
	requestLeave(t, r, "mila", LeaveSpan{
		Type: Vacation, From: MustParseDate("2026-04-02"), To: MustParseDate("2026-04-02"),
	}, now)

	var vacation LeaveBalance
	for _, balance := range r.LeaveBalances("mila", 2026) {
		if balance.Type == Vacation {
			vacation = balance
		}
	}
	if vacation.Entitled != 5 {
		t.Fatalf("entitled = %d, want 5", vacation.Entitled)
	}
	if vacation.ApprovedHalves != 6 {
		t.Errorf("approved = %d halves, want 6", vacation.ApprovedHalves)
	}
	if vacation.PendingHalves != 2 {
		t.Errorf("pending = %d halves, want 2 and not counted as taken", vacation.PendingHalves)
	}
	if vacation.RemainingHalves != 4 {
		t.Errorf("remaining = %d halves, want 4", vacation.RemainingHalves)
	}

	// Leave beyond the entitlement goes negative rather than being clamped,
	// because it is a real thing somebody has to settle.
	more := requestLeave(t, r, "mila", LeaveSpan{
		Type: Vacation, From: MustParseDate("2026-05-04"), To: MustParseDate("2026-05-08"),
	}, now)
	decide(t, r, "mila", more.Seq, Approved, "", now)
	for _, balance := range r.LeaveBalances("mila", 2026) {
		if balance.Type == Vacation && balance.RemainingHalves != -6 {
			t.Errorf("remaining = %d halves, want -6", balance.RemainingHalves)
		}
	}
	// A different year is a different count.
	for _, balance := range r.LeaveBalances("mila", 2027) {
		if balance.Type == Vacation && balance.ApprovedHalves != 0 {
			t.Errorf("2027 shows %d approved halves, want none", balance.ApprovedHalves)
		}
	}
}

func TestServiceIncentiveLeaveSaysWhenItDoesNotApply(t *testing.T) {
	r := testRegister(t) // two people in the Philippines
	applies, headcount, why := r.ServiceIncentiveLeaveApplies()
	if applies {
		t.Error("article 95 was applied to a two-person establishment")
	}
	if headcount != 2 {
		t.Errorf("headcount = %d, want 2", headcount)
	}
	if !strings.Contains(why, "95(b)") {
		t.Errorf("the explanation %q does not name the exemption", why)
	}

	r.Params.Headcount = 12
	applies, headcount, why = r.ServiceIncentiveLeaveApplies()
	if !applies || headcount != 12 {
		t.Errorf("applies=%t headcount=%d, want it to apply at twelve", applies, headcount)
	}
	if !strings.Contains(why, "5 days") && !strings.Contains(why, "5 days of leave") {
		t.Errorf("the explanation %q does not state the entitlement", why)
	}

	r.Params.Market = India
	if applies, _, why := r.ServiceIncentiveLeaveApplies(); applies || !strings.Contains(why, "Philippine") {
		t.Errorf("article 95 was applied to an Indian register: %q", why)
	}
}

func TestADecisionCannotBeAppendedForTheWrongRequest(t *testing.T) {
	r := testRegister(t)
	now := clockAt("2026-03-02", "10:00")
	request := requestLeave(t, r, "mila", LeaveSpan{Type: Vacation, From: MustParseDate("2026-03-10")}, now)

	if _, err := r.Append(Event{
		Kind: LeaveDecision, Staff: "ariel", On: now.On,
		Decision: &LeaveDecisionBody{RequestSeq: request.Seq, Status: Approved},
	}, now); err == nil {
		t.Fatal("Mila's request was answered under Ariel's name")
	}
	if _, err := r.Append(Event{
		Kind: LeaveDecision, Staff: "mila", On: now.On,
		Decision: &LeaveDecisionBody{RequestSeq: 99, Status: Approved},
	}, now); err == nil {
		t.Fatal("a decision was appended against an entry that does not exist")
	}
	if _, err := r.Append(Event{
		Kind: LeaveDecision, Staff: "mila", On: now.On,
		Decision: &LeaveDecisionBody{RequestSeq: request.Seq, Status: "maybe"},
	}, now); err == nil {
		t.Fatal("\"maybe\" was accepted as a decision")
	}
}

func TestARequestWrittenUpAfterTheLeaveStartedIsMarked(t *testing.T) {
	r := testRegister(t)
	// Somebody rang in sick on the Monday; the owner writes it up on Wednesday.
	request := requestLeave(t, r, "mila", LeaveSpan{
		Type: SickPH, From: MustParseDate("2026-03-02"), To: MustParseDate("2026-03-03"),
	}, clockAt("2026-03-04", "09:00"))
	record := r.Leave("mila")[0]
	if !record.BackDated {
		t.Error("a request written up after the leave began is not marked")
	}
	if record.RequestedOn != MustParseDate("2026-03-04") {
		t.Errorf("requested on %s, want the day it was written up", record.RequestedOn)
	}
	if request.Seq != 1 {
		t.Errorf("Seq = %d, want 1", request.Seq)
	}
}
