package cube

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Numbers are typed by people reading a crushing machine's dial and a mix
// docket. Every figure the tool keeps is an integer in a stated unit: loads in
// newtons, strengths and margins in hundredths of N/mm2 (= MPa). Nothing is
// held as a binary float, so 25.00 N/mm2 compared with a mean of 25.00 is an
// exact tie, not 24.999999.

var (
	plainDigits   = regexp.MustCompile(`^[0-9]+$`)
	intlGrouping  = regexp.MustCompile(`^[0-9]{1,3}(,[0-9]{3})+$`)          // 100,000 and 1,000,000
	indiaGrouping = regexp.MustCompile(`^[0-9]{1,2}(,[0-9]{2})*,[0-9]{3}$`) // 1,00,000 and 10,00,000
)

// ParseScaled reads a non-negative decimal such as "612.5", "1,050.25" or
// "1,00,000" and returns it multiplied by 10^decimals. A comma is accepted
// only as a well-formed thousands separator, in either Indian or
// international grouping. "1,5", "80,50" and "1,00,00" are refused with a
// message that repeats what was typed, never read as 15, 8050 or 10000. More
// decimal places than the unit holds are refused, not rounded away.
func ParseScaled(raw string, decimals int, what string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, fmt.Errorf("%s is empty", what)
	}
	whole, frac, hasPoint := strings.Cut(s, ".")
	if hasPoint && frac == "" {
		return 0, fmt.Errorf("%s %q ends in a decimal point", what, raw)
	}
	if whole == "" {
		whole = "0"
	}
	if strings.Contains(whole, ",") {
		if !intlGrouping.MatchString(whole) && !indiaGrouping.MatchString(whole) {
			return 0, fmt.Errorf("%s %q: a comma is accepted only between groups of thousands (1,050 or 1,00,000); for a decimal use a point, as in 1.5", what, raw)
		}
		whole = strings.ReplaceAll(whole, ",", "")
	}
	if !plainDigits.MatchString(whole) || (hasPoint && !plainDigits.MatchString(frac)) {
		return 0, fmt.Errorf("%s %q is not a number", what, raw)
	}
	if len(frac) > decimals {
		return 0, fmt.Errorf("%s %q has more than %d decimal places", what, raw, decimals)
	}
	if len(whole) > 12 {
		return 0, fmt.Errorf("%s %q is far too large", what, raw)
	}
	frac += strings.Repeat("0", decimals-len(frac))
	n, err := strconv.ParseInt(whole+frac, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s %q is not a number", what, raw)
	}
	return n, nil
}

// ParseHundredths reads a strength or margin in N/mm2 to two decimals.
func ParseHundredths(raw, what string) (int64, error) { return ParseScaled(raw, 2, what) }

// ParseLoadKN reads a crushing load typed in kilonewtons, to the newton.
func ParseLoadKN(raw string) (int64, error) { return ParseScaled(raw, 3, "load (kN)") }

// ParseGrade reads a specified strength. Under IS 456 it is a grade such as
// "M25", "m 25" or "M-25" (or just "25"); under ACI 318 / NSCP it is f'c in
// MPa such as "20.7". The result is in hundredths of N/mm2.
func ParseGrade(raw string, std Standard) (int64, error) {
	s := strings.TrimSpace(raw)
	if std == IS456 {
		if len(s) > 0 && (s[0] == 'M' || s[0] == 'm') {
			s = strings.TrimLeft(s[1:], " -")
		}
	}
	v, err := ParseHundredths(s, "grade")
	if err != nil {
		return 0, err
	}
	if v < 500 || v > 15000 {
		return 0, fmt.Errorf("grade %q is outside 5 to 150 N/mm2", raw)
	}
	return v, nil
}

// Hundredths prints a value held in hundredths with exactly two decimals and
// no grouping, so anything the tool writes into a form reads back through
// ParseHundredths unchanged.
func Hundredths(v int64) string {
	sign := ""
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// KN prints a load held in newtons as kilonewtons, trimmed of trailing zeros,
// in a form ParseLoadKN reads back.
func KN(newtons int64) string {
	s := fmt.Sprintf("%d.%03d", newtons/1000, newtons%1000)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

// GradeLabel is how a grade is written on a report: "M25" for IS 456,
// "f'c 20.70 MPa" for ACI 318 / NSCP.
func GradeLabel(std Standard, fck int64) string {
	if std == IS456 {
		if fck%100 == 0 {
			return fmt.Sprintf("M%d", fck/100)
		}
		return "M" + Hundredths(fck)
	}
	return "f'c " + Hundredths(fck) + " MPa"
}
