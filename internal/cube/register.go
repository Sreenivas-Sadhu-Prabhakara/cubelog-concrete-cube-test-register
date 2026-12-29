package cube

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"
)

// FileFormat marks a cube register file. A file without it is refused rather
// than opened as an empty register.
const FileFormat = "cubelog-register-v1"

// Register is the whole data file: one append-only, hash-chained list.
type Register struct {
	Format  string  `json:"format"`
	Entries []Entry `json:"entries"`
}

// New is an empty register.
func New() *Register { return &Register{Format: FileFormat, Entries: []Entry{}} }

// Key folds a typed name to the form two spellings of one thing share:
// "C-14", "c 14" and "C14" are one set; "Slab L3" and "slab-l3" one batch.
func Key(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// Change is one correction or void, kept so the report can show it.
type Change struct {
	Seq      int       `json:"seq"`
	Recorded time.Time `json:"recorded"`
	Reason   string    `json:"reason"`
	Was      string    `json:"was"`
}

// ResultState is a result as it now stands, with what it replaced.
type ResultState struct {
	Result
	Seq      int      `json:"seq"`      // the entry now holding these values
	FirstSeq int      `json:"firstSeq"` // the entry that first recorded the result
	History  []Change `json:"history"`
}

// SetState is a set as it now stands.
type SetState struct {
	Set
	Key        string               `json:"key"`
	RegSeq     int                  `json:"regSeq"`
	CurrentSeq int                  `json:"currentSeq"`
	Recorded   time.Time            `json:"recorded"`
	History    []Change             `json:"history"`
	Void       *Change              `json:"void,omitempty"`
	Results    map[int]*ResultState `json:"-"`
	Spellings  []string             `json:"-"` // batch names as typed, for look-alikes
}

// RulesState is the acceptance setting now in force for a standard.
type RulesState struct {
	Rules   Rules `json:"rules"`
	Seq     int   `json:"seq"` // 0 = the built-in starting values, never saved
	Default bool  `json:"default"`
}

// State is the register replayed.
type State struct {
	Sets  map[string]*SetState
	Order []string // set keys in registration order
	Rules map[Standard]RulesState

	strictDay Date // set by Append: the writer's own day, so a future date is refused as typed
}

// Replay rebuilds the state from the entries in the order they were
// written. Anything derived (strengths, verdicts, due dates) is computed from
// this, never stored.
func (r *Register) Replay() (*State, error) {
	st := &State{Sets: map[string]*SetState{}, Rules: map[Standard]RulesState{}}
	for i := range r.Entries {
		if err := st.apply(r.Entries[i]); err != nil {
			return nil, fmt.Errorf("entry %d: %w", r.Entries[i].Seq, err)
		}
	}
	return st, nil
}

// RulesFor is the setting in force, or the unconfirmed starting values.
func (st *State) RulesFor(std Standard) RulesState {
	if rs, ok := st.Rules[std]; ok {
		return rs
	}
	return RulesState{Rules: DefaultRules(std), Default: true}
}

func localDay(t time.Time) Date { return Date(t.Local().Format(dateLayout)) }

// latestDay is the calendar day at t in the zone furthest ahead (UTC+14).
// Replay checks "not in the future" against it, so a register written in one
// zone still opens on a machine set to another (a lab box left on UTC, a file
// carried from Manila to Pune); Append checks against the writer's own day.
func latestDay(t time.Time) Date {
	return Date(t.In(time.FixedZone("UTC+14", 14*3600)).Format(dateLayout))
}

func (st *State) apply(e Entry) error {
	day := latestDay(e.Recorded)
	if st.strictDay != "" {
		day = st.strictDay
	}
	switch e.Kind {
	case KindRules:
		if e.Rules == nil {
			return errors.New("a rules entry carries no rules")
		}
		if err := e.Rules.Validate(); err != nil {
			return err
		}
		if c := e.Rules.Confirmed; c != nil && day.DaysTo(c.On) > 0 {
			return fmt.Errorf("the confirmation date %s is after the day it was recorded", c.On)
		}
		st.Rules[e.Rules.Standard] = RulesState{Rules: *e.Rules, Seq: e.Seq}
	case KindSet:
		if e.Set == nil {
			return errors.New("a set entry carries no set")
		}
		in, err := checkSet(*e.Set, day)
		if err != nil {
			return err
		}
		key := Key(in.ID)
		if old, ok := st.Sets[key]; ok {
			return fmt.Errorf("set %q is already registered as %q (entry %d); IDs are compared ignoring case, spaces and punctuation", in.ID, old.ID, old.RegSeq)
		}
		if err := st.batchFits(in, key); err != nil {
			return err
		}
		st.Sets[key] = &SetState{Set: in, Key: key, RegSeq: e.Seq, CurrentSeq: e.Seq, Recorded: e.Recorded,
			Results: map[int]*ResultState{}, History: []Change{}}
		st.Order = append(st.Order, key)
	case KindCorrectSet:
		if e.Set == nil {
			return errors.New("a correction carries no set")
		}
		in, err := checkSet(*e.Set, day)
		if err != nil {
			return err
		}
		s, err := st.liveSet(in.ID)
		if err != nil {
			return err
		}
		if e.Supersedes != s.CurrentSeq {
			return fmt.Errorf("set %s now stands at entry %d; a correction must supersede that entry, not %d", s.ID, s.CurrentSeq, e.Supersedes)
		}
		in.ID = s.ID // found by Key; an ID itself is never corrected (void and register again)
		if err := needReason(e.Reason); err != nil {
			return err
		}
		if in == s.Set {
			return errors.New("the correction changes nothing")
		}
		if err := st.batchFits(in, s.Key); err != nil {
			return err
		}
		for age, res := range s.Results {
			if res.Tested < in.Cast {
				return fmt.Errorf("the %d-day result was tested on %s, before the corrected casting date %s", age, res.Tested, in.Cast)
			}
		}
		s.History = append(s.History, Change{Seq: e.Seq, Recorded: e.Recorded, Reason: e.Reason, Was: describeSet(s.Set)})
		s.Set, s.CurrentSeq = in, e.Seq
	case KindResult, KindCorrectResult:
		if e.Result == nil {
			return errors.New("a result entry carries no result")
		}
		s, err := st.liveSet(e.Result.Set)
		if err != nil {
			return err
		}
		in, err := checkResult(*e.Result, s.Set, day)
		if err != nil {
			return err
		}
		in.Set = s.ID
		old := s.Results[in.Age]
		if e.Kind == KindResult {
			if old != nil {
				return fmt.Errorf("set %s already has a %d-day result (entry %d); correct that entry instead", s.ID, in.Age, old.Seq)
			}
			s.Results[in.Age] = &ResultState{Result: in, Seq: e.Seq, FirstSeq: e.Seq, History: []Change{}}
			return nil
		}
		if old == nil {
			return fmt.Errorf("set %s has no %d-day result to correct", s.ID, in.Age)
		}
		if e.Supersedes != old.Seq {
			return fmt.Errorf("the %d-day result of %s now stands at entry %d; a correction must supersede that entry, not %d", in.Age, s.ID, old.Seq, e.Supersedes)
		}
		if err := needReason(e.Reason); err != nil {
			return err
		}
		if sameResult(in, old.Result) {
			return errors.New("the correction changes nothing")
		}
		old.History = append(old.History, Change{Seq: e.Seq, Recorded: e.Recorded, Reason: e.Reason, Was: describeResult(old.Result)})
		old.Result, old.Seq = in, e.Seq
	case KindVoid:
		s, err := st.liveSet(e.VoidSet)
		if err != nil {
			return err
		}
		if err := needReason(e.Reason); err != nil {
			return err
		}
		s.Void = &Change{Seq: e.Seq, Recorded: e.Recorded, Reason: e.Reason}
	default:
		return fmt.Errorf("unknown entry kind %q", e.Kind)
	}
	return nil
}

func needReason(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("say why: a correction or void needs a reason")
	}
	return nil
}

func (st *State) liveSet(id string) (*SetState, error) {
	s, ok := st.Sets[Key(id)]
	if !ok {
		return nil, fmt.Errorf("no set %q is registered", id)
	}
	if s.Void != nil {
		return nil, fmt.Errorf("set %s was voided at entry %d: %s", s.ID, s.Void.Seq, s.Void.Reason)
	}
	return s, nil
}

// batchFits refuses a set whose grade, standard or mix differs from the rest
// of its batch: IS 456 16.5 assesses each grade separately, and 9.2.4.1(b)
// keeps a separate standard deviation for a changed mix.
func (st *State) batchFits(in Set, selfKey string) error {
	bk := Key(in.Batch)
	for _, k := range st.Order {
		o := st.Sets[k]
		if k == selfKey || o.Void != nil || Key(o.Batch) != bk {
			continue
		}
		if o.Standard != in.Standard || o.Grade != in.Grade || Key(o.Mix) != Key(in.Mix) {
			return fmt.Errorf("batch %q already holds set %s at %s, mix %q; a batch is one grade and one mix under one standard, so give this set its own batch",
				o.Batch, o.ID, GradeLabel(o.Standard, o.Grade), o.Mix)
		}
	}
	return nil
}

func clean(s string, max int, what string, required bool) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if required && s == "" {
		return "", fmt.Errorf("%s is empty", what)
	}
	if len([]rune(s)) > max {
		return "", fmt.Errorf("%s is longer than %d characters", what, max)
	}
	return s, nil
}

func checkSet(in Set, recordedOn Date) (Set, error) {
	var err error
	if in.ID, err = clean(in.ID, 40, "set ID", true); err != nil {
		return in, err
	}
	if Key(in.ID) == "" {
		return in, fmt.Errorf("set ID %q has no letters or digits", in.ID)
	}
	if in.Batch, err = clean(in.Batch, 80, "batch", true); err != nil {
		return in, err
	}
	if Key(in.Batch) == "" {
		return in, fmt.Errorf("batch %q has no letters or digits", in.Batch)
	}
	if in.Location, err = clean(in.Location, 120, "pour location", true); err != nil {
		return in, err
	}
	if in.Mix, err = clean(in.Mix, 60, "mix reference", false); err != nil {
		return in, err
	}
	if in.Note, err = clean(in.Note, 300, "note", false); err != nil {
		return in, err
	}
	if _, err = ParseStandard(string(in.Standard)); err != nil {
		return in, err
	}
	if in.Grade < 500 || in.Grade > 15000 {
		return in, fmt.Errorf("grade %s N/mm2 is outside 5 to 150", Hundredths(in.Grade))
	}
	want := "cube"
	if in.Standard == ACI318 {
		want = "cylinder"
	}
	if in.Shape != want {
		return in, fmt.Errorf("%s is judged on %ss, not %q", in.Standard.Label(), want, in.Shape)
	}
	if in.Size != 100 && in.Size != 150 {
		return in, fmt.Errorf("specimen size %d mm is not 100 or 150 mm", in.Size)
	}
	if _, err = ParseDate(string(in.Cast), "casting date"); err != nil {
		return in, err
	}
	if in.Cast > recordedOn {
		return in, fmt.Errorf("casting date %s is in the future", in.Cast)
	}
	return in, nil
}

func checkResult(in Result, s Set, recordedOn Date) (Result, error) {
	var err error
	if in.Age != 7 && in.Age != 28 {
		return in, fmt.Errorf("test age %d is not 7 or 28 days", in.Age)
	}
	if _, err = ParseDate(string(in.Tested), "test date"); err != nil {
		return in, err
	}
	if in.Tested < s.Cast {
		return in, fmt.Errorf("test date %s is before the casting date %s", in.Tested, s.Cast)
	}
	if in.Tested > recordedOn {
		return in, fmt.Errorf("test date %s is in the future", in.Tested)
	}
	if len(in.Loads) < 1 || len(in.Loads) > 12 {
		return in, fmt.Errorf("give between 1 and 12 specimen loads, not %d", len(in.Loads))
	}
	for i, l := range in.Loads {
		if l < 1000 || l > 10_000_000 {
			return in, fmt.Errorf("specimen %d load %s kN is outside 1 to 10,000 kN", i+1, KN(l))
		}
	}
	if in.By, err = clean(in.By, 80, "tested by", true); err != nil {
		return in, err
	}
	if in.Note, err = clean(in.Note, 300, "note", false); err != nil {
		return in, err
	}
	return in, nil
}

func sameResult(a, b Result) bool {
	if a.Age != b.Age || a.Tested != b.Tested || a.By != b.By || a.Note != b.Note || len(a.Loads) != len(b.Loads) {
		return false
	}
	for i := range a.Loads {
		if a.Loads[i] != b.Loads[i] {
			return false
		}
	}
	return true
}

func describeSet(s Set) string {
	return fmt.Sprintf("batch %s · %s · %s · mix %q · cast %s · %s %d mm", s.Batch, s.Location, GradeLabel(s.Standard, s.Grade), s.Mix, s.Cast, s.Shape, s.Size)
}

func describeResult(r Result) string {
	loads := make([]string, len(r.Loads))
	for i, l := range r.Loads {
		loads[i] = KN(l)
	}
	return fmt.Sprintf("tested %s by %s · loads %s kN", r.Tested, r.By, strings.Join(loads, ", "))
}

// Append validates an entry against the register as it stands, chains it,
// and adds it. Nothing is added if any check fails.
func (r *Register) Append(e Entry, now time.Time) (Entry, error) {
	if b := Verify(r.Entries); b != nil {
		return Entry{}, fmt.Errorf("the register's chain is broken at entry %d (%s): restore your backup before recording anything", b.Seq, b.Reason)
	}
	st, err := r.Replay()
	if err != nil {
		return Entry{}, err
	}
	e.V = EntryVersion
	e.Seq = len(r.Entries) + 1
	e.Recorded = now.UTC().Truncate(time.Second)
	e.Prev = ""
	if n := len(r.Entries); n > 0 {
		e.Prev = r.Entries[n-1].Hash
	}
	st.strictDay = localDay(e.Recorded)
	if err := st.apply(e); err != nil {
		return Entry{}, err
	}
	// Store the cleaned payload, not the raw one, so replay sees what was checked.
	switch e.Kind {
	case KindSet, KindCorrectSet:
		s := st.Sets[Key(e.Set.ID)].Set
		e.Set = &s
	case KindResult, KindCorrectResult:
		set := st.Sets[Key(e.Result.Set)]
		res := set.Results[e.Result.Age].Result
		e.Result = &res
	case KindVoid:
		e.VoidSet = st.Sets[Key(e.VoidSet)].ID
	}
	e.Reason = strings.TrimSpace(e.Reason)
	if e.Hash, err = ComputeHash(e); err != nil {
		return Entry{}, err
	}
	r.Entries = append(r.Entries, e)
	return e, nil
}

// SortedSets is every set in casting order; sets cast on the same day keep
// the order they were registered in. A set recorded late lands where its
// casting date puts it, not at the end.
func (st *State) SortedSets() []*SetState {
	out := make([]*SetState, 0, len(st.Order))
	for _, k := range st.Order {
		out = append(out, st.Sets[k])
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Cast != out[j].Cast {
			return out[i].Cast < out[j].Cast
		}
		return out[i].RegSeq < out[j].RegSeq
	})
	return out
}
