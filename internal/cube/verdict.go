package cube

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Verdict statuses. There is no "complies": the tool does arithmetic on the
// figures the engineer has set, and says so.
const (
	VerdictMeets     = "meets"
	VerdictFails     = "fails"
	VerdictNotJudged = "not-judged"
)

// GroupView is one group of consecutive 28-day results and its mean test.
type GroupView struct {
	Sets     []string `json:"sets"`
	Results  []int64  `json:"results"`
	Mean     int64    `json:"mean"` // rounded for display; the test uses the exact sum
	Floor    int64    `json:"floor"`
	SDTerm   int64    `json:"sdTerm"`
	SD       int64    `json:"sd"`
	SDBasis  string   `json:"sdBasis"`
	Required int64    `json:"required"`
	Judged   bool     `json:"judged"`
	Pass     bool     `json:"pass"`
}

// SmallLotView is the check for a pour too small to give a full group.
type SmallLotView struct {
	Count    int      `json:"count"`
	Mean     int64    `json:"mean"`
	Required int64    `json:"required"`
	IndivMin int64    `json:"indivMin"`
	Low      []string `json:"low"`
	Pass     bool     `json:"pass"`
}

// Verdict is the acceptance outcome for one batch.
type Verdict struct {
	Status      string        `json:"status"`
	Headline    string        `json:"headline"`
	Rule        string        `json:"rule"`
	Unconfirmed bool          `json:"unconfirmed"`
	IndivMin    string        `json:"indivMin"`
	Failures    []string      `json:"failures"`
	Open        []string      `json:"open"`
	Notes       []string      `json:"notes"`
	Groups      []GroupView   `json:"groups"`
	SmallLot    *SmallLotView `json:"smallLot,omitempty"`
	Judged      int           `json:"judged"` // valid 28-day results that entered the verdict
}

// Batch is a batch of sets with its verdict.
type Batch struct {
	Key       string     `json:"key"`
	Name      string     `json:"name"`
	Spellings []string   `json:"spellings"`
	Standard  Standard   `json:"standard"`
	Grade     string     `json:"grade"`
	Fck       int64      `json:"fck"`
	Mix       string     `json:"mix"`
	Sets      []SetView  `json:"sets"`
	Rules     RulesState `json:"rules"`
	Verdict   Verdict    `json:"verdict"`
}

// BatchKeys lists batches by the first registration in each.
func (st *State) BatchKeys() []string {
	seen := map[string]bool{}
	var out []string
	for _, k := range st.Order {
		bk := Key(st.Sets[k].Batch)
		if !seen[bk] {
			seen[bk] = true
			out = append(out, bk)
		}
	}
	return out
}

type judged struct {
	id   string
	mean int64
	pos  int // position in its series, for the SD available at that point
}

// Judge works out one batch as of today. A batch whose sets were all voided,
// or which is unknown, is reported as not judged, never as passing.
func (st *State) Judge(key string, today Date) (Batch, bool) {
	var b Batch
	b.Key = key
	b.Spellings = []string{}
	b.Sets = []SetView{}
	for _, s := range st.SortedSets() {
		if Key(s.Batch) != key {
			continue
		}
		b.Sets = append(b.Sets, st.View(s, today))
		if !contains(b.Spellings, s.Batch) {
			b.Spellings = append(b.Spellings, s.Batch)
		}
	}
	if len(b.Sets) == 0 {
		return b, false
	}
	first := b.Sets[0].SetState
	for _, sv := range b.Sets { // the batch's grade is that of its live sets
		if sv.Void == nil {
			first = sv.SetState
			break
		}
	}
	b.Name, b.Standard, b.Fck, b.Mix = first.Batch, first.Standard, first.Grade, first.Mix
	b.Grade = GradeLabel(b.Standard, b.Fck)
	b.Rules = st.RulesFor(b.Standard)
	b.Verdict = st.verdict(b, today)
	return b, true
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (st *State) verdict(b Batch, today Date) Verdict {
	rules := b.Rules.Rules
	fck := b.Fck
	v := Verdict{Failures: []string{}, Open: []string{}, Notes: []string{}, Groups: []GroupView{}, Unconfirmed: rules.Confirmed == nil}
	if len(b.Spellings) > 1 {
		v.Notes = append(v.Notes, fmt.Sprintf("the batch name was typed as %s; these are treated as one batch", quoteList(b.Spellings)))
	}

	band, ok := rules.BandFor(fck)
	if !ok {
		v.Status = VerdictNotJudged
		v.Open = append(v.Open, fmt.Sprintf("the acceptance table in force has no row for %s, so this batch cannot be judged", b.Grade))
		v.Headline = headline(v, b)
		return v
	}
	v.Rule = ruleText(rules, band, fck)
	v.IndivMin = hundredthsOf100(band.IndivMinTimes100(fck))

	// The SD population for this grade and mix, in casting order.
	var series []Point
	for _, s := range st.AllSeries(today) {
		if s.Key == SeriesKey(Set{Standard: b.Standard, Grade: fck, Mix: b.Mix}) {
			series = s.Points
		}
	}
	pos := func(id string) int {
		for i, p := range series {
			if p.SetID == id {
				return i
			}
		}
		return -1
	}

	var results []judged
	for _, sv := range b.Sets {
		if sv.Void != nil {
			v.Notes = append(v.Notes, fmt.Sprintf("set %s was voided at entry %d (%s) and is left out", sv.ID, sv.Void.Seq, sv.Void.Reason))
			continue
		}
		t := sv.Tests[1]
		switch t.Status {
		case StatusMissed:
			v.Open = append(v.Open, fmt.Sprintf("set %s: the 28-day test was not recorded and its window closed on %s; the 28-day result alone decides acceptance, so refer this to the engineer (for example core tests, IS 456 17.4)", sv.ID, t.Closes))
			continue
		case StatusDue:
			v.Open = append(v.Open, fmt.Sprintf("set %s: the 28-day test is due on %s and not yet recorded", sv.ID, t.Due))
			continue
		case StatusUpcoming:
			v.Open = append(v.Open, fmt.Sprintf("set %s: the 28-day test falls due on %s", sv.ID, t.Due))
			continue
		}
		r := t.Result
		for _, w := range r.Warnings {
			v.Notes = append(v.Notes, fmt.Sprintf("set %s: %s", sv.ID, w))
		}
		if !r.Valid {
			v.Open = append(v.Open, fmt.Sprintf("set %s: the 28-day result is not judged: %s", sv.ID, strings.Join(r.Problems, "; ")))
			continue
		}
		results = append(results, judged{id: sv.ID, mean: r.Mean, pos: pos(sv.ID)})
		if r.Mean*100 < band.IndivMinTimes100(fck) {
			v.Failures = append(v.Failures, fmt.Sprintf("set %s: %s N/mm2 is below the individual minimum of %s", sv.ID, Hundredths(r.Mean), v.IndivMin))
		}
	}
	v.Judged = len(results)

	k := rules.GroupSize
	if len(results) >= k {
		step := k
		if rules.Rolling {
			step = 1
		}
		i := 0
		for ; i+k <= len(results); i += step {
			g := st.group(results[i:i+k], series, rules, band, fck)
			v.Groups = append(v.Groups, g)
			if !g.Judged {
				v.Open = append(v.Open, fmt.Sprintf("group %s: %s", strings.Join(g.Sets, ", "), g.SDBasis))
			} else if !g.Pass {
				v.Failures = append(v.Failures, fmt.Sprintf("group %s: mean %s N/mm2 is below the required %s", strings.Join(g.Sets, ", "), Hundredths(g.Mean), Hundredths(g.Required)))
			}
		}
		if !rules.Rolling && len(results)%k != 0 {
			var left []string
			for _, r := range results[len(results)-len(results)%k:] {
				left = append(left, r.id)
			}
			v.Open = append(v.Open, fmt.Sprintf("%s not yet in a complete group of %d: their mean is judged once the group fills (each is still checked on its own)", strings.Join(left, ", "), k))
		}
	} else {
		v.Open = append(v.Open, fmt.Sprintf("%d valid 28-day result(s): the mean of %d consecutive results cannot be judged yet", len(results), k))
		if rules.SmallLot != nil && len(results) > 0 {
			v.SmallLot = smallLot(results, rules.SmallLot, fck)
		}
	}

	switch {
	case len(v.Failures) > 0:
		v.Status = VerdictFails
	case len(v.Open) > 0:
		v.Status = VerdictNotJudged
	default:
		v.Status = VerdictMeets
	}
	v.Headline = headline(v, b)
	return v
}

func (st *State) group(rs []judged, series []Point, rules Rules, band Band, fck int64) GroupView {
	g := GroupView{Floor: fck + band.MeanMargin}
	var sum int64
	last := -1
	for _, r := range rs {
		g.Sets = append(g.Sets, r.id)
		g.Results = append(g.Results, r.mean)
		sum += r.mean
		if r.pos > last {
			last = r.pos
		}
	}
	g.Mean = roundDiv(sum, int64(len(rs)))
	g.Required = g.Floor
	g.Judged = true
	if band.SDFactor > 0 {
		var vals []int64
		for _, p := range series[:last+1] {
			vals = append(vals, p.Result)
		}
		if len(vals) >= rules.EstablishedN {
			g.SD = int64(SD(vals) + 0.5)
			g.SDTerm = SDTermCalculated(vals, band.SDFactor, rules.SDRound)
			g.SDBasis = fmt.Sprintf("SD calculated from the %d results of this grade and mix cast up to this group", len(vals))
		} else if sd, ok := rules.AssumedSDFor(fck); ok {
			g.SD = sd
			g.SDTerm = SDTermAssumed(sd, band.SDFactor, rules.SDRound)
			g.SDBasis = fmt.Sprintf("assumed SD %s from your settings: only %d of the %d results needed to establish one", Hundredths(sd), len(vals), rules.EstablishedN)
		} else {
			g.Judged = false
			g.SDBasis = fmt.Sprintf("no assumed SD is set for this grade and only %d of the %d results needed to establish one are in, so the mean cannot be judged", len(vals), rules.EstablishedN)
			return g
		}
		if fck+g.SDTerm > g.Required {
			g.Required = fck + g.SDTerm
		}
	}
	g.Pass = sum >= g.Required*int64(len(rs))
	return g
}

func smallLot(rs []judged, rule *SmallLot, fck int64) *SmallLotView {
	out := &SmallLotView{Count: len(rs), Required: fck + rule.MeanMargin, IndivMin: fck - rule.IndivMargin, Low: []string{}}
	var sum int64
	for _, r := range rs {
		sum += r.mean
		if r.mean < out.IndivMin {
			out.Low = append(out.Low, r.id)
		}
	}
	out.Mean = roundDiv(sum, int64(len(rs)))
	out.Pass = sum >= out.Required*int64(len(rs)) && len(out.Low) == 0
	return out
}

func hundredthsOf100(times100 int64) string {
	if times100%100 == 0 {
		return Hundredths(times100 / 100)
	}
	return fmt.Sprintf("%s (exactly %d.%04d)", Hundredths(times100/100), times100/10000, times100%10000)
}

func ruleText(r Rules, b Band, fck int64) string {
	var parts []string
	if b.IndivPct > 0 {
		parts = append(parts, fmt.Sprintf("each 28-day result at least %d %% of the grade", 100-b.IndivPct))
	} else {
		parts = append(parts, fmt.Sprintf("each 28-day result at least grade - %s N/mm2", Hundredths(b.IndivMargin)))
	}
	grouping := fmt.Sprintf("each group of %d non-overlapping consecutive results", r.GroupSize)
	if r.Rolling {
		grouping = fmt.Sprintf("every run of %d consecutive results", r.GroupSize)
	}
	mean := fmt.Sprintf("the mean of %s at least grade + %s", grouping, Hundredths(b.MeanMargin))
	if b.SDFactor > 0 {
		mean += fmt.Sprintf(" or grade + %d.%03d x SD rounded to the nearest %s, whichever is greater", b.SDFactor/1000, b.SDFactor%1000, Hundredths(r.SDRound))
	}
	parts = append(parts, mean)
	return strings.Join(parts, "; ")
}

func headline(v Verdict, b Batch) string {
	prefix := ""
	if v.Unconfirmed {
		prefix = "DRAFT (acceptance figures not confirmed by an engineer). "
	}
	switch v.Status {
	case VerdictFails:
		return prefix + fmt.Sprintf("%s does not meet the acceptance figures in force: %d failure(s). Refer to the engineer; IS 456 16.4 calls for the structural adequacy of the parts affected to be investigated.", b.Name, len(v.Failures))
	case VerdictMeets:
		return prefix + fmt.Sprintf("%s meets the acceptance figures in force on %d valid 28-day result(s) in %d group(s). This is arithmetic on the figures entered, not a certificate.", b.Name, v.Judged, len(v.Groups))
	}
	return prefix + fmt.Sprintf("%s is not yet judged: %d item(s) open.", b.Name, len(v.Open))
}

func quoteList(xs []string) string {
	q := make([]string, len(xs))
	for i, x := range xs {
		q[i] = fmt.Sprintf("%q", x)
	}
	return strings.Join(q, ", ")
}

// Batches judges every batch, worst first.
func (st *State) Batches(today Date) []Batch {
	out := []Batch{}
	for _, k := range st.BatchKeys() {
		if b, ok := st.Judge(k, today); ok {
			out = append(out, b)
		}
	}
	rank := map[string]int{VerdictFails: 0, VerdictNotJudged: 1, VerdictMeets: 2}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i].Verdict.Status] < rank[out[j].Verdict.Status] })
	return out
}

// Chain is the register's integrity as the report states it.
type Chain struct {
	Entries int    `json:"entries"`
	Head    string `json:"head"`
	Break   *Break `json:"break,omitempty"`
}

// ChainOf verifies the register.
func ChainOf(r *Register) Chain {
	c := Chain{Entries: len(r.Entries), Break: Verify(r.Entries)}
	if n := len(r.Entries); n > 0 {
		c.Head = r.Entries[n-1].Hash
	}
	return c
}

// Report is the printable record for one batch. Its fingerprint is SHA-256
// over everything else in it, so a printed copy can be compared with a fresh
// one: same register, same rules, same day give the same fingerprint.
type Report struct {
	Batch       Batch  `json:"batch"`
	Chain       Chain  `json:"chain"`
	AsOf        Date   `json:"asOf"`
	Generated   string `json:"generated"`
	Fingerprint string `json:"fingerprint"`
}

// NewReport builds and fingerprints a report.
func NewReport(b Batch, c Chain, today Date, now time.Time) Report {
	r := Report{Batch: b, Chain: c, AsOf: today}
	raw, _ := json.Marshal(r)
	sum := sha256.Sum256(raw)
	r.Fingerprint = hex.EncodeToString(sum[:])[:16]
	r.Generated = now.Local().Format("2006-01-02 15:04")
	return r
}
