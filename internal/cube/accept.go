package cube

import (
	"fmt"
	"sort"
	"strings"
)

// Ages the tool schedules. Only the 28-day result is judged (IS 456 15.1:
// "the 28 days compressive strength ... shall alone be the criterion"; ACI
// 318 tests at 28 days unless another age is designated). The 7-day result
// is shown as a guide and never enters a verdict.
var Ages = []int{7, 28}

// Test statuses for one age of one set.
const (
	StatusUpcoming = "upcoming" // before the window opens
	StatusDue      = "due"      // inside the window, not yet tested
	StatusMissed   = "missed"   // the window closed with no test
	StatusTested   = "tested"
)

// ResultView is one recorded test, worked out.
type ResultView struct {
	Seq        int      `json:"seq"`
	Tested     Date     `json:"tested"`
	By         string   `json:"by"`
	Note       string   `json:"note,omitempty"`
	ActualAge  int      `json:"actualAge"`
	InWindow   bool     `json:"inWindow"`
	Loads      []string `json:"loads"`     // kN, as typed back into a form
	Strengths  []int64  `json:"strengths"` // per specimen, hundredths
	Mean       int64    `json:"mean"`      // the sample's result, hundredths
	DevPct     float64  `json:"devPct"`
	Valid      bool     `json:"valid"`
	Problems   []string `json:"problems"` // why it cannot be judged
	Warnings   []string `json:"warnings"` // judged, but look again
	History    []Change `json:"history"`
	Superseded bool     `json:"superseded"` // true when a correction replaced the first entry
}

// AgeView is one scheduled test of one set.
type AgeView struct {
	Age      int         `json:"age"`
	Due      Date        `json:"due"`
	Opens    Date        `json:"opens"`
	Closes   Date        `json:"closes"`
	Status   string      `json:"status"`
	DaysLeft int         `json:"daysLeft"` // to the due date; negative when past
	Result   *ResultView `json:"result,omitempty"`
}

// SetView is a set as the screens and the report show it.
type SetView struct {
	SetState
	Label string    `json:"gradeLabel"`
	Tests []AgeView `json:"tests"`
}

// View works out every scheduled test of a set as of today.
func (st *State) View(s *SetState, today Date) SetView {
	rules := st.RulesFor(s.Standard).Rules
	v := SetView{SetState: *s, Label: GradeLabel(s.Standard, s.Grade)}
	if v.History == nil {
		v.History = []Change{}
	}
	for _, age := range Ages {
		due := s.Cast.AddDays(age)
		a := AgeView{Age: age, Due: due, Opens: due.AddDays(-rules.AgeEarly), Closes: due.AddDays(rules.AgeLate), DaysLeft: today.DaysTo(due)}
		if res, ok := s.Results[age]; ok {
			a.Status = StatusTested
			rv := st.resultView(s, res, rules)
			a.Result = &rv
		} else {
			switch {
			case today < a.Opens:
				a.Status = StatusUpcoming
			case today <= a.Closes:
				a.Status = StatusDue
			default:
				a.Status = StatusMissed
			}
		}
		v.Tests = append(v.Tests, a)
	}
	// A 7-day result above the 28-day one on the same set is a sign of a
	// mix-up of cubes or of entries.
	if r7, r28 := v.Tests[0].Result, v.Tests[1].Result; r7 != nil && r28 != nil && r7.Mean > r28.Mean {
		r28.Warnings = append(r28.Warnings, fmt.Sprintf("the 7-day result (%s) is higher than the 28-day result: check the cubes were not swapped", Hundredths(r7.Mean)))
	}
	return v
}

func (st *State) resultView(s *SetState, res *ResultState, rules Rules) ResultView {
	r := res.Result
	rv := ResultView{Seq: res.Seq, Tested: r.Tested, By: r.By, Note: r.Note, ActualAge: s.Cast.DaysTo(r.Tested),
		History: res.History, Superseded: len(res.History) > 0, Problems: []string{}, Warnings: []string{}}
	if rv.History == nil {
		rv.History = []Change{}
	}
	var total int64
	for _, l := range r.Loads {
		rv.Loads = append(rv.Loads, KN(l))
		rv.Strengths = append(rv.Strengths, Strength(l, 1, s.Shape, s.Size))
		total += l
	}
	rv.Mean = Strength(total, len(r.Loads), s.Shape, s.Size)
	rv.DevPct = MaxDeviationPct(r.Loads)
	rv.InWindow = rv.ActualAge >= r.Age-rules.AgeEarly && rv.ActualAge <= r.Age+rules.AgeLate
	if !rv.InWindow {
		rv.Problems = append(rv.Problems, fmt.Sprintf("tested at %d days, outside the %d-day window you set (%d early, %d late): a late test overstates strength, so it is not judged", rv.ActualAge, r.Age, rules.AgeEarly, rules.AgeLate))
	}
	need := rules.MinSpecimens
	if s.Size < rules.SmallUnder {
		need = rules.MinSmall
	}
	if len(r.Loads) < need {
		rv.Problems = append(rv.Problems, fmt.Sprintf("%d specimen(s) crushed; a sample needs at least %d", len(r.Loads), need))
	}
	if bad := OutsideVariation(r.Loads, rules.VariationPct); len(bad) > 0 {
		names := make([]string, len(bad))
		for i, b := range bad {
			names[i] = fmt.Sprintf("specimen %d", b+1)
		}
		rv.Problems = append(rv.Problems, fmt.Sprintf("%s more than %d %% from the sample mean: the sample is invalid (IS 456 15.4)", strings.Join(names, ", "), rules.VariationPct))
	}
	rv.Valid = len(rv.Problems) == 0
	if r.Age == 28 {
		// A result far from the grade is usually the wrong cube size or a
		// load read in tonnes, not real concrete.
		if rv.Mean*2 < s.Grade {
			rv.Warnings = append(rv.Warnings, fmt.Sprintf("%s N/mm2 is under half the grade: check the specimen size (%d mm) and that loads were typed in kN, not tonnes", Hundredths(rv.Mean), s.Size))
		}
		if rv.Mean > s.Grade*3 {
			rv.Warnings = append(rv.Warnings, fmt.Sprintf("%s N/mm2 is over three times the grade: check the specimen size (%d mm) and the load units", Hundredths(rv.Mean), s.Size))
		}
	}
	return rv
}

// BoardRow is one test that is not yet done.
type BoardRow struct {
	SetID    string `json:"setId"`
	Batch    string `json:"batch"`
	Location string `json:"location"`
	Grade    string `json:"grade"`
	Cast     Date   `json:"cast"`
	AgeView
}

// Board lists every untested 7- and 28-day test of every live set: missed
// first, then due, then upcoming by date. A test is never off the board until
// a result is recorded or the set is voided.
func (st *State) Board(today Date) []BoardRow {
	out := []BoardRow{}
	for _, s := range st.SortedSets() {
		if s.Void != nil {
			continue
		}
		v := st.View(s, today)
		for _, t := range v.Tests {
			if t.Status == StatusTested {
				continue
			}
			out = append(out, BoardRow{SetID: s.ID, Batch: s.Batch, Location: s.Location, Grade: v.Label, Cast: s.Cast, AgeView: t})
		}
	}
	rank := map[string]int{StatusMissed: 0, StatusDue: 1, StatusUpcoming: 2}
	sort.SliceStable(out, func(i, j int) bool {
		if rank[out[i].Status] != rank[out[j].Status] {
			return rank[out[i].Status] < rank[out[j].Status]
		}
		return out[i].Due < out[j].Due
	})
	return out
}

// SeriesKey groups results whose standard deviation is one population: one
// standard, one grade, one mix (IS 456 9.2.4.1(b) and (c)).
func SeriesKey(s Set) string {
	return fmt.Sprintf("%s|%d|%s", s.Standard, s.Grade, Key(s.Mix))
}

// Point is one judged 28-day result in a series, with the running figures
// after it.
type Point struct {
	SetID   string  `json:"setId"`
	Batch   string  `json:"batch"`
	Cast    Date    `json:"cast"`
	Result  int64   `json:"result"`
	N       int     `json:"n"`
	RunMean float64 `json:"runMean"`
	RunSD   float64 `json:"runSD"` // 0 until there are two results
	regSeq  int
}

// Series is the strength trend of one grade and mix.
type Series struct {
	Key      string   `json:"key"`
	Standard Standard `json:"standard"`
	Grade    string   `json:"grade"`
	Mix      string   `json:"mix"`
	Points   []Point  `json:"points"`
}

// AllSeries is the running mean and SD of every grade and mix, over valid
// 28-day results inside their age window, in casting order.
func (st *State) AllSeries(today Date) []Series {
	byKey := map[string]*Series{}
	var keys []string
	for _, s := range st.SortedSets() {
		if s.Void != nil {
			continue
		}
		r := st.View(s, today).Tests[1].Result
		if r == nil || !r.Valid {
			continue
		}
		k := SeriesKey(s.Set)
		if byKey[k] == nil {
			byKey[k] = &Series{Key: k, Standard: s.Standard, Grade: GradeLabel(s.Standard, s.Grade), Mix: s.Mix, Points: []Point{}}
			keys = append(keys, k)
		}
		ser := byKey[k]
		ser.Points = append(ser.Points, Point{SetID: s.ID, Batch: s.Batch, Cast: s.Cast, Result: r.Mean, regSeq: s.RegSeq})
		vals := make([]int64, len(ser.Points))
		for i, p := range ser.Points {
			vals[i] = p.Result
		}
		last := &ser.Points[len(ser.Points)-1]
		last.N, last.RunMean, last.RunSD = len(vals), Mean(vals)/100, SD(vals)/100
	}
	out := make([]Series, 0, len(keys))
	for _, k := range keys {
		out = append(out, *byKey[k])
	}
	return out
}
