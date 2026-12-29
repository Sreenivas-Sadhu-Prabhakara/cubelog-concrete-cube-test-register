package cube

import (
	"strings"
	"testing"
)

// fourSets registers the worked example: M25, four sets cast 1-4 Nov 2026,
// all tested at exactly 28 days. Set C's loads are given by the caller.
//
//	A 680 700 720 kN -> 2,100,000 / 67,500 = 31.11
//	B 650 660 670    -> 1,980,000 / 67,500 = 29.33
//	C (caller)
//	D 700 720 740    -> 2,160,000 / 67,500 = 32.00
func fourSets(t *testing.T, c []int64) *Register {
	t.Helper()
	r := New()
	loads := map[string][]int64{"A": kn(680, 700, 720), "B": kn(650, 660, 670), "C": c, "D": kn(700, 720, 740)}
	for i, id := range []string{"A", "B", "C", "D"} {
		cast := Date("2026-11-01").AddDays(i)
		addSet(t, r, cubeSet(id, "Slab L3", 2500, cast))
		addResult(t, r, id, 28, cast.AddDays(28), loads[id])
	}
	return r
}

func judge(t *testing.T, r *Register) Batch {
	t.Helper()
	b, ok := state(t, r).Judge("slabl3", today)
	if !ok {
		t.Fatal("no batch")
	}
	return b
}

func TestWorkedExampleMeetsAsDraft(t *testing.T) {
	// C 600 610 620 -> 27.11. Mean (31.11 + 29.33 + 27.11 + 32.00) / 4 = 29.8875.
	// Assumed SD for M25 is 4.0; 0.825 x 4.0 = 3.3 -> 3.5. Required max(28.0, 28.5) = 28.5.
	b := judge(t, fourSets(t, kn(600, 610, 620)))
	v := b.Verdict
	if v.Status != VerdictMeets || len(v.Groups) != 1 {
		t.Fatalf("verdict %+v", v)
	}
	g := v.Groups[0]
	if g.Mean != 2989 || g.SDTerm != 350 || g.Required != 2850 || !g.Pass {
		t.Errorf("group %+v", g)
	}
	if !v.Unconfirmed || !strings.HasPrefix(v.Headline, "DRAFT") {
		t.Errorf("unconfirmed figures did not stamp DRAFT: %s", v.Headline)
	}
	if v.IndivMin != "22.00" {
		t.Errorf("individual minimum %s", v.IndivMin)
	}
}

func TestAmendmentMarginDecidesTheVerdict(t *testing.T) {
	// C 510 520 530 -> 23.11; mean 115.55 / 4 = 28.8875. It meets the
	// reported Amendment 3 margin (fck + 3, and 28.5 from the SD term) but
	// not Amendment 1's fck + 4 = 29. Which one is in force is the
	// engineer's call; the tool must follow the figure set, not a guess.
	r := fourSets(t, kn(510, 520, 530))
	if b := judge(t, r); b.Verdict.Status != VerdictMeets {
		t.Fatalf("with +3: %+v", b.Verdict)
	}
	amd1 := DefaultRules(IS456)
	amd1.Bands[1].MeanMargin, amd1.Bands[1].IndivMargin = 400, 400
	amd1.Confirmed = &Confirmation{By: "R. Iyer", On: "2026-12-29", Reference: "BIS copy, Amd 1"}
	mustAppend(t, r, Entry{Kind: KindRules, Rules: &amd1})
	b := judge(t, r)
	if b.Verdict.Status != VerdictFails || b.Verdict.Groups[0].Required != 2900 {
		t.Fatalf("with +4: %+v", b.Verdict)
	}
	if b.Verdict.Unconfirmed || strings.HasPrefix(b.Verdict.Headline, "DRAFT") {
		t.Error("confirmed figures still read DRAFT")
	}
	if b.Rules.Seq != 9 {
		t.Errorf("the report does not name the rules entry: %d", b.Rules.Seq)
	}
}

func TestExactTieOnTheMeanPasses(t *testing.T) {
	// C 520 530 540 -> 23.56; sum 31.11 + 29.33 + 23.56 + 32.00 = 116.00, mean 29.00
	// exactly. Against fck + 4 = 29.00 it passes: ">=" with no float drift.
	r := fourSets(t, kn(520, 530, 540))
	amd1 := DefaultRules(IS456)
	amd1.Bands[1].MeanMargin = 400
	mustAppend(t, r, Entry{Kind: KindRules, Rules: &amd1})
	g := judge(t, r).Verdict.Groups[0]
	if g.Required != 2900 || !g.Pass {
		t.Errorf("exact tie: %+v", g)
	}
}

func TestIndividualBelowMinimumFailsEvenIfMeanPasses(t *testing.T) {
	// C 470 470 470 -> 20.89 < 22.00.
	b := judge(t, fourSets(t, kn(470, 470, 470)))
	if b.Verdict.Status != VerdictFails || !strings.Contains(b.Verdict.Failures[0], "set C") {
		t.Errorf("%+v", b.Verdict)
	}
}

func TestOnlyTwentyEightDayInWindowValidResultsCount(t *testing.T) {
	r := New()
	for i, id := range []string{"A", "B", "C", "D"} {
		cast := Date("2026-11-01").AddDays(i)
		addSet(t, r, cubeSet(id, "Slab L3", 2500, cast))
		addResult(t, r, id, 7, cast.AddDays(7), kn(500, 500, 500))
	}
	// Only 7-day results: nothing is judged, and certainly nothing "meets".
	if v := judge(t, r).Verdict; v.Status == VerdictMeets || v.Judged != 0 {
		t.Fatalf("7-day results entered the verdict: %+v", v)
	}
	addResult(t, r, "A", 28, "2026-11-29", kn(700, 700, 700))
	addResult(t, r, "B", 28, "2026-12-03", kn(800, 800, 800)) // 31 days: late, overstated
	addResult(t, r, "C", 28, "2026-12-01", kn(600, 700, 800)) // 600 and 800 are 14.3 % off: valid
	addResult(t, r, "D", 28, "2026-12-02", kn(500, 700, 800)) // 500 is 25 % off: invalid
	v := judge(t, r).Verdict
	if v.Judged != 2 || v.Status != VerdictNotJudged {
		t.Fatalf("judged %d, status %s, open %v", v.Judged, v.Status, v.Open)
	}
	open := strings.Join(v.Open, " | ")
	if !strings.Contains(open, "set B") || !strings.Contains(open, "31 days") || !strings.Contains(open, "set D") || !strings.Contains(open, "invalid") {
		t.Errorf("the excluded results are not named: %s", open)
	}
}

func TestPendingAndMissedTestsAreNeverAllClear(t *testing.T) {
	r := New()
	addSet(t, r, cubeSet("A", "Slab L3", 2500, "2026-11-20")) // 28 days: 18 Dec, missed by 29 Dec
	addSet(t, r, cubeSet("B", "Slab L3", 2500, "2026-12-22")) // 7 days: due 29 Dec, today
	addSet(t, r, cubeSet("C", "Slab L3", 2500, "2026-12-28")) // upcoming
	st := state(t, r)
	board := st.Board(today)
	if len(board) != 6 {
		t.Fatalf("board rows %d", len(board))
	}
	if board[0].Status != StatusMissed || board[0].SetID != "A" {
		t.Errorf("missed tests are not first: %+v", board[0])
	}
	var due *BoardRow
	for i := range board {
		if board[i].SetID == "B" && board[i].Age == 7 {
			due = &board[i]
		}
	}
	if due == nil || due.Status != StatusDue || due.DaysLeft != 0 {
		t.Errorf("today's 7-day test: %+v", due)
	}
	b, _ := st.Judge("slabl3", today)
	if b.Verdict.Status != VerdictNotJudged || !strings.Contains(strings.Join(b.Verdict.Open, " "), "window closed") {
		t.Errorf("%+v", b.Verdict)
	}
	if _, ok := st.Judge("nosuchbatch", today); ok {
		t.Error("an unknown batch was judged")
	}
}

func TestLateRecordedSetLandsInCastingOrder(t *testing.T) {
	// Five results under non-overlapping groups of four: which four make the
	// group depends on casting order, not on the order they were typed in.
	build := func(order []string) Batch {
		r := New()
		cast := map[string]Date{"A": "2026-11-01", "B": "2026-11-02", "C": "2026-11-03", "D": "2026-11-04", "E": "2026-11-05"}
		loads := map[string][]int64{"A": kn(470, 480, 490), "B": kn(700, 700, 700), "C": kn(700, 700, 700), "D": kn(700, 700, 700), "E": kn(900, 900, 900)}
		for _, id := range order {
			addSet(t, r, cubeSet(id, "Slab L3", 2500, cast[id]))
			addResult(t, r, id, 28, cast[id].AddDays(28), loads[id])
		}
		return judge(t, r)
	}
	inOrder := build([]string{"A", "B", "C", "D", "E"})
	late := build([]string{"B", "C", "D", "E", "A"})
	if strings.Join(inOrder.Verdict.Groups[0].Sets, "") != "ABCD" || strings.Join(late.Verdict.Groups[0].Sets, "") != "ABCD" {
		t.Errorf("groups %v vs %v", inOrder.Verdict.Groups[0].Sets, late.Verdict.Groups[0].Sets)
	}
	if inOrder.Verdict.Groups[0].Mean != late.Verdict.Groups[0].Mean || inOrder.Verdict.Status != late.Verdict.Status {
		t.Error("recording order changed the verdict")
	}
	if !strings.Contains(strings.Join(late.Verdict.Open, " "), "E not yet in a complete group") {
		t.Errorf("the leftover result is not named: %v", late.Verdict.Open)
	}
}

func TestLateCorrectionEqualsRightFirstTime(t *testing.T) {
	right := fourSets(t, kn(600, 610, 620))
	wrong := fourSets(t, kn(60, 61, 62))
	fix := Result{Set: "C", Age: 28, Tested: "2026-12-01", Loads: kn(600, 610, 620), By: "Site lab"}
	mustAppend(t, wrong, Entry{Kind: KindCorrectResult, Supersedes: 6, Reason: "decimal slipped", Result: &fix})
	a, b := judge(t, right).Verdict, judge(t, wrong).Verdict
	if a.Status != b.Status || a.Groups[0].Mean != b.Groups[0].Mean || a.Groups[0].Required != b.Groups[0].Required {
		t.Errorf("%+v vs %+v", a.Groups[0], b.Groups[0])
	}
}

func TestPlausibilityCatchesTonnesAndWrongSize(t *testing.T) {
	// 70 "kN" typed for 70 tonnes: 3.11 N/mm2 on M25.
	b := judge(t, fourSets(t, kn(70, 70, 70)))
	if !strings.Contains(strings.Join(b.Verdict.Notes, " "), "tonnes") {
		t.Errorf("no warning: %v", b.Verdict.Notes)
	}
	if b.Verdict.Status != VerdictFails {
		t.Error("the low result must still fail, the warning is not an excuse")
	}
}

func TestEstablishedSDReplacesAssumed(t *testing.T) {
	r := New()
	rules := DefaultRules(IS456)
	rules.EstablishedN = 4
	mustAppend(t, r, Entry{Kind: KindRules, Rules: &rules})
	// Four results 27.75, 27.75, 32.25, 32.25 -> SD (n-1) = 2.598; 0.825 x 2.598 = 2.143 -> 2.0.
	loads := [][]int64{kn(624.375, 624.375, 624.375), kn(624.375, 624.375, 624.375), kn(725.625, 725.625, 725.625), kn(725.625, 725.625, 725.625)}
	for i, id := range []string{"A", "B", "C", "D"} {
		cast := Date("2026-11-01").AddDays(i)
		addSet(t, r, cubeSet(id, "Slab L3", 2500, cast))
		addResult(t, r, id, 28, cast.AddDays(28), loads[i])
	}
	g := judge(t, r).Verdict.Groups[0]
	if g.SDTerm != 200 || g.Required != 2800 || !strings.Contains(g.SDBasis, "calculated from the 4") {
		t.Errorf("%+v", g)
	}
}

func TestGradeWithoutRowOrAssumedSDIsNotJudged(t *testing.T) {
	r := New()
	addSet(t, r, cubeSet("A", "PCC", 1000, "2026-11-01")) // M10: Table 11 starts at M15
	addResult(t, r, "A", 28, "2026-11-29", kn(400, 400, 400))
	if v := judge2(t, r, "pcc"); v.Status != VerdictNotJudged || !strings.Contains(v.Open[0], "no row") {
		t.Errorf("%+v", v)
	}
	r = New()
	for i, id := range []string{"A", "B", "C", "D"} { // M60: beyond Table 8
		cast := Date("2026-11-01").AddDays(i)
		addSet(t, r, cubeSet(id, "Core", 6000, cast))
		addResult(t, r, id, 28, cast.AddDays(28), kn(1500, 1500, 1500))
	}
	if v := judge2(t, r, "core"); v.Status != VerdictNotJudged || v.Groups[0].Judged {
		t.Errorf("M60 without an SD: %+v", v)
	}
}

func judge2(t *testing.T, r *Register, key string) Verdict {
	t.Helper()
	b, ok := state(t, r).Judge(key, today)
	if !ok {
		t.Fatal("no batch")
	}
	return b.Verdict
}

func TestSmallLotIsShownButDoesNotPass(t *testing.T) {
	r := New()
	addSet(t, r, cubeSet("A", "Lintel", 2500, "2026-11-01"))
	addResult(t, r, "A", 28, "2026-11-29", kn(700, 700, 700)) // 31.11 >= 29 and >= 23
	v := judge2(t, r, "lintel")
	if v.Status != VerdictNotJudged || v.SmallLot == nil || !v.SmallLot.Pass || v.SmallLot.Required != 2900 {
		t.Errorf("%+v %+v", v, v.SmallLot)
	}
}

func TestACIRollingThreeAndBands(t *testing.T) {
	r := New()
	// f'c 20.70 on 150 mm cylinders, 17,671.46 mm2. Loads give 25.46, 22.07, 16.98, 25.46.
	loads := [][]int64{kn(450, 450), kn(390, 390), kn(300, 300), kn(450, 450)}
	for i, id := range []string{"P1", "P2", "P3", "P4"} {
		cast := Date("2026-11-01").AddDays(i)
		s := Set{ID: id, Batch: "Footing F2", Location: "F2", Standard: ACI318, Grade: 2070, Cast: cast, Shape: "cylinder", Size: 150}
		addSet(t, r, s)
		addResult(t, r, id, 28, cast.AddDays(28), loads[i])
	}
	v := judge2(t, r, "footingf2")
	// Rolling groups P1-P3 and P2-P4; P3 16.98 < 20.70 - 3.50 = 17.20.
	if len(v.Groups) != 2 || v.Status != VerdictFails || !strings.Contains(v.Failures[0], "P3") {
		t.Errorf("%+v", v)
	}
	if v.IndivMin != "17.20" {
		t.Errorf("min %s", v.IndivMin)
	}
	// Above 35 MPa the minimum is 0.90 f'c, compared exactly: 35.01 x 0.9 = 31.509.
	band, _ := DefaultRules(ACI318).BandFor(3501)
	if min := band.IndivMinTimes100(3501); band.IndivPct != 10 || 3151*100 < min || 3150*100 >= min {
		t.Error("the 0.90 f'c boundary is not exact")
	}
	if b35, _ := DefaultRules(ACI318).BandFor(3500); b35.IndivMargin != 350 {
		t.Error("35 MPa itself belongs to the 3.5 MPa band")
	}
}

func TestReportFingerprintIsStable(t *testing.T) {
	r := fourSets(t, kn(600, 610, 620))
	b := judge(t, r)
	c := ChainOf(r)
	one, two := NewReport(b, c, today, now), NewReport(b, c, today, now)
	if one.Fingerprint == "" || one.Fingerprint != two.Fingerprint || c.Break != nil || c.Entries != 8 {
		t.Errorf("%s %s %+v", one.Fingerprint, two.Fingerprint, c)
	}
	mustAppend(t, r, Entry{Kind: KindVoid, VoidSet: "A", Reason: "test"})
	if NewReport(judge(t, r), ChainOf(r), today, now).Fingerprint == one.Fingerprint {
		t.Error("a changed register gave the same fingerprint")
	}
}
