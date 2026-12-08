package alphalist

import "testing"

func TestParseAmount(t *testing.T) {
	good := map[string]Centavos{
		"":            0,
		"0":           0,
		"12":          1200,
		"12.5":        1250,
		"12.05":       1205,
		"1,234,567.8": 123456780,
		"₱ 1,000.00":  100000,
		"PHP 99.99":   9999,
		"-3.10":       -310,
		"(3.10)":      -310,
		".75":         75,
	}
	for in, want := range good {
		got, err := ParseAmount(in)
		if err != nil || got != want {
			t.Errorf("ParseAmount(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"1.234", "abc", "1.2.3", "12.", "1e5", "9999999999999999"} {
		if _, err := ParseAmount(bad); err == nil {
			t.Errorf("ParseAmount(%q) accepted", bad)
		}
	}
}

func TestCentavosFormat(t *testing.T) {
	if s := Centavos(123456789).String(); s != "1234567.89" {
		t.Errorf("String = %s", s)
	}
	if s := Centavos(-5).String(); s != "-0.05" {
		t.Errorf("String = %s", s)
	}
	if s := Centavos(123456789).Peso(); s != "₱1,234,567.89" {
		t.Errorf("Peso = %s", s)
	}
	if s := Centavos(10000).Peso(); s != "₱100.00" {
		t.Errorf("Peso = %s", s)
	}
}

func TestMulRateRoundsHalfUp(t *testing.T) {
	cases := []struct {
		amount Centavos
		bp     int64
		want   Centavos
	}{
		{15000000, 100, 150000}, // 1% of 150,000.00
		{12345, 200, 247},       // 2% of 123.45 = 2.469 → 2.47
		{125, 1000, 13},         // 10% of 1.25 = 0.125 → 0.13
		{124, 1000, 12},         // 10% of 1.24 = 0.124 → 0.12
		{100000, 50, 500},       // 0.5% of 1,000.00
	}
	for _, c := range cases {
		if got := mulRate(c.amount, c.bp); got != c.want {
			t.Errorf("mulRate(%d, %d) = %d, want %d", c.amount, c.bp, got, c.want)
		}
	}
}

func TestParseRate(t *testing.T) {
	good := map[string]int64{"1": 100, "2.5": 250, "15%": 1500, "0.5": 50, "100": 10000}
	for in, want := range good {
		got, err := ParseRate(in)
		if err != nil || got != want {
			t.Errorf("ParseRate(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "x", "101", "1.234"} {
		if _, err := ParseRate(bad); err == nil {
			t.Errorf("ParseRate(%q) accepted", bad)
		}
	}
	if s := FormatRate(250); s != "2.5" {
		t.Errorf("FormatRate(250) = %s", s)
	}
	if s := FormatRate(1500); s != "15" {
		t.Errorf("FormatRate(1500) = %s", s)
	}
}
