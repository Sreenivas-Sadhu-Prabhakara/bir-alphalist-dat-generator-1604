package alphalist

import "fmt"

// bracket is one row of the graduated income tax table for individuals:
// on taxable income over Over, the tax is Base plus Pct percent of the excess.
type bracket struct {
	Over Centavos
	Base Centavos
	Pct  int64
}

const peso = Centavos(100)

// The annual graduated rates in Section 24(A)(2) of the National Internal
// Revenue Code as amended by RA 10963 (TRAIN). TRAIN set one table for taxable
// years 2018 to 2022 and a lower one from 1 January 2023 onwards.
var (
	train2018 = []bracket{
		{0, 0, 0},
		{250_000 * peso, 0, 20},
		{400_000 * peso, 30_000 * peso, 25},
		{800_000 * peso, 130_000 * peso, 30},
		{2_000_000 * peso, 490_000 * peso, 32},
		{8_000_000 * peso, 2_410_000 * peso, 35},
	}
	train2023 = []bracket{
		{0, 0, 0},
		{250_000 * peso, 0, 15},
		{400_000 * peso, 22_500 * peso, 20},
		{800_000 * peso, 102_500 * peso, 25},
		{2_000_000 * peso, 402_500 * peso, 30},
		{8_000_000 * peso, 2_202_500 * peso, 35},
	}
)

// CompensationTax is the annual income tax due on a year's taxable
// compensation, the figure an employer's year-end adjustment must reach.
// Years before 2018 are refused rather than guessed.
func CompensationTax(year int, taxable Centavos) (Centavos, error) {
	var table []bracket
	switch {
	case year >= 2023:
		table = train2023
	case year >= 2018:
		table = train2018
	default:
		return 0, fmt.Errorf("no tax table for %d; this tool covers taxable years from 2018 (TRAIN)", year)
	}
	if taxable <= 0 {
		return 0, nil
	}
	row := table[0]
	for _, b := range table {
		if taxable > b.Over {
			row = b
		}
	}
	return row.Base + mulRate(taxable-row.Over, row.Pct*100), nil
}
