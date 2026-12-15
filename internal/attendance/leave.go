package attendance

import (
	"fmt"
	"sort"
	"strings"
)

// LeaveType is a kind of leave. The names are the ones the two markets
// actually use on a leave form. How many days of each a person gets is not
// here: it is a contract term or a State Act, it varies, and this tool asks
// for it rather than asserting it.
type LeaveType string

const (
	// Casual, Sick and Earned are the names on an Indian leave card. The
	// entitlements come from the Shops and Establishments Act of the State the
	// establishment is registered in, and they differ State by State.
	Casual LeaveType = "casual"
	Sick   LeaveType = "sick"
	Earned LeaveType = "earned"

	// ServiceIncentive is the Philippine service incentive leave: article 95
	// of the Labor Code gives five days with pay a year after one year of
	// service, and article 95(b) exempts establishments regularly employing
	// fewer than ten employees.
	ServiceIncentive LeaveType = "service-incentive"
	// Vacation and SickPH are the names a Philippine company leave policy
	// usually uses when it gives more than the statutory minimum.
	Vacation LeaveType = "vacation"
	SickPH   LeaveType = "sick-ph"

	// Unpaid is leave with no pay, which needs no entitlement.
	Unpaid LeaveType = "unpaid"
	// Other is anything the owner wants to record under its own note.
	Other LeaveType = "other"
)

// AllLeaveTypes is every type, in the order they are offered.
func AllLeaveTypes() []LeaveType {
	return []LeaveType{Casual, Sick, Earned, ServiceIncentive, Vacation, SickPH, Unpaid, Other}
}

// LeaveTypesFor is the list offered for a market: the Indian names for India,
// the Philippine ones for the Philippines, and unpaid and other for both.
func LeaveTypesFor(market Market) []LeaveType {
	switch market {
	case Philippines:
		return []LeaveType{ServiceIncentive, Vacation, SickPH, Unpaid, Other}
	default:
		return []LeaveType{Casual, Sick, Earned, Unpaid, Other}
	}
}

// Label is how a leave type is written on screen.
func (l LeaveType) Label() string {
	switch l {
	case Casual:
		return "Casual leave"
	case Sick:
		return "Sick leave"
	case Earned:
		return "Earned / privilege leave"
	case ServiceIncentive:
		return "Service incentive leave"
	case Vacation:
		return "Vacation leave"
	case SickPH:
		return "Sick leave"
	case Unpaid:
		return "Leave without pay"
	case Other:
		return "Other leave"
	}
	return string(l)
}

// Paid reports whether a day of this leave is a paid day on the sheet.
func (l LeaveType) Paid() bool { return l != Unpaid && l != Other }

// ParseLeaveType reads a leave type from a form or a CSV.
func ParseLeaveType(raw string) (LeaveType, error) {
	candidate := LeaveType(strings.ToLower(strings.TrimSpace(raw)))
	for _, leave := range AllLeaveTypes() {
		if candidate == leave {
			return leave, nil
		}
	}
	return "", fmt.Errorf("%q is not a leave type this register keeps", raw)
}

// LeaveStatus is where a request has got to.
type LeaveStatus string

const (
	// Requested is the state a request starts in.
	Requested LeaveStatus = "requested"
	// Approved, Rejected and Cancelled are the answers.
	Approved  LeaveStatus = "approved"
	Rejected  LeaveStatus = "rejected"
	Cancelled LeaveStatus = "cancelled"
)

// AllLeaveStatuses is every decision that can be appended.
func AllLeaveStatuses() []LeaveStatus {
	return []LeaveStatus{Approved, Rejected, Cancelled}
}

// ParseLeaveStatus reads a decision from a form.
func ParseLeaveStatus(raw string) (LeaveStatus, error) {
	candidate := LeaveStatus(strings.ToLower(strings.TrimSpace(raw)))
	for _, status := range append(AllLeaveStatuses(), Requested) {
		if candidate == status {
			return status, nil
		}
	}
	return "", fmt.Errorf("%q is not a decision: use approved, rejected or cancelled", raw)
}

// LeaveSpan is the dates a request covers.
type LeaveSpan struct {
	Type LeaveType `json:"type"`
	From Date      `json:"from"`
	To   Date      `json:"to"`
	// HalfDay marks a single half day. A span of more than one day cannot be a
	// half day, which Normalise enforces.
	HalfDay bool `json:"halfDay"`
	// Note is the reason the staff member gave.
	Note string `json:"note"`
}

// Normalise checks a span and tidies it.
func (s LeaveSpan) Normalise() (LeaveSpan, error) {
	leave, err := ParseLeaveType(string(s.Type))
	if err != nil {
		return LeaveSpan{}, err
	}
	s.Type = leave
	if s.From.Zero() {
		return LeaveSpan{}, fmt.Errorf("a leave request needs a first day")
	}
	if s.To.Zero() {
		s.To = s.From
	}
	if s.To.Before(s.From) {
		return LeaveSpan{}, fmt.Errorf("the leave ends on %s, before it starts on %s", s.To, s.From)
	}
	if DaysBetween(s.From, s.To) > 365 {
		return LeaveSpan{}, fmt.Errorf("a leave request of more than a year is not a leave request")
	}
	if s.HalfDay && !s.From.Equal(s.To) {
		return LeaveSpan{}, fmt.Errorf("a half day is one day: %s to %s is %d", s.From, s.To, DaysBetween(s.From, s.To)+1)
	}
	s.Note = strings.TrimSpace(s.Note)
	return s, nil
}

// Covers reports whether a day falls inside the span.
func (s LeaveSpan) Covers(on Date) bool {
	if s.From.Zero() {
		return false
	}
	return !on.Before(s.From) && !on.After(s.To)
}

// Days is the number of calendar days the span covers, a half day counting as
// a half. It is returned in halves — 3 means one and a half days — because a
// half day is the smallest unit a leave card uses and halves keep the
// arithmetic in whole numbers.
func (s LeaveSpan) Halves() int {
	if s.From.Zero() {
		return 0
	}
	if s.HalfDay {
		return 1
	}
	return 2 * (DaysBetween(s.From, s.To) + 1)
}

// LeaveDecisionBody is the owner's answer to a request.
type LeaveDecisionBody struct {
	// RequestSeq is the ledger entry being answered.
	RequestSeq int         `json:"requestSeq"`
	Status     LeaveStatus `json:"status"`
	Note       string      `json:"note"`
}

// LeaveRecord is a request and everything that happened to it, which is what
// the leave screen shows. It is derived by replaying the ledger, never stored.
type LeaveRecord struct {
	// Seq is the request's entry in the ledger.
	Seq        int         `json:"seq"`
	Staff      string      `json:"staff"`
	Name       string      `json:"name"`
	Span       LeaveSpan   `json:"span"`
	Status     LeaveStatus `json:"status"`
	DecidedOn  Date        `json:"decidedOn"`
	DecidedSeq int         `json:"decidedSeq"`
	Note       string      `json:"note"`
	// RequestedOn is the day the request was written into the register, which
	// against the first day of the leave shows whether it was asked for in
	// advance or after the event.
	RequestedOn Date `json:"requestedOn"`
	// BackDated marks a request written up after the leave had started.
	BackDated bool `json:"backDated"`
	// Halves is the length in half days.
	Halves int `json:"halves"`
}

// Leave replays the ledger into one record per request, newest first. A later
// decision wins over an earlier one, which is how a cancellation after an
// approval works; every decision stays in the ledger either way.
func (r *Register) Leave(code string) []LeaveRecord {
	code = NormaliseCode(code)
	superseded := r.Superseded()
	byRequest := map[int]*LeaveRecord{}
	order := []int{}

	for _, event := range r.Events {
		if event.Kind != LeaveRequest || superseded[event.Seq] || event.Leave == nil {
			continue
		}
		if code != "" && event.Staff != code {
			continue
		}
		record := &LeaveRecord{
			Seq:         event.Seq,
			Staff:       event.Staff,
			Name:        r.NameOf(event.Staff),
			Span:        *event.Leave,
			Status:      Requested,
			Note:        event.Leave.Note,
			RequestedOn: event.RecordedOn,
			BackDated:   event.RecordedOn.After(event.Leave.From),
			Halves:      event.Leave.Halves(),
		}
		byRequest[event.Seq] = record
		order = append(order, event.Seq)
	}

	for _, event := range r.Events {
		if event.Kind != LeaveDecision || superseded[event.Seq] || event.Decision == nil {
			continue
		}
		record, ok := byRequest[event.Decision.RequestSeq]
		if !ok {
			continue
		}
		record.Status = event.Decision.Status
		record.DecidedOn = event.RecordedOn
		record.DecidedSeq = event.Seq
		if event.Decision.Note != "" {
			record.Note = event.Decision.Note
		}
	}

	out := make([]LeaveRecord, 0, len(order))
	for _, seq := range order {
		out = append(out, *byRequest[seq])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Seq > out[j].Seq })
	return out
}

// LeaveOn is the approved leave covering one person on one day, if there is
// any. Only an approved request keeps somebody off the absent list; a request
// nobody answered leaves the day open, which is the honest reading.
func (r *Register) LeaveOn(code string, on Date) (LeaveRecord, bool) {
	for _, record := range r.Leave(code) {
		if record.Status == Approved && record.Span.Covers(on) {
			return record, true
		}
	}
	return LeaveRecord{}, false
}

// LeaveBalance is one person's standing in one leave type over a year.
type LeaveBalance struct {
	Type LeaveType `json:"type"`
	// Entitled is the days the contract or the Act gives, from the roster.
	Entitled int `json:"entitled"`
	// ApprovedHalves and PendingHalves are what has been approved and what is
	// still waiting, in half days.
	ApprovedHalves int `json:"approvedHalves"`
	PendingHalves  int `json:"pendingHalves"`
	// RemainingHalves is what is left of the entitlement. It can go negative,
	// and the sheet shows it negative rather than clamping, because leave
	// taken beyond an entitlement is a real thing that has to be settled.
	RemainingHalves int `json:"remainingHalves"`
	// Statutory marks the types this tool can name a source for.
	Statutory bool `json:"statutory"`
}

// LeaveBalances is one person's leave standing for a calendar year. A leave
// year is very often not the calendar year — many Indian establishments run it
// to 31 March, and a Philippine service incentive leave runs from the
// anniversary of joining — so the year is a parameter and the screen says what
// it is counting.
func (r *Register) LeaveBalances(code string, year int) []LeaveBalance {
	person, found := r.Staff(code)
	if !found {
		return []LeaveBalance{}
	}

	approved := map[LeaveType]int{}
	pending := map[LeaveType]int{}
	for _, record := range r.Leave(person.Code) {
		if record.Span.From.Year != year {
			continue
		}
		switch record.Status {
		case Approved:
			approved[record.Span.Type] += record.Halves
		case Requested:
			pending[record.Span.Type] += record.Halves
		}
	}

	seen := map[LeaveType]bool{}
	out := []LeaveBalance{}
	add := func(leave LeaveType) {
		if seen[leave] {
			return
		}
		seen[leave] = true
		entitled := person.Entitlements[leave]
		out = append(out, LeaveBalance{
			Type:            leave,
			Entitled:        entitled,
			ApprovedHalves:  approved[leave],
			PendingHalves:   pending[leave],
			RemainingHalves: 2*entitled - approved[leave],
			Statutory:       leave == ServiceIncentive,
		})
	}
	for _, leave := range LeaveTypesFor(person.Market) {
		add(leave)
	}
	for _, leave := range AllLeaveTypes() {
		if approved[leave] > 0 || pending[leave] > 0 || person.Entitlements[leave] > 0 {
			add(leave)
		}
	}
	return out
}

// ServiceIncentiveLeaveApplies reports whether article 95 of the Philippine
// Labor Code reaches this establishment, and says why either way.
//
// Article 95 gives five days of leave with pay a year to an employee who has
// rendered at least one year of service. Article 95(b) takes the establishment
// out of it when it regularly employs fewer than ten employees. A micro-team is
// usually on the exempt side of that line, which is worth saying plainly rather
// than quietly leaving five days in a column.
func (r *Register) ServiceIncentiveLeaveApplies() (applies bool, headcount int, why string) {
	headcount = r.Params.Headcount
	if headcount <= 0 {
		headcount = r.ActiveHeadcount()
	}
	if r.Params.Market != Philippines {
		return false, headcount, "Service incentive leave is a Philippine rule; this register is set to India."
	}
	if headcount < SmallEstablishmentCeiling {
		return false, headcount, fmt.Sprintf(
			"This establishment regularly employs %d, which is fewer than %d, so article 95(b) of the Labor Code exempts it from service incentive leave. Anything you give is your own policy, and a policy once given is hard to take back — check with DOLE or your own adviser.",
			headcount, SmallEstablishmentCeiling)
	}
	return true, headcount, fmt.Sprintf(
		"This establishment regularly employs %d, so article 95 applies: %d days of leave with pay a year for everybody who has rendered at least one year of service.",
		headcount, PHServiceIncentiveLeaveDays)
}
