package cube

import "testing"

func TestParseScaledCommas(t *testing.T) {
	good := map[string]int64{
		"612.5":       612500,
		"1,050.5":     1050500,
		"100,000":     100000000,
		"1,00,000":    100000000,
		"10,00,000.1": 1000000100,
		".5":          500,
		" 700 ":       700000,
	}
	for in, want := range good {
		got, err := ParseLoadKN(in)
		if err != nil || got != want {
			t.Errorf("ParseLoadKN(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	// Trap 25: a decimal comma or a misplaced group is refused, never read as a bigger number.
	for _, in := range []string{"1,5", "80,50", "1,00,00", "1,0000", ",500", "12.3456", "7.", "-5", "5 kN", "", "1e3"} {
		if got, err := ParseLoadKN(in); err == nil {
			t.Errorf("ParseLoadKN(%q) = %d; want an error", in, got)
		}
	}
}

func TestFormattedValuesReadBack(t *testing.T) {
	for _, n := range []int64{0, 1, 612500, 1050500, 1000, 999999} {
		back, err := ParseLoadKN(KN(n))
		if err != nil || back != n {
			t.Errorf("KN(%d) = %q read back as %d, %v", n, KN(n), back, err)
		}
	}
	for _, h := range []int64{0, 5, 300, 2070, 82500} {
		back, err := ParseHundredths(Hundredths(h), "x")
		if err != nil || back != h {
			t.Errorf("Hundredths(%d) = %q read back as %d, %v", h, Hundredths(h), back, err)
		}
	}
}

func TestParseGrade(t *testing.T) {
	for in, want := range map[string]int64{"M25": 2500, "m 25": 2500, "M-30": 3000, "20": 2000} {
		if got, err := ParseGrade(in, IS456); err != nil || got != want {
			t.Errorf("ParseGrade(%q) = %d, %v", in, got, err)
		}
	}
	if got, err := ParseGrade("20.7", ACI318); err != nil || got != 2070 {
		t.Errorf("ACI f'c 20.7 = %d, %v", got, err)
	}
	for _, bad := range []string{"M", "M2,5", "M1000", "3"} {
		if _, err := ParseGrade(bad, IS456); err == nil {
			t.Errorf("ParseGrade(%q) accepted", bad)
		}
	}
	if _, err := ParseGrade("M25", ACI318); err == nil {
		t.Error("an IS grade label was accepted as an ACI f'c")
	}
}

func TestDates(t *testing.T) {
	d, err := ParseDate("2026-11-30", "x")
	if err != nil {
		t.Fatal(err)
	}
	if d.AddDays(28) != "2026-12-28" || d.AddDays(7) != "2026-12-07" {
		t.Errorf("add days: %s %s", d.AddDays(28), d.AddDays(7))
	}
	if Date("2026-02-01").AddDays(28) != "2026-03-01" || Date("2028-02-01").AddDays(28) != "2028-02-29" {
		t.Error("February ages are wrong")
	}
	if d.DaysTo("2026-12-28") != 28 || Date("2026-12-28").DaysTo(d) != -28 {
		t.Error("DaysTo is wrong")
	}
	for _, bad := range []string{"", "30/11/2026", "2026-02-30", "1890-01-01"} {
		if _, err := ParseDate(bad, "x"); err == nil {
			t.Errorf("ParseDate(%q) accepted", bad)
		}
	}
}
