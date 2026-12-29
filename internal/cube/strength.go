package cube

import (
	"math"
	"math/big"
)

// Strengths are hundredths of N/mm2. A load in newtons over an area in mm2
// gives N/mm2 directly.

// roundDiv is a/b rounded half up, for a >= 0 and b > 0.
func roundDiv(a, b int64) int64 { return (2*a + b) / (2 * b) }

// Strength is the compressive strength of `count` specimens whose loads sum
// to totalN, i.e. their mean when count > 1, rounded once to 0.01 N/mm2.
// A cube's area is its nominal side squared, exactly. A cylinder's is
// pi x d^2 / 4 and goes through a float before the one rounding.
//
// shortcut: the area is from the nominal size, not the specimen's measured
// dimensions (IS 516 and ASTM C39 measure each one); add measured sizes if a
// lab asks for them.
func Strength(totalN int64, count int, shape string, size int) int64 {
	if count < 1 || size < 1 {
		return 0
	}
	if shape == "cube" {
		return roundDiv(totalN*100, int64(count)*int64(size)*int64(size))
	}
	area := math.Pi * float64(size) * float64(size) / 4
	return int64(math.Round(float64(totalN) * 100 / (float64(count) * area)))
}

// OutsideVariation reports the specimens more than pct % from their sample's
// mean. Every specimen in a sample has the same nominal area, so the test is
// done on the loads, exactly: |n x load - sum| x 100 > pct x sum.
func OutsideVariation(loads []int64, pct int64) []int {
	var out []int
	if pct <= 0 || len(loads) == 0 {
		return out
	}
	var sum int64
	for _, l := range loads {
		sum += l
	}
	n := int64(len(loads))
	for i, l := range loads {
		d := n*l - sum
		if d < 0 {
			d = -d
		}
		if d*100 > pct*sum {
			out = append(out, i)
		}
	}
	return out
}

// MaxDeviationPct is the largest specimen's distance from its sample mean, in
// per cent, for display only.
func MaxDeviationPct(loads []int64) float64 {
	if len(loads) == 0 {
		return 0
	}
	var sum int64
	for _, l := range loads {
		sum += l
	}
	mean := float64(sum) / float64(len(loads))
	worst := 0.0
	for _, l := range loads {
		worst = math.Max(worst, math.Abs(float64(l)-mean)/mean*100)
	}
	return worst
}

// variance returns the sample variance (n-1 divisor) of values in
// hundredths as an exact fraction num/den, in hundredths squared.
func variance(values []int64) (num, den *big.Int) {
	n := big.NewInt(int64(len(values)))
	sum, sumSq := new(big.Int), new(big.Int)
	for _, v := range values {
		b := big.NewInt(v)
		sum.Add(sum, b)
		sumSq.Add(sumSq, new(big.Int).Mul(b, b))
	}
	num = new(big.Int).Sub(new(big.Int).Mul(n, sumSq), new(big.Int).Mul(sum, sum))
	den = new(big.Int).Mul(n, new(big.Int).Sub(n, big.NewInt(1)))
	return num, den
}

// SD is the sample standard deviation (n-1 divisor) in hundredths, for
// display and for the report. It is 0 for fewer than two values.
func SD(values []int64) float64 {
	if len(values) < 2 {
		return 0
	}
	num, den := variance(values)
	f, _ := new(big.Rat).SetFrac(num, den).Float64()
	return math.Sqrt(f)
}

// Mean of values in hundredths, for display.
func Mean(values []int64) float64 {
	if len(values) == 0 {
		return 0
	}
	var s int64
	for _, v := range values {
		s += v
	}
	return float64(s) / float64(len(values))
}

// SDTermCalculated is factor/1000 x SD(values), rounded half up to the
// nearest multiple of step (IS 456 Table 11: "0.825 x established standard
// deviation (rounded off to nearest 0.5 N/mm2)"). The boundary is decided in
// exact integer arithmetic, so an SD that puts the term exactly on a half
// step rounds up every time.
func SDTermCalculated(values []int64, factor, step int64) int64 {
	if len(values) < 2 {
		return 0
	}
	num, den := variance(values)
	return roundSDTerm(num, den, factor, step)
}

// SDTermAssumed is the same rounding applied to an assumed SD in hundredths.
func SDTermAssumed(sd, factor, step int64) int64 {
	return roundSDTerm(big.NewInt(sd*sd), big.NewInt(1), factor, step)
}

// roundSDTerm rounds t = factor/1000 x sqrt(num/den) to the nearest multiple
// of step, half up. k steps are reached when t >= (2k-1) x step / 2, i.e.
// 4 x factor^2 x num >= (2k-1)^2 x step^2 x 10^6 x den.
func roundSDTerm(num, den *big.Int, factor, step int64) int64 {
	if factor <= 0 || step <= 0 || num.Sign() <= 0 {
		return 0
	}
	lhs := new(big.Int).Mul(big.NewInt(4*factor*factor), num)
	reaches := func(k int64) bool {
		if k <= 0 {
			return true
		}
		odd := big.NewInt(2*k - 1)
		rhs := new(big.Int).Mul(odd, odd)
		rhs.Mul(rhs, big.NewInt(step*step))
		rhs.Mul(rhs, big.NewInt(1_000_000))
		rhs.Mul(rhs, den)
		return lhs.Cmp(rhs) >= 0
	}
	f, _ := new(big.Rat).SetFrac(num, den).Float64()
	k := int64(math.Round(float64(factor) / 1000 * math.Sqrt(f) / float64(step)))
	for k > 0 && !reaches(k) {
		k--
	}
	for reaches(k + 1) {
		k++
	}
	return k * step
}
