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
	if e.MWE {
		r.add(line, "minimum_wage_earner", Error,
			"a minimum wage earner belongs in 1604-C Schedule 2, which RMC No. 61-2024 Annex \"A\" lays out as its own 59-field record with holiday, overtime, night-shift and hazard pay columns; this tool writes Schedule 1 only — enter minimum wage earners in the BIR's Alphalist Data Entry module")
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

// employeeAmounts is the money part of a 1604-C C1 control record: fields 6 to
// 36 of "1604C - SCHEDULE 1 / Controls" in RMC No. 61-2024 Annex "A". The
// columns this tool does not collect are zero here exactly as they are zero on
// the detail line in dat.go, so the control always totals the details it sits
// under. Keep this list and detail1604C in step.
func employeeAmounts(e Employee) []Centavos {
	return []Centavos{
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, // 6-16 PREV_* — a previous employer's figures are not collected
		0,             // 17 PRES_NONTAX_GROSS_COMP_INCOME — left at zero, see dat.go
		0,             // 18 NONTAX_BASIC_SAL — minimum wage earners are Schedule 2
		e.NT13th,      // 19 PRES_NONTAX_13TH_MONTH
		e.NTDeMinimis, // 20 PRES_NONTAX_DE_MINIMIS
		e.NTContrib,   // 21 PRES_NONTAX_SSS_ETC
		e.NTOther,     // 22 PRES_NONTAX_SALARIES
		e.NTTotal,     // 23 PRES_TOTAL_NONTAX_COMP_INCOME
		e.TXBasic,     // 24 TAX_BASIC_SAL
		e.TX13th,      // 25 PRES_TAXABLE_13TH_MONTH
		e.TXOther,     // 26 PRES_TAXABLE_SALARIES
		e.TXTotal,     // 27 PRES_TOTAL_COMP
		e.Gross,       // 28 GROSS_COMP_INCOME
		e.TXTotal,     // 29 NET_TAXABLE_COMP_INCOME
		e.TaxDue,      // 30 TAX_DUE
		0,             // 31 PREV_TAX_WTHLD — not collected
		e.WHJanNov,    // 32 PRES_TAX_WTHLD
		e.WHDec,       // 33 AMT_WTHLD_DEC
		e.Refunded,    // 34 OVER_WTHLD
		e.WHAdjusted,  // 35 ACTUAL_AMT_WTHLD
		0,             // 36 TAX_CREDIT_PERA — not collected
	}
}

// EmployeeAmountNames labels employeeAmounts for people, in the official order
// and with the official field number, so a total can be read against Annex "A"
// and against the BIR module's own screen.
var EmployeeAmountNames = []string{
	"6 previous employer: gross compensation income",
	"7 previous employer: basic/statutory minimum wage",
	"8 previous employer: non-taxable 13th month & other benefits",
	"9 previous employer: non-taxable de minimis",
	"10 previous employer: non-taxable SSS/GSIS/PAGIBIG & union dues",
	"11 previous employer: non-taxable salaries & other compensation",
	"12 previous employer: total non-taxable",
	"13 previous employer: taxable basic salary",
	"14 previous employer: taxable 13th month & other benefits",
	"15 previous employer: taxable salaries & other compensation",
	"16 previous employer: total taxable",
	"17 non-taxable gross compensation income",
	"18 non-taxable basic salary",
	"19 non-taxable 13th month & other benefits",
	"20 non-taxable de minimis",
	"21 non-taxable SSS/GSIS/PHIC/HDMF & union dues",
	"22 non-taxable salaries & other compensation",
	"23 total non-taxable",
	"24 taxable basic salary",
	"25 taxable 13th month & other benefits",
	"26 taxable salaries & other compensation",
	"27 total taxable compensation income",
	"28 gross compensation income",
	"29 net taxable compensation income",
	"30 tax due",
	"31 withheld by previous employer",
	"32 withheld by present employer (Jan–Nov)",
	"33 withheld and paid in December",
	"34 over-withheld refunded",
	"35 actual amount withheld",
	"36 5% tax credit (PERA Act of 2008)",
}

// PayeeAmountNames labels the 1604-E C3 control record, whose only money
// column is field 6, ACTUAL_AMT_WTHLD.
var PayeeAmountNames = []string{"6 total tax withheld"}
