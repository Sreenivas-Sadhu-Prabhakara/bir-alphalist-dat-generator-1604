package alphalist

import "testing"

func TestCompensationTaxTables(t *testing.T) {
	cases := []struct {
		year    int
		taxable Centavos
		want    Centavos
	}{
		{2025, 0, 0},
		{2025, 250_000 * peso, 0},
		{2025, 250_001 * peso, 15},
		{2025, 400_000 * peso, 22_500 * peso},
		{2025, 452_000 * peso, 32_900 * peso},
		{2025, 800_000 * peso, 102_500 * peso},
		{2025, 2_000_000 * peso, 402_500 * peso},
		{2025, 8_000_000 * peso, 2_202_500 * peso},
		{2025, 10_000_000 * peso, 2_902_500 * peso},
		{2023, 300_000*peso + 33, 7_500*peso + 5}, // 15% of 50,000.33 = 7,500.0495
		{2020, 400_000 * peso, 30_000 * peso},
		{2020, 500_000 * peso, 55_000 * peso},
		{2018, 8_000_001 * peso, 2_410_000*peso + 35},
	}
	for _, c := range cases {
		got, err := CompensationTax(c.year, c.taxable)
		if err != nil || got != c.want {
			t.Errorf("CompensationTax(%d, %s) = %s, %v; want %s", c.year, c.taxable.Peso(), got.Peso(), err, c.want.Peso())
		}
	}
	if _, err := CompensationTax(2017, 1); err == nil {
		t.Error("2017 should be refused")
	}
}
