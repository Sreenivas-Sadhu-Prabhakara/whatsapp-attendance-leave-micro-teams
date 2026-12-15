package attendance

import (
	"fmt"
	"sort"
	"strings"
)

// Register is the whole of one firm's attendance and leave record: who is on
// the roster, the append-only ledger of everything that happened, and the
// working-time figures the sheet is computed with.
//
// The roster is editable — a misspelt name is a misspelt name. The ledger is
// not: see Append, which is the only way an entry gets in.
type Register struct {
	Params Params  `json:"params"`
	Roster []Staff `json:"roster"`
	Events []Event `json:"events"`
}

// New is an empty register for an Indian establishment, which Normalise or the
// settings screen then adjusts.
func New() *Register {
	return &Register{
		Params: DefaultParams(India),
		Roster: []Staff{},
		Events: []Event{},
	}
}

// Normalise tidies a register loaded from a file: it fills in figures an older
// or hand-written file left out, tidies every roster row, and sorts the roster
// by name. It does not touch the ledger beyond sorting nothing, because
// reordering a ledger would break its chain, which is the point.
func (r *Register) Normalise() {
	r.Params = r.Params.Normalise()
	for i := range r.Roster {
		r.Roster[i] = r.Roster[i].Normalise()
	}
	sort.SliceStable(r.Roster, func(i, j int) bool {
		if r.Roster[i].Site != r.Roster[j].Site {
			return r.Roster[i].Site < r.Roster[j].Site
		}
		return strings.ToLower(r.Roster[i].Name) < strings.ToLower(r.Roster[j].Name)
	})
	if r.Roster == nil {
		r.Roster = []Staff{}
	}
	if r.Events == nil {
		r.Events = []Event{}
	}
}

// Staff finds one person by code.
func (r *Register) Staff(code string) (Staff, bool) {
	code = NormaliseCode(code)
	for _, person := range r.Roster {
		if person.Code == code {
			return person, true
		}
	}
	return Staff{}, false
}

// NameOf is a person's name, falling back to their code when they are not on
// the roster — which can happen to a ledger imported from a sheet.
func (r *Register) NameOf(code string) string {
	if person, found := r.Staff(code); found {
		return person.Name
	}
	return code
}

// PutStaff adds or updates a roster row.
//
// A code is immutable once anything in the ledger points at it: renaming it
// would orphan every punch that person ever made. The name, the phone, the
// shift, the wage and the rest are all editable, because the roster is a
// directory. Nobody is ever removed — RetireStaff gives them a last working
// day instead, so their days stay attributable.
func (r *Register) PutStaff(in Staff) (Staff, error) {
	// The market is checked before Normalise, which falls back to India for
	// anything it does not recognise. That fallback is right for a spreadsheet
	// row, where losing the row would be worse — ReadRosterCSV normalises and
	// warns before it gets here — but wrong for a form, where somebody picked
	// something and must be told it is not a market this tool knows.
	if _, err := ParseMarket(string(in.Market)); err != nil {
		return Staff{}, err
	}
	person := in.Normalise()
	if err := person.Validate(); err != nil {
		return Staff{}, err
	}
	for i, existing := range r.Roster {
		if existing.Code == person.Code {
			r.Roster[i] = person
			return person, nil
		}
	}
	for _, existing := range r.Roster {
		if existing.Phone != "" && existing.Phone == person.Phone {
			return Staff{}, fmt.Errorf("%s already has the number %s: two people on one WhatsApp number would make the messages go to the wrong person", existing.Name, existing.Phone)
		}
	}
	r.Roster = append(r.Roster, person)
	r.Normalise()
	return person, nil
}

// RetireStaff records a last working day. The person stays on the register
// with every day they worked; they simply stop being expected.
func (r *Register) RetireStaff(code string, lastDay Date) (Staff, error) {
	code = NormaliseCode(code)
	for i, person := range r.Roster {
		if person.Code != code {
			continue
		}
		if lastDay.Zero() {
			return Staff{}, fmt.Errorf("a last working day is needed")
		}
		if !person.JoinedOn.Zero() && lastDay.Before(person.JoinedOn) {
			return Staff{}, fmt.Errorf("%s joined on %s, so %s cannot be their last day", person.Name, person.JoinedOn, lastDay)
		}
		r.Roster[i].LeftOn = lastDay
		return r.Roster[i], nil
	}
	return Staff{}, fmt.Errorf("%q is not on the roster", code)
}

// Active is everybody on the books on a day, in roster order.
func (r *Register) Active(on Date) []Staff {
	out := []Staff{}
	for _, person := range r.Roster {
		if person.Employed(on) {
			out = append(out, person)
		}
	}
	return out
}

// ActiveHeadcount is how many people are on the books today, used as the
// default for the Philippine fewer-than-ten exemption when the owner has not
// said what the establishment regularly employs.
func (r *Register) ActiveHeadcount() int { return len(r.Active(Today())) }

// Sites is every distinct site on the roster, in order, with the unnamed main
// premises first.
func (r *Register) Sites() []string {
	seen := map[string]bool{}
	out := []string{}
	for _, person := range r.Roster {
		if seen[person.Site] {
			continue
		}
		seen[person.Site] = true
		out = append(out, person.Site)
	}
	sort.Strings(out)
	return out
}

// Codes is every roster code, for validation and for a dropdown.
func (r *Register) Codes() []string {
	out := make([]string, 0, len(r.Roster))
	for _, person := range r.Roster {
		out = append(out, person.Code)
	}
	return out
}
