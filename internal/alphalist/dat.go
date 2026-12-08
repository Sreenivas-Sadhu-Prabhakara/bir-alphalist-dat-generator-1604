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

// The DAT layout, one comma-separated record per line, CRLF line ends:
//
//	H<form>,<agent TIN>,<agent branch>,<return period>,<RDO>,"<agent name>"
//	D<schedule>,<form>,<agent TIN>,<agent branch>,<return period>,<seq>,<payee fields…>
//	C<schedule>,<form>,<agent TIN>,<agent branch>,<return period>,<totals…>
//
// One header, then for each schedule in order its detail lines followed by
// its control line. The return period is the last day of the taxable year,
// MM/DD/YYYY. Names are upper case and wrapped in double quotes; amounts have
// two decimals and no thousands separator. The detail field order for each
// form is in detail1604C and detail1604E below — the one place to change it
// if the BIR's Alphalist Data Entry module moves a column.

// ErrHasErrors is returned when asked to write a list that failed validation.
var ErrHasErrors = errors.New("the alphalist has errors; fix them before writing the DAT file")

// ReturnPeriod is 31 December of the taxable year.
func ReturnPeriod(year int) string {
	return DATDate(time.Date(year, 12, 31, 0, 0, 0, 0, time.UTC))
}

// FileName is <TIN><branch><MMDDYYYY><form>.DAT, the name the BIR module gives.
func FileName(form Form, a Agent) string {
	return a.TIN + a.Branch + strings.ReplaceAll(ReturnPeriod(a.Year), "/", "") + string(form) + ".DAT"
}

func quote(s string) string { return `"` + s + `"` }

func detail1604C(e Employee) []string {
	f := []string{
		e.TIN, e.Branch, quote(e.Last), quote(e.First), quote(e.Middle),
		DATDate(e.From), DATDate(e.To),
	}
	for _, v := range employeeAmounts(e) {
		f = append(f, v.String())
	}
	return append(f, yn(e.Substituted), yn(e.MWE))
}

func detail1604E(p Payee) []string {
	return []string{
		p.TIN, p.Branch, quote(p.RegName), quote(p.Last), quote(p.First), quote(p.Middle),
		p.ATC, p.Rate, p.Income.String(), p.Withheld.String(),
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
	line("H"+form, a.TIN, a.Branch, period, a.RDO, quote(a.Name))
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
