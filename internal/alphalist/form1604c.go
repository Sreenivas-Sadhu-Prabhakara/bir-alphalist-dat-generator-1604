package alphalist

import "time"

// addEmployee reads one 1604-C line, fills what can be derived and checks
// that the figures reconcile the way BIR Form 2316 requires them to.
func (r *Result) addEmployee(line int, row cells) {
	e := Employee{Line: line, Schedule: r.schedule(line, row)}
	e.TIN, e.Branch = r.party(line, row)
	e.Last = r.name(line, row, "last_name")
	e.First = r.name(line, row, "first_name")
	e.Middle = r.name(line, row, "middle_name")
	if e.Last == "" || e.First == "" {
		r.add(line, "last_name", Error, "an employee needs a last name and a first name")
	}

	year := r.Agent.Year
	start := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC)
	e.From, e.To = start, end
	for _, f := range []struct {
		field string
		into  *time.Time
	}{{"employed_from", &e.From}, {"employed_to", &e.To}} {
		d, err := ParseDate(row.get(f.field))
		switch {
		case err != nil:
			r.add(line, f.field, Error, "%v", err)
		case d.IsZero():
		case d.Before(start) || d.After(end):
			r.add(line, f.field, Error, "%s is outside taxable year %d", DATDate(d), year)
		default:
			*f.into = d
		}
	}
	if e.From.After(e.To) {
		r.add(line, "employed_to", Error, "employment ends (%s) before it starts (%s)", DATDate(e.To), DATDate(e.From))
	}

	e.Gross = r.amount(line, row, "gross_compensation")
	e.NT13th = r.amount(line, row, "nontaxable_13th_month")
	e.NTDeMinimis = r.amount(line, row, "nontaxable_de_minimis")
	e.NTContrib = r.amount(line, row, "nontaxable_contributions")
	e.NTOther = r.amount(line, row, "nontaxable_other")
	e.TXBasic = r.amount(line, row, "taxable_basic")
	e.TX13th = r.amount(line, row, "taxable_13th_month")
	e.TXOther = r.amount(line, row, "taxable_other")
	e.WHJanNov = r.amount(line, row, "withheld_jan_nov")
	e.WHDec = r.amount(line, row, "withheld_december")
	e.Refunded = r.amount(line, row, "over_withheld_refunded")

	var err error
	if e.Substituted, err = ParseYesNo(row.get("substituted_filing")); err != nil {
		r.add(line, "substituted_filing", Error, "%v", err)
	}
	if e.MWE, err = ParseYesNo(row.get("minimum_wage_earner")); err != nil {
		r.add(line, "minimum_wage_earner", Error, "%v", err)
	}

	e.NTTotal = e.NT13th + e.NTDeMinimis + e.NTContrib + e.NTOther
	e.TXTotal = e.TXBasic + e.TX13th + e.TXOther
	switch {
	case e.Gross == 0:
		e.Gross = e.NTTotal + e.TXTotal
	case e.Gross != e.NTTotal+e.TXTotal:
		r.add(line, "gross_compensation", Error,
			"gross compensation %s does not equal non-taxable %s plus taxable %s (= %s)",
			e.Gross.Peso(), e.NTTotal.Peso(), e.TXTotal.Peso(), (e.NTTotal + e.TXTotal).Peso())
	}
	if ceiling := r.Params.ThirteenthMonthCeiling; e.NT13th > ceiling {
		r.add(line, "nontaxable_13th_month", Error,
			"non-taxable 13th month and other benefits %s is over the %s ceiling; the excess %s belongs in taxable_13th_month",
			e.NT13th.Peso(), ceiling.Peso(), (e.NT13th - ceiling).Peso())
	}
	if e.MWE && e.TXBasic > 0 {
		r.add(line, "taxable_basic", Warning,
			"marked as a minimum wage earner but has taxable basic salary %s; a minimum wage earner's statutory minimum wage is exempt", e.TXBasic.Peso())
	}

	if tax, err := CompensationTax(year, e.TXTotal); err == nil {
		e.ComputedTax = tax
	}
	if row.get("tax_due") == "" {
		e.TaxDue = e.ComputedTax
	} else {
		e.TaxDue = r.amount(line, row, "tax_due")
		if e.TaxDue != e.ComputedTax {
			r.add(line, "tax_due", Warning,
				"tax due %s differs from %s, the %d graduated table on taxable compensation %s — check for compensation from a previous employer or a typing slip",
				e.TaxDue.Peso(), e.ComputedTax.Peso(), year, e.TXTotal.Peso())
		}
	}

	e.WHAdjusted = e.WHJanNov + e.WHDec - e.Refunded
	if e.WHAdjusted < 0 {
		r.add(line, "over_withheld_refunded", Error, "refund %s is more than the tax withheld %s", e.Refunded.Peso(), (e.WHJanNov + e.WHDec).Peso())
	} else if diff := e.WHAdjusted - e.TaxDue; diff > 0 {
		r.add(line, "withheld_december", Warning, "over-withheld by %s; refund it in the year-end adjustment and enter it in over_withheld_refunded", diff.Peso())
	} else if diff < 0 {
		r.add(line, "withheld_december", Warning, "under-withheld by %s against tax due %s", (-diff).Peso(), e.TaxDue.Peso())
	}

	if e.Substituted && (!e.From.Equal(start) || !e.To.Equal(end)) {
		r.add(line, "substituted_filing", Warning,
			"substituted filing is marked, but the employee was not with you for the whole year (%s to %s); check the conditions in the current rules",
			DATDate(e.From), DATDate(e.To))
	}
	r.Employees = append(r.Employees, e)
}

// employeeAmounts is the order of the amount columns on a 1604-C detail line
// and in its control record. Change it here and both stay in step.
func employeeAmounts(e Employee) []Centavos {
	return []Centavos{
		e.Gross,
		e.NT13th, e.NTDeMinimis, e.NTContrib, e.NTOther, e.NTTotal,
		e.TXBasic, e.TX13th, e.TXOther, e.TXTotal,
		e.TaxDue, e.WHJanNov, e.WHDec, e.Refunded, e.WHAdjusted,
	}
}

// EmployeeAmountNames labels employeeAmounts for people and for the docs.
var EmployeeAmountNames = []string{
	"gross compensation",
	"non-taxable 13th month & other benefits", "non-taxable de minimis", "non-taxable SSS/GSIS/PHIC/HDMF & union dues", "non-taxable other compensation", "total non-taxable",
	"taxable basic salary", "taxable 13th month & other benefits", "taxable other compensation", "total taxable",
	"tax due", "withheld Jan–Nov", "withheld December", "over-withheld refunded", "withheld as adjusted",
}

// PayeeAmountNames labels the 1604-E control-record sums.
var PayeeAmountNames = []string{"income payments", "tax withheld"}
