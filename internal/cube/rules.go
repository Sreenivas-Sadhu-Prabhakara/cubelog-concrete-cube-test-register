package cube

import (
	"fmt"
	"strings"
)

// Every acceptance figure the tool applies lives in this file, as a starting
// value the site engineer must confirm against the current text of the code.
// None of them is treated as settled: a report is stamped DRAFT until the
// engineer has confirmed the figures for that standard, and the confirmation
// is itself an entry in the hashed register.

// Standard names the acceptance code a cube set is judged under.
type Standard string

const (
	// IS456 is IS 456:2000 clauses 15-16 and Table 11, cubes tested to
	// IS 516 (Part 1/Sec 1):2021.
	IS456 Standard = "IS456"
	// ACI318 is ACI 318 26.12.3.1, carried into NSCP 2015 Vol. I 426.12.3.1,
	// cylinders tested to ASTM C39.
	ACI318 Standard = "ACI318"
)

// ParseStandard refuses anything but the two known codes, so a stale or
// mistyped form value cannot quietly pick one.
func ParseStandard(raw string) (Standard, error) {
	switch Standard(strings.TrimSpace(raw)) {
	case IS456:
		return IS456, nil
	case ACI318:
		return ACI318, nil
	}
	return "", fmt.Errorf("standard %q is not IS456 or ACI318", raw)
}

// Label is the standard's name as printed.
func (s Standard) Label() string {
	if s == IS456 {
		return "IS 456:2000 (cubes, IS 516 Part 1/Sec 1:2021)"
	}
	return "ACI 318 / NSCP 2015 (cylinders, ASTM C39)"
}

// Band is one row of an acceptance table: it applies to grades from FromFck
// upward, until the next band starts. All strengths are hundredths of N/mm2.
type Band struct {
	FromFck     int64 `json:"fromFck"`
	MeanMargin  int64 `json:"meanMargin"`  // group mean >= fck + MeanMargin
	SDFactor    int64 `json:"sdFactor"`    // thousandths; > 0 adds "or fck + factor x SD, whichever is greater"
	IndivMargin int64 `json:"indivMargin"` // each result >= fck - IndivMargin (used when IndivPct is 0)
	IndivPct    int64 `json:"indivPct"`    // > 0: each result >= fck x (100 - IndivPct) / 100 instead
}

// SDStep is an assumed standard deviation for grades up to and including UpToFck.
type SDStep struct {
	UpToFck int64 `json:"upToFck"`
	SD      int64 `json:"sd"`
}

// SmallLot is the rule for a pour too small to give four results.
type SmallLot struct {
	MeanMargin  int64 `json:"meanMargin"`
	IndivMargin int64 `json:"indivMargin"`
}

// Confirmation records who checked the figures against which copy of the code.
type Confirmation struct {
	By        string `json:"by"`
	On        Date   `json:"on"`
	Reference string `json:"reference"`
}

// Rules is the full acceptance setting for one standard.
type Rules struct {
	Standard     Standard      `json:"standard"`
	GroupSize    int           `json:"groupSize"`
	Rolling      bool          `json:"rolling"` // false: non-overlapping groups; true: every run of GroupSize
	Bands        []Band        `json:"bands"`
	SDRound      int64         `json:"sdRound"`      // hundredths; the SD term is rounded to the nearest multiple
	EstablishedN int           `json:"establishedN"` // results needed before the calculated SD replaces the assumed one
	AssumedSD    []SDStep      `json:"assumedSD"`
	VariationPct int64         `json:"variationPct"` // a specimen further than this % from its sample mean voids the sample; 0 = no check
	MinSpecimens int           `json:"minSpecimens"`
	MinSmall     int           `json:"minSmall"`   // minimum specimens when the specimen is under SmallUnder mm
	SmallUnder   int           `json:"smallUnder"` // mm
	AgeEarly     int           `json:"ageEarly"`   // days before the nominal age a test still counts
	AgeLate      int           `json:"ageLate"`    // days after
	SmallLot     *SmallLot     `json:"smallLot,omitempty"`
	Confirmed    *Confirmation `json:"confirmed,omitempty"`
}

// DefaultRules is the starting point for a standard, never confirmed.
//
// IS 456: the BIS copy of IS 456:2000 with Amendments 1 (June 2001) and 2
// (September 2005) reads, after Amendment 1, "any group of four
// non-overlapping consecutive test results" (16.1) and Table 11: M15 mean
// >= fck + 0.825 x established SD (rounded off to nearest 0.5 N/mm2) or
// fck + 3, individual >= fck - 3; M20 or above, the same with fck + 4 and
// fck - 4. Amendment 3 (August 2007), not opened here, is reported to make
// the M20-and-above row fck + 3 and fck - 3. The defaults follow the reported
// Amendment 3 values; the engineer confirms or changes them.
// Table 8 assumed SD: M10-M15 3.5, M20-M25 4.0, M30-M50 5.0 N/mm2, for good
// site control; its note adds 1 N/mm2 where control falls short, which the
// engineer sets (the UI and README say so).
// 9.2.4.1(a): not less than 30 results for an established SD.
// 15.4: sample = mean of three specimens, any specimen more than 15 % off
// the mean makes the sample invalid.
// The small-lot rule (fewer than four samples, up to 30 m3: mean >= fck + 4,
// individual >= fck - 2) is reported by secondary sources as a note to the
// amended Table 11 and was not read in the code itself.
//
// ACI 318 / NSCP 2015: every average of any three consecutive strength tests
// >= f'c; no test below f'c by more than 3.5 MPa when f'c <= 35 MPa, or
// below 0.90 f'c above 35 MPa. A strength test is the mean of at least two
// 150 x 300 mm or three 100 x 200 mm cylinders. Read from secondary sources.
//
// Age window: 0 days either side by default. ASTM C39 is reported to allow
// 28 days +/- 20 h; with dates recorded to the day only, the tool cannot see
// hours, so it starts strict.
func DefaultRules(std Standard) Rules {
	if std == ACI318 {
		return Rules{
			Standard:  ACI318,
			GroupSize: 3,
			Rolling:   true,
			Bands: []Band{
				{FromFck: 0, IndivMargin: 350},
				{FromFck: 3501, IndivPct: 10},
			},
			SDRound:      1,
			EstablishedN: 30,
			MinSpecimens: 2,
			MinSmall:     3,
			SmallUnder:   150,
		}
	}
	return Rules{
		Standard:  IS456,
		GroupSize: 4,
		Rolling:   false,
		Bands: []Band{
			{FromFck: 1500, MeanMargin: 300, SDFactor: 825, IndivMargin: 300},
			{FromFck: 2000, MeanMargin: 300, SDFactor: 825, IndivMargin: 300},
		},
		SDRound:      50,
		EstablishedN: 30,
		AssumedSD: []SDStep{
			{UpToFck: 1500, SD: 350},
			{UpToFck: 2500, SD: 400},
			{UpToFck: 5000, SD: 500},
		},
		VariationPct: 15,
		MinSpecimens: 3,
		MinSmall:     3,
		SmallUnder:   0,
		SmallLot:     &SmallLot{MeanMargin: 400, IndivMargin: 200},
	}
}

// BandFor is the acceptance row for a grade, or false when the table has no
// row for it (IS 456 Table 11 starts at M15).
func (r Rules) BandFor(fck int64) (Band, bool) {
	var out Band
	found := false
	for _, b := range r.Bands {
		if fck >= b.FromFck {
			out, found = b, true
		}
	}
	return out, found
}

// AssumedSDFor is the assumed SD for a grade, or false beyond the table.
func (r Rules) AssumedSDFor(fck int64) (int64, bool) {
	for _, s := range r.AssumedSD {
		if fck <= s.UpToFck {
			return s.SD, true
		}
	}
	return 0, false
}

// IndivMin is the lowest single result the band allows, as a fraction
// num/100 of a hundredth so the 0.90 f'c case stays exact: a result x passes
// when 100*x >= IndivMinTimes100.
func (b Band) IndivMinTimes100(fck int64) int64 {
	if b.IndivPct > 0 {
		return fck * (100 - b.IndivPct)
	}
	return (fck - b.IndivMargin) * 100
}

// Validate refuses settings that cannot be applied, so a slip of the keyboard
// is caught at the form and not in a report.
func (r Rules) Validate() error {
	if _, err := ParseStandard(string(r.Standard)); err != nil {
		return err
	}
	if r.GroupSize < 1 || r.GroupSize > 10 {
		return fmt.Errorf("group size %d is not between 1 and 10", r.GroupSize)
	}
	if len(r.Bands) == 0 {
		return fmt.Errorf("at least one grade band is needed")
	}
	for i, b := range r.Bands {
		if i > 0 && b.FromFck <= r.Bands[i-1].FromFck {
			return fmt.Errorf("grade bands must start at rising grades")
		}
		if b.MeanMargin < 0 || b.MeanMargin > 2000 || b.IndivMargin < 0 || b.IndivMargin > 2000 {
			return fmt.Errorf("a margin must be between 0 and 20 N/mm2")
		}
		if b.SDFactor < 0 || b.SDFactor > 5000 {
			return fmt.Errorf("the SD factor must be between 0 and 5")
		}
		if b.IndivPct < 0 || b.IndivPct > 50 {
			return fmt.Errorf("the individual percentage must be between 0 and 50")
		}
	}
	if r.SDRound < 1 || r.SDRound > 500 {
		return fmt.Errorf("the SD rounding step must be between 0.01 and 5 N/mm2")
	}
	if r.EstablishedN < 2 || r.EstablishedN > 1000 {
		return fmt.Errorf("results needed for an established SD must be between 2 and 1000")
	}
	for i, s := range r.AssumedSD {
		if s.SD <= 0 || s.SD > 2000 || (i > 0 && s.UpToFck <= r.AssumedSD[i-1].UpToFck) {
			return fmt.Errorf("assumed SD rows must rise by grade and lie between 0 and 20 N/mm2")
		}
	}
	if r.VariationPct < 0 || r.VariationPct > 100 {
		return fmt.Errorf("specimen variation must be between 0 and 100 %%")
	}
	if r.MinSpecimens < 1 || r.MinSpecimens > 12 || r.MinSmall < 1 || r.MinSmall > 12 {
		return fmt.Errorf("minimum specimens must be between 1 and 12")
	}
	if r.AgeEarly < 0 || r.AgeEarly > 7 || r.AgeLate < 0 || r.AgeLate > 7 {
		return fmt.Errorf("the age window must be 0 to 7 days either side")
	}
	if r.SmallLot != nil && (r.SmallLot.MeanMargin < 0 || r.SmallLot.MeanMargin > 2000 || r.SmallLot.IndivMargin < 0 || r.SmallLot.IndivMargin > 2000) {
		return fmt.Errorf("small-lot margins must be between 0 and 20 N/mm2")
	}
	if c := r.Confirmed; c != nil {
		if strings.TrimSpace(c.By) == "" || strings.TrimSpace(c.Reference) == "" {
			return fmt.Errorf("a confirmation needs the engineer's name and the copy of the code checked")
		}
		if _, err := ParseDate(string(c.On), "confirmation date"); err != nil {
			return err
		}
	}
	return nil
}
