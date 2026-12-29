package cube

import (
	"math"
	"testing"
)

func TestCubeStrengthByHand(t *testing.T) {
	// 150 mm cube, 22,500 mm2. 700 kN / 22,500 = 31.111 N/mm2.
	if got := Strength(700_000, 1, "cube", 150); got != 3111 {
		t.Errorf("700 kN on 150 mm = %d", got)
	}
	// Three specimens 680, 700, 720 kN: 2,100,000 / 67,500 = 31.111.
	if got := Strength(2_100_000, 3, "cube", 150); got != 3111 {
		t.Errorf("sample = %d", got)
	}
	// 100 mm cube, 10,000 mm2: 312.5 kN = 31.25 exactly.
	if got := Strength(312_500, 1, "cube", 100); got != 3125 {
		t.Errorf("100 mm cube = %d", got)
	}
	// Half a hundredth rounds up: 22,500 x 31.005 = 697,612.5 N, so 697,613 N is 31.0050 + a hair.
	if got := Strength(697_612, 1, "cube", 150); got != 3100 { // 31.00498
		t.Errorf("31.00498 = %d", got)
	}
	if got := Strength(697_613, 1, "cube", 150); got != 3101 { // 31.00502
		t.Errorf("31.00502 = %d", got)
	}
	// The same load on a 100 mm cube read as 150 mm would be 2.25 times too low:
	// the size is per set and printed, never assumed.
	if Strength(312_500, 1, "cube", 150)*2 > Strength(312_500, 1, "cube", 100) {
		t.Error("size makes no difference")
	}
}

func TestCylinderStrength(t *testing.T) {
	// 150 mm cylinder: pi x 150^2 / 4 = 17,671.46 mm2; 450 kN -> 25.4648 N/mm2.
	if got := Strength(450_000, 1, "cylinder", 150); got != 2546 {
		t.Errorf("150 mm cylinder = %d", got)
	}
	// 100 mm cylinder: 7,853.98 mm2; 200 kN -> 25.4648.
	if got := Strength(200_000, 1, "cylinder", 100); got != 2546 {
		t.Errorf("100 mm cylinder = %d", got)
	}
}

func TestVariationIsExact(t *testing.T) {
	// Mean 100; 115 is exactly 15 % off and allowed, 116 is not.
	if bad := OutsideVariation([]int64{85_000, 100_000, 115_000}, 15); len(bad) != 0 {
		t.Errorf("15 %% exactly was refused: %v", bad)
	}
	if bad := OutsideVariation([]int64{84_000, 100_000, 116_000}, 15); len(bad) != 2 {
		t.Errorf("16 %% off was allowed: %v", bad)
	}
	if bad := OutsideVariation([]int64{50_000, 100_000, 100_000}, 0); len(bad) != 0 {
		t.Error("a 0 % setting should switch the check off")
	}
}

func TestSDUsesNMinusOne(t *testing.T) {
	vals := []int64{2775, 2775, 3225, 3225, 3000} // deviations -225,-225,225,225,0
	if sd := SD(vals); math.Abs(sd-225) > 1e-9 {
		t.Errorf("SD = %v, want 225 (n-1 divisor)", sd)
	}
	if SD([]int64{3000}) != 0 {
		t.Error("one value has no SD")
	}
}

func TestSDTermRoundsToHalf(t *testing.T) {
	// IS 456 Table 11: 0.825 x SD rounded off to the nearest 0.5 N/mm2.
	cases := []struct{ sd, want int64 }{
		{350, 300}, // 2.8875 -> 3.0
		{400, 350}, // 3.30 -> 3.5
		{500, 400}, // 4.125 -> 4.0
		{0, 0},
	}
	for _, c := range cases {
		if got := SDTermAssumed(c.sd, 825, 50); got != c.want {
			t.Errorf("0.825 x %s = %s, want %s", Hundredths(c.sd), Hundredths(got), Hundredths(c.want))
		}
	}
	// An exact half step rounds up; a hair under rounds down.
	if got := SDTermAssumed(225, 1000, 50); got != 250 {
		t.Errorf("2.25 to the nearest 0.5 = %d, want 250", got)
	}
	if got := SDTermAssumed(224, 1000, 50); got != 200 {
		t.Errorf("2.24 to the nearest 0.5 = %d, want 200", got)
	}
	// The same on a calculated SD of exactly 2.25.
	vals := []int64{2775, 2775, 3225, 3225, 3000}
	if got := SDTermCalculated(vals, 1000, 50); got != 250 {
		t.Errorf("calculated 2.25 -> %d, want 250", got)
	}
	if got := SDTermCalculated(vals, 825, 50); got != 200 { // 1.856 -> 2.0
		t.Errorf("0.825 x 2.25 -> %d, want 200", got)
	}
}
