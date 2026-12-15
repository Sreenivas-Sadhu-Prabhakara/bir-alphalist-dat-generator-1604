package alphalist

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// The record layout below is the BIR's published one. It is not this tool's
// invention, and it must not be changed except to follow a BIR issuance.
//
// Field order, widths and the literal values in field 1 come from Revenue
// Memorandum Circular No. 61-2024 (issued 13 May 2024), Annex "A", published
// by the BIR as the sheet "FILE STRUCTURES" of
// https://bir-cdn.bir.gov.ph/BIR/pdf/RMC%20No.61-2024%20Annexes.xlsx
// The file name comes from Annex "B" of the same circular.
//
// What to re-check before a filing season, and where: the BIR's Downloadables
// page (https://www.bir.gov.ph/downloadables) links RMC No. 15-2025 (25 Feb
// 2025) as the file-structure reference for module version 7.4, but that
// circular's Annex "A" revises the SAWT layout only, so the 1604-C and 1604-E
// layouts here are still the operative ones. Verified 15 December 2026. If a
// later circular revises Annex "A", only this file and employeeAmounts in
// form1604c.go need to move.
//
// The physical encoding is not stated in any annex. It is taken from the
// generator inside the BIR's own Alphalist Data Entry and Validation Module
// version 7.4 (announced by RMC No. 15-2025), which is the program that has to
// accept the file: one record per line, fields joined with a comma, CRLF line
// ends, plain ASCII, no escaping, double quotes around the name columns only,
// amounts with two decimals and no thousands separator, dates MM/DD/YYYY.
//
// The records, with the official field counts:
//
//	Header               4 fields  FTYPE_CODE, TIN, BRANCH_CODE, RETRN_PERIOD
//	1604-C Schedule 1   49 detail (D1), 36 control (C1)
//	1604-E Schedule 3   16 detail (D3),  6 control (C3)
//
// Fields 1 to 6 are the same on every detail record (SCHEDULE_NUM, FTYPE_CODE,
// TIN_EMPYR, BRANCH_CODE_EMPLYR, RETRN_PERIOD, SEQ_NUM) and fields 1 to 5 the
// same on every control record, so WriteDAT builds those once. Each detail
// builder below carries the official field number against every column it
// writes. Columns this tool does not collect are written the way the BIR
// module writes a field left empty — 0.00 for an amount, nothing for text —
// and every one of them is listed in the README and the explainer.

// ErrHasErrors is returned when asked to write a list that failed validation.
var ErrHasErrors = errors.New("the alphalist has errors; fix them before writing the DAT file")

// ReturnPeriod is 31 December of the taxable year.
func ReturnPeriod(year int) string {
	return DATDate(time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC))
}

// FileName is <TIN><BC><MMDDYYYY><FORM TYPE>.DAT, per RMC No. 61-2024 Annex "B".
func FileName(form Form, a Agent) string {
	return a.TIN + a.Branch + strings.ReplaceAll(ReturnPeriod(a.Year), "/", "") + string(form) + ".DAT"
}

// Schedule is the official schedule this tool writes for a form: 1604-C
// Schedule 1, the alphalist of employees declared on BIR Form 2316, and
// 1604-E Schedule 3, payees subject to expanded withholding tax declared on
// BIR Form 2307. The schedule number decides the layout, so the other
// schedules Annex "A" defines are refused rather than written in this shape.
func Schedule(f Form) int {
	if f == Form1604E {
		return 3
	}
	return 1
}

// officialSchedules lists what Annex "A" defines for a form and says which of
// them this tool builds, so a wrong schedule number explains itself.
var officialSchedules = map[Form]string{
	Form1604C: `1604-C has Schedule 1 (employees, BIR Form 2316), which this tool writes, and Schedule 2 (minimum wage earners), a separate 59-field record it does not`,
	Form1604E: `1604-E has Schedule 3 (payees subject to expanded withholding, BIR Form 2307), which this tool writes, and Schedule 4 (payees exempt from withholding), a separate 14-field record it does not`,
}

// quote wraps a name column in double quotes the way the BIR module does:
// only the name columns are quoted, and an empty one is written as nothing
// between two commas rather than as an empty pair of quotes.
func quote(s string) string {
	if s == "" {
		return ""
	}
	return `"` + s + `"`
}

// datRate writes TAX_RATE the way the BIR module does, to the mask 9(2).99:
// one per cent is 1.00.
func datRate(bp int64) string { return fmt.Sprintf("%d.%02d", bp/100, bp%100) }

// detail1604C is fields 7 to 49 of a D1 record, 1604C - SCHEDULE 1 of
// RMC No. 61-2024 Annex "A".
func detail1604C(e Employee) []string {
	zero := Centavos(0).String()
	f := []string{
		e.TIN,           // 7  TIN
		e.Branch,        // 8  BRANCH_CODE
		quote(e.Last),   // 9  LAST_NAME
		quote(e.First),  // 10 FIRST_NAME
		quote(e.Middle), // 11 MIDDLE_NAME
		"",              // 12 REGION_NUM — not collected
	}
	for i := 13; i <= 23; i++ {
		f = append(f, zero) // 13-23 PREV_* — a previous employer's figures are not collected
	}
	return append(f,
		DATDate(e.From),        // 24 EMPLOYMENT_FROM
		DATDate(e.To),          // 25 EMPLOYMENT_TO
		zero,                   // 26 PRES_NONTAX_GROSS_COMP_INCOME — left at zero, see below
		zero,                   // 27 NONTAX_BASIC_SAL — minimum wage earners are Schedule 2
		e.NT13th.String(),      // 28 PRES_NONTAX_13TH_MONTH
		e.NTDeMinimis.String(), // 29 PRES_NONTAX_DE_MINIMIS
		e.NTContrib.String(),   // 30 PRES_NONTAX_SSS_ETC
		e.NTOther.String(),     // 31 PRES_NONTAX_SALARIES
		e.NTTotal.String(),     // 32 PRES_TOTAL_NONTAX_COMP_INCOME
		e.TXBasic.String(),     // 33 TAX_BASIC_SAL
		e.TX13th.String(),      // 34 PRES_TAXABLE_13TH_MONTH
		e.TXOther.String(),     // 35 PRES_TAXABLES_SALARIES
		e.TXTotal.String(),     // 36 PRES_TOTAL_COMP
		e.Gross.String(),       // 37 GROSS_COMP_INCOME
		e.TXTotal.String(),     // 38 NET_TAXABLE_COMP_INCOME
		e.TaxDue.String(),      // 39 TAX_DUE
		zero,                   // 40 PREV_TAX_WTHLD — not collected
		e.WHJanNov.String(),    // 41 PRES_TAX_WTHLD
		e.WHDec.String(),       // 42 AMT_WTHLD_DEC
		e.Refunded.String(),    // 43 OVER_WTHLD
		e.WHAdjusted.String(),  // 44 ACTUAL_AMT_WTHLD
		"",                     // 45 NATIONALITY — not collected
		"",                     // 46 EMPLOYMENT_STATUS — list of values, not collected
		"",                     // 47 REASON_SEPARATION — list of values, not collected
		yn(e.Substituted),      // 48 SUBS_FILING — list of values: Y = Yes, N = No
		zero,                   // 49 TAX_CREDIT_PERA — not collected
	)
}

// Field 26 is left at zero deliberately. Annex "A" names it
// PRES_NONTAX_GROSS_COMP_INCOME and describes it as "Non-Taxable Gross
// Compensation Income from present employer", but describes the matching
// previous-employer column (field 13, PREV_NONTAX_GROSS_COMP_INCOME) as plain
// "Gross Compensation Income Previous". The two readings — a non-taxable
// subtotal, which field 32 already carries, or the gross, which field 37
// already carries — cannot be told apart from any BIR source, so this tool
// writes neither. Confirm the value in the BIR module before submitting.

// detail1604E is fields 7 to 16 of a D3 record, 1604E - SCHEDULE 3 of
// RMC No. 61-2024 Annex "A". INCOME_PAYMENT comes before TAX_RATE.
func detail1604E(p Payee) []string {
	return []string{
		p.TIN,               // 7  TIN
		p.Branch,            // 8  BRANCH_CODE
		quote(p.RegName),    // 9  REGISTERED_NAME
		quote(p.Last),       // 10 LAST_NAME
		quote(p.First),      // 11 FIRST_NAME
		quote(p.Middle),     // 12 MIDDLE_NAME
		p.ATC,               // 13 ATC_CODE
		p.Income.String(),   // 14 INCOME_PAYMENT
		datRate(p.RateBP),   // 15 TAX_RATE
		p.Withheld.String(), // 16 ACTUAL_AMT_WTHLD
	}
}

func yn(b bool) string {
	if b {
		return "Y"
	}
	return "N"
}

// WriteDAT writes the alphalist. It refuses a Result with errors, so a file
// that exists has passed every check this tool makes.
func WriteDAT(w io.Writer, r *Result) error {
	if !r.OK() {
		return ErrHasErrors
	}
	bw := bufio.NewWriter(w)
	form := string(r.Form)
	a := r.Agent
	period := ReturnPeriod(a.Year)
	line := func(fields ...string) {
		bw.WriteString(strings.Join(fields, ","))
		bw.WriteString("\r\n")
	}
	// Header: FTYPE_CODE, TIN, BRANCH_CODE, RETRN_PERIOD. Four fields — the
	// annual alphalist header carries no RDO code and no registered name.
	line("H"+form, a.TIN, a.Branch, period)
	// RETRN_PERIOD is MM/DD/YYYY on every record here, including the 1604-E
	// control. Annex "A" gives the 1604-E control's RETRN_PERIOD as DATE width
	// 7, MM/YYYY, but the BIR module writes MM/DD/YYYY there — it builds the
	// control from the same key as the details. The module is what has to
	// accept the file, so it wins; re-check if a later circular revises this.
	for _, t := range r.Totals {
		sched := strconv.Itoa(t.Schedule)
		prefix := []string{"D" + sched, form, a.TIN, a.Branch, period}
		for _, e := range r.Employees {
			if e.Schedule == t.Schedule {
				line(append(append(prefix[:5:5], strconv.Itoa(e.Seq)), detail1604C(e)...)...)
			}
		}
		for _, p := range r.Payees {
			if p.Schedule == t.Schedule {
				line(append(append(prefix[:5:5], strconv.Itoa(p.Seq)), detail1604E(p)...)...)
			}
		}
		control := []string{"C" + sched, form, a.TIN, a.Branch, period}
		for _, v := range t.Sums {
			control = append(control, v.String())
		}
		line(control...)
	}
	if err := bw.Flush(); err != nil {
		return fmt.Errorf("could not write the DAT file: %w", err)
	}
	return nil
}
