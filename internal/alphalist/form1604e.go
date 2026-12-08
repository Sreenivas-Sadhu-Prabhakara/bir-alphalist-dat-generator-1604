package alphalist

// addPayee reads one 1604-E line and checks the tax withheld against the
// income payment times the rate the owner gave for that ATC.
func (r *Result) addPayee(line int, row cells) {
	p := Payee{Line: line, Schedule: r.schedule(line, row)}
	p.TIN, p.Branch = r.party(line, row)
	p.RegName = r.name(line, row, "registered_name")
	p.Last = r.name(line, row, "last_name")
	p.First = r.name(line, row, "first_name")
	p.Middle = r.name(line, row, "middle_name")
	individual := p.Last != "" || p.First != "" || p.Middle != ""
	switch {
	case p.RegName != "" && individual:
		r.add(line, "registered_name", Error, "fill either registered_name (a business) or last/first/middle name (an individual), not both")
	case p.RegName == "" && !individual:
		r.add(line, "registered_name", Error, "the payee has no name")
	case individual && (p.Last == "" || p.First == ""):
		r.add(line, "last_name", Error, "an individual payee needs a last name and a first name")
	}

	atc, err := CleanATC(row.get("atc"))
	if err != nil {
		r.add(line, "atc", Error, "%v", err)
	}
	p.ATC = atc
	if p.RateBP, err = ParseRate(row.get("rate")); err != nil {
		r.add(line, "rate", Error, "%v", err)
	}
	p.Rate = FormatRate(p.RateBP)
	p.Income = r.amount(line, row, "income_payment")
	if p.Income == 0 {
		r.add(line, "income_payment", Warning, "the income payment is zero")
	}
	p.Expected = mulRate(p.Income, p.RateBP)
	if row.get("tax_withheld") == "" {
		p.Withheld = p.Expected
	} else {
		p.Withheld = r.amount(line, row, "tax_withheld")
		if p.Withheld != p.Expected {
			r.add(line, "tax_withheld", Warning,
				"tax withheld %s is not %s%% of %s (= %s); difference %s",
				p.Withheld.Peso(), p.Rate, p.Income.Peso(), p.Expected.Peso(), (p.Withheld - p.Expected).Peso())
		}
	}
	r.Payees = append(r.Payees, p)
}
