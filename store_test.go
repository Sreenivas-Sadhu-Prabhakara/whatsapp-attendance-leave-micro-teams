package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/whatsapp-attendance-leave-micro-teams/internal/attendance"
)

func tempStore(t *testing.T) *Store {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "register.json"))
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func seed(t *testing.T, store *Store) {
	t.Helper()
	err := store.Write(func(r *attendance.Register) error {
		r.Params = attendance.DefaultParams(attendance.Philippines)
		_, err := r.PutStaff(attendance.Staff{
			Code: "mila", Name: "Mila Reyes", Phone: "639171234567",
			Market: attendance.Philippines, Site: "shop",
			ShiftStart: attendance.MustParseMinute("08:00"),
			WeeklyOff:  time.Sunday, SecondOff: attendance.NoSecondOff,
			DailyWageMinor: 61000,
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestOpeningAMissingFileLeavesNothingBehind(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nothing-here.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("just opening the tool created a data file")
	}
	store.Read(func(r *attendance.Register) {
		if len(r.Roster) != 0 || len(r.Events) != 0 {
			t.Error("an empty register is not empty")
		}
	})
}

func TestTheDataFileIsReadableByItsOwnerAndNobodyElse(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions")
	}
	store := tempStore(t)
	seed(t, store)

	info, err := os.Stat(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Errorf("the register is mode %o, want 0600: it holds somebody's staff details", mode)
	}
}

func TestTheRegisterSurvivesBeingClosedAndReopened(t *testing.T) {
	store := tempStore(t)
	seed(t, store)
	now := attendance.Clock{On: attendance.MustParseDate("2026-03-03"), At: attendance.MustParseMinute("18:00")}
	if err := store.Write(func(r *attendance.Register) error {
		for _, punch := range []struct {
			kind attendance.EventKind
			at   string
		}{{attendance.CheckIn, "08:00"}, {attendance.CheckOut, "17:00"}} {
			if _, err := r.Append(attendance.Event{
				Kind: punch.kind, Staff: "mila", On: now.On,
				At: attendance.MustParseMinute(punch.at), Source: attendance.FromWhatsApp,
			}, now); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *attendance.Register) {
		if len(r.Events) != 2 {
			t.Fatalf("%d entries came back, want 2", len(r.Events))
		}
		// The chain has to survive the round trip through JSON, or the tool
		// would report every reopened register as tampered with.
		if check := r.Verify(); !check.Intact {
			t.Errorf("the chain broke in the file: %+v", check)
		}
		person, found := r.Staff("mila")
		if !found || person.ShiftStart != attendance.MustParseMinute("08:00") {
			t.Errorf("the roster came back as %+v", person)
		}
		if person.DailyWageMinor != 61000 {
			t.Errorf("the wage came back as %d minor units", person.DailyWageMinor)
		}
	})
}

func TestAFailedWriteChangesNothing(t *testing.T) {
	store := tempStore(t)
	seed(t, store)
	before, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}

	err = store.Write(func(r *attendance.Register) error {
		// A punch for a day that has not happened: the domain refuses it.
		_, appendErr := r.Append(attendance.Event{
			Kind: attendance.CheckIn, Staff: "mila",
			On: attendance.MustParseDate("2026-03-10"), At: attendance.MustParseMinute("09:00"),
		}, attendance.Clock{On: attendance.MustParseDate("2026-03-03"), At: 600})
		return appendErr
	})
	if err == nil {
		t.Fatal("the rejected entry was accepted")
	}

	after, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("a rejected edit still rewrote the data file")
	}
	store.Read(func(r *attendance.Register) {
		if len(r.Events) != 0 {
			t.Error("a rejected edit still changed memory")
		}
	})
}

func TestACorruptFileIsRefusedRatherThanOverwritten(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, []byte("{not json at all"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a file that is not JSON was opened and would have been overwritten")
	}
	// An empty file, on the other hand, is simply a register nobody has used.
	empty := filepath.Join(t.TempDir(), "empty.json")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(empty); err != nil {
		t.Fatalf("an empty file was refused: %v", err)
	}
}

func TestAnEditToTheFileShowsUpAsABrokenChain(t *testing.T) {
	store := tempStore(t)
	seed(t, store)
	now := attendance.Clock{On: attendance.MustParseDate("2026-03-03"), At: attendance.MustParseMinute("18:00")}
	if err := store.Write(func(r *attendance.Register) error {
		_, err := r.Append(attendance.Event{
			Kind: attendance.CheckIn, Staff: "mila", On: now.On,
			At: attendance.MustParseMinute("09:30"), Source: attendance.FromWhatsApp,
		}, now)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// Somebody opens the file in a text editor and moves a late arrival back.
	raw, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	events := document["events"].([]any)
	events[0].(map[string]any)["at"] = "08:00"
	edited, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.Path(), edited, 0o600); err != nil {
		t.Fatal(err)
	}

	reopened, err := OpenStore(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	reopened.Read(func(r *attendance.Register) {
		check := r.Verify()
		if check.Intact {
			t.Fatal("the edited file loaded as an intact register")
		}
		if check.BrokenAt != 1 {
			t.Errorf("BrokenAt = %d, want 1", check.BrokenAt)
		}
		// And the edit is still there: the tool reports it, it does not undo
		// it or refuse to open the file.
		if got, _ := r.Event(1); got.At != attendance.MustParseMinute("08:00") {
			t.Errorf("the entry reads %s; the tool should report the edit, not revert it", got.At)
		}
	})
}

func TestReplaceRosterNeverTouchesTheLedger(t *testing.T) {
	store := tempStore(t)
	seed(t, store)
	now := attendance.Clock{On: attendance.MustParseDate("2026-03-03"), At: attendance.MustParseMinute("18:00")}
	if err := store.Write(func(r *attendance.Register) error {
		_, err := r.Append(attendance.Event{
			Kind: attendance.CheckIn, Staff: "mila", On: now.On, At: attendance.MustParseMinute("08:00"),
		}, now)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	if err := store.ReplaceRoster([]attendance.Staff{{
		Code: "ben", Name: "Ben", Market: attendance.Philippines,
		WeeklyOff: time.Sunday, SecondOff: attendance.NoSecondOff,
	}}); err != nil {
		t.Fatal(err)
	}
	store.Read(func(r *attendance.Register) {
		if len(r.Events) != 1 {
			t.Errorf("%d entries after replacing the roster, want the ledger untouched", len(r.Events))
		}
		if !r.Verify().Intact {
			t.Error("replacing the roster broke the ledger's chain")
		}
		if len(r.Roster) != 1 || r.Roster[0].Code != "ben" {
			t.Errorf("the roster is %+v", r.Roster)
		}
		// The punch still names the person it was recorded against, even
		// though they have gone from the directory.
		if got, _ := r.Event(1); got.Staff != "mila" {
			t.Errorf("the punch now points at %q", got.Staff)
		}
	})
}
