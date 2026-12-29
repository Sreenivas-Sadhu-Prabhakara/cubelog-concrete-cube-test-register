package cube

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// now is the clock the tests record at: noon local on 29 December 2026.
var now = time.Date(2026, 12, 29, 12, 0, 0, 0, time.Local)

const today = Date("2026-12-29")

func mustAppend(t *testing.T, r *Register, e Entry) Entry {
	t.Helper()
	out, err := r.Append(e, now)
	if err != nil {
		t.Fatalf("append %s: %v", e.Kind, err)
	}
	return out
}

func cubeSet(id, batch string, grade int64, cast Date) Set {
	return Set{ID: id, Batch: batch, Location: "Slab L3 bay " + id, Standard: IS456, Grade: grade, Cast: cast, Shape: "cube", Size: 150}
}

func addSet(t *testing.T, r *Register, s Set) {
	t.Helper()
	mustAppend(t, r, Entry{Kind: KindSet, Set: &s})
}

func kn(vals ...float64) []int64 {
	out := make([]int64, len(vals))
	for i, v := range vals {
		out[i] = int64(v*1000 + 0.5)
	}
	return out
}

func addResult(t *testing.T, r *Register, set string, age int, tested Date, loads []int64) Entry {
	t.Helper()
	return mustAppend(t, r, Entry{Kind: KindResult, Result: &Result{Set: set, Age: age, Tested: tested, Loads: loads, By: "Site lab"}})
}

func state(t *testing.T, r *Register) *State {
	t.Helper()
	st, err := r.Replay()
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestSetIDsAndBatchesFoldTyping(t *testing.T) {
	r := New()
	addSet(t, r, cubeSet("C-14", "Slab L3", 2500, "2026-11-01"))
	s := cubeSet("c 14", "slab-l3", 2500, "2026-11-01")
	if _, err := r.Append(Entry{Kind: KindSet, Set: &s}, now); err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("a look-alike set ID was accepted: %v", err)
	}
	addSet(t, r, cubeSet("C-15", "slab-l3", 2500, "2026-11-02"))
	st := state(t, r)
	if keys := st.BatchKeys(); len(keys) != 1 {
		t.Fatalf("batches %v", keys)
	}
	b, _ := st.Judge("slabl3", today)
	if len(b.Spellings) != 2 || !strings.Contains(strings.Join(b.Verdict.Notes, " "), "typed as") {
		t.Errorf("the two spellings are not shown: %+v", b.Verdict.Notes)
	}
}

func TestBatchIsOneGradeAndMix(t *testing.T) {
	r := New()
	addSet(t, r, cubeSet("A1", "Raft", 2500, "2026-11-01"))
	s := cubeSet("A2", "Raft", 3000, "2026-11-01")
	if _, err := r.Append(Entry{Kind: KindSet, Set: &s}, now); err == nil {
		t.Error("an M30 set joined an M25 batch")
	}
	s = cubeSet("A2", "Raft", 2500, "2026-11-01")
	s.Mix = "RMC-B"
	if _, err := r.Append(Entry{Kind: KindSet, Set: &s}, now); err == nil {
		t.Error("a second mix joined the batch")
	}
}

func TestRefusesImpossibleEntries(t *testing.T) {
	r := New()
	future := cubeSet("F1", "B", 2500, "2027-01-05")
	if _, err := r.Append(Entry{Kind: KindSet, Set: &future}, now); err == nil {
		t.Error("a casting date in the future was accepted")
	}
	cyl := cubeSet("F2", "B", 2500, "2026-11-01")
	cyl.Shape = "cylinder"
	if _, err := r.Append(Entry{Kind: KindSet, Set: &cyl}, now); err == nil {
		t.Error("an IS 456 set on cylinders was accepted")
	}
	odd := cubeSet("F3", "B", 2500, "2026-11-01")
	odd.Size = 15
	if _, err := r.Append(Entry{Kind: KindSet, Set: &odd}, now); err == nil {
		t.Error("a 15 mm cube was accepted")
	}
	addSet(t, r, cubeSet("S1", "B", 2500, "2026-11-01"))
	bad := []Result{
		{Set: "S1", Age: 28, Tested: "2026-10-30", Loads: kn(700, 700, 700), By: "x"}, // before casting
		{Set: "S1", Age: 28, Tested: "2027-01-02", Loads: kn(700, 700, 700), By: "x"}, // future
		{Set: "S1", Age: 14, Tested: "2026-11-15", Loads: kn(700, 700, 700), By: "x"}, // not a scheduled age
		{Set: "S1", Age: 28, Tested: "2026-11-29", Loads: kn(700, 700, 700)},          // nobody tested it
		{Set: "S9", Age: 28, Tested: "2026-11-29", Loads: kn(700, 700, 700), By: "x"}, // no such set
		{Set: "S1", Age: 28, Tested: "2026-11-29", Loads: []int64{}, By: "x"},
	}
	for i, res := range bad {
		res := res
		if _, err := r.Append(Entry{Kind: KindResult, Result: &res}, now); err == nil {
			t.Errorf("bad result %d accepted", i)
		}
	}
	addResult(t, r, "S1", 28, "2026-11-29", kn(700, 700, 700))
	if _, err := r.Append(Entry{Kind: KindResult, Result: &Result{Set: "S1", Age: 28, Tested: "2026-11-29", Loads: kn(800, 800, 800), By: "x"}}, now); err == nil {
		t.Error("a second 28-day result replaced the first without a correction")
	}
}

func TestCorrectionsSupersedeAndStayVisible(t *testing.T) {
	r := New()
	addSet(t, r, cubeSet("S1", "B", 2500, "2026-11-01"))
	first := addResult(t, r, "S1", 28, "2026-11-29", kn(500, 510, 520))
	fix := Result{Set: "S1", Age: 28, Tested: "2026-11-29", Loads: kn(700, 710, 720), By: "Site lab"}
	if _, err := r.Append(Entry{Kind: KindCorrectResult, Supersedes: first.Seq, Result: &fix}, now); err == nil {
		t.Error("a correction with no reason was accepted")
	}
	if _, err := r.Append(Entry{Kind: KindCorrectResult, Supersedes: 1, Reason: "typo", Result: &fix}, now); err == nil {
		t.Error("a correction superseding the wrong entry was accepted")
	}
	c := mustAppend(t, r, Entry{Kind: KindCorrectResult, Supersedes: first.Seq, Reason: "loads typed from the wrong row", Result: &fix})
	if _, err := r.Append(Entry{Kind: KindCorrectResult, Supersedes: first.Seq, Reason: "again", Result: &fix}, now); err == nil {
		t.Error("a second correction of the already-superseded entry was accepted")
	}
	st := state(t, r)
	v := st.View(st.Sets["s1"], today)
	res := v.Tests[1].Result
	if res.Seq != c.Seq || !res.Superseded || len(res.History) != 1 || !strings.Contains(res.History[0].Was, "500, 510, 520") {
		t.Errorf("the correction is not visible: %+v", res)
	}
	if len(r.Entries) != 3 || r.Entries[1].Result.Loads[0] != 500_000 {
		t.Error("the original entry was changed")
	}
}

func TestCorrectedCastingDateMovesTheSchedule(t *testing.T) {
	r := New()
	addSet(t, r, cubeSet("S1", "B", 2500, "2026-12-01"))
	fixed := cubeSet("S1", "B", 2500, "2026-12-02")
	mustAppend(t, r, Entry{Kind: KindCorrectSet, Supersedes: 1, Reason: "cast after midnight", Set: &fixed})
	st := state(t, r)
	v := st.View(st.Sets["s1"], today)
	if v.Tests[1].Due != "2026-12-30" || len(v.History) != 1 {
		t.Errorf("due %s, history %v", v.Tests[1].Due, v.History)
	}
}

func TestVoidKeepsTheSetAndBlocksResults(t *testing.T) {
	r := New()
	addSet(t, r, cubeSet("S1", "B", 2500, "2026-11-01"))
	mustAppend(t, r, Entry{Kind: KindVoid, VoidSet: "s1", Reason: "registered twice"})
	if _, err := r.Append(Entry{Kind: KindResult, Result: &Result{Set: "S1", Age: 28, Tested: "2026-11-29", Loads: kn(700, 700, 700), By: "x"}}, now); err == nil {
		t.Error("a result was recorded against a voided set")
	}
	st := state(t, r)
	b, ok := st.Judge("b", today)
	if !ok || b.Verdict.Status != VerdictNotJudged || len(b.Sets) != 1 {
		t.Errorf("a batch of only voided sets: %+v", b.Verdict)
	}
	if len(st.Board(today)) != 0 {
		t.Error("a voided set is still on the board")
	}
}

func TestChainNamesTheTamperedEntry(t *testing.T) {
	r := New()
	addSet(t, r, cubeSet("S1", "B", 2500, "2026-11-01"))
	addResult(t, r, "S1", 7, "2026-11-08", kn(450, 460, 470))
	addResult(t, r, "S1", 28, "2026-11-29", kn(500, 510, 520))
	addSet(t, r, cubeSet("S2", "B", 2500, "2026-11-02"))
	if b := Verify(r.Entries); b != nil {
		t.Fatalf("fresh chain broken: %+v", b)
	}
	raw, _ := json.Marshal(r)
	edited := strings.Replace(string(raw), "500000", "700000", 1) // lift a failing 28-day load
	if edited == string(raw) {
		t.Fatal("test did not change anything")
	}
	var back Register
	if err := json.Unmarshal([]byte(edited), &back); err != nil {
		t.Fatal(err)
	}
	b := Verify(back.Entries)
	if b == nil || b.Index != 2 || b.Seq != 3 {
		t.Fatalf("tamper not found at entry 3: %+v", b)
	}
	if _, err := back.Append(Entry{Kind: KindVoid, VoidSet: "S2", Reason: "x"}, now); err == nil {
		t.Error("an entry was appended to a broken chain")
	}
	// Dropping an entry is caught too.
	cut := append([]Entry{}, r.Entries[:1]...)
	cut = append(cut, r.Entries[2:]...)
	if b := Verify(cut); b == nil || b.Index != 1 {
		t.Errorf("a removed entry was not caught: %+v", b)
	}
	// An unknown canonical version is refused, not silently re-hashed.
	r.Entries[0].V = "cubelog-entry-v0"
	if b := Verify(r.Entries); b == nil || b.Index != 0 {
		t.Error("a foreign version tag verified")
	}
}

func TestRulesValidateAndConfirm(t *testing.T) {
	r := New()
	bad := DefaultRules(IS456)
	bad.GroupSize = 0
	if _, err := r.Append(Entry{Kind: KindRules, Rules: &bad}, now); err == nil {
		t.Error("a group size of 0 was accepted")
	}
	half := DefaultRules(IS456)
	half.Confirmed = &Confirmation{By: "R. Iyer", On: "2026-12-29"}
	if _, err := r.Append(Entry{Kind: KindRules, Rules: &half}, now); err == nil {
		t.Error("a confirmation without the copy of the code checked was accepted")
	}
	late := DefaultRules(IS456)
	late.Confirmed = &Confirmation{By: "R. Iyer", On: "2027-01-05", Reference: "BIS copy with Amd 1-6"}
	if _, err := r.Append(Entry{Kind: KindRules, Rules: &late}, now); err == nil {
		t.Error("a confirmation dated in the future was accepted")
	}
	st := state(t, r)
	if rs := st.RulesFor(IS456); !rs.Default || rs.Rules.Confirmed != nil {
		t.Error("starting values must be unconfirmed")
	}
}

// A register written in one time zone must still open in another: replay
// once read "cast today" against the replaying machine's own day and refused
// the whole file. Writing still refuses a casting date after the writer's day.
func TestRegisterReplaysInAnotherTimeZone(t *testing.T) {
	saved := time.Local
	defer func() { time.Local = saved }()
	time.Local = time.FixedZone("IST", 19800)
	r := New()
	night := time.Date(2026, 12, 29, 0, 30, 0, 0, time.Local) // a night pour registered just after midnight
	s := cubeSet("N1", "Night pour", 2500, "2026-12-29")
	if _, err := r.Append(Entry{Kind: KindSet, Set: &s}, night); err != nil {
		t.Fatal(err)
	}
	s = cubeSet("N2", "Night pour", 2500, "2026-12-30")
	if _, err := r.Append(Entry{Kind: KindSet, Set: &s}, night); err == nil {
		t.Error("a casting date after the writer's day was accepted")
	}
	time.Local = time.UTC // the same file opened on a machine left on UTC, where it is still 28 December
	if _, err := r.Replay(); err != nil {
		t.Errorf("the register no longer replays in another time zone: %v", err)
	}
}
