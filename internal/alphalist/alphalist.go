package alphalist

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Form is the annual information return the alphalist is attached to.
type Form string

const (
	Form1604C Form = "1604C" // compensation paid to employees
	Form1604E Form = "1604E" // income payments subject to expanded withholding
)

// ParseForm accepts "1604-C", "1604c", "C" and the like.
func ParseForm(s string) (Form, error) {
	t := strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(s))
	switch t {
	case "1604C", "C":
		return Form1604C, nil
	case "1604E", "E":
		return Form1604E, nil
	}
	return "", fmt.Errorf("form %q is neither 1604-C nor 1604-E", s)
}

// Agent is the withholding agent filing the return. The registered name is
// checked and reported but is not written to the DAT file: the annual
// alphalist header carries only the TIN, the branch code and the return period.
type Agent struct {
	TIN    string `json:"tin"`
	Branch string `json:"branch"`
	Name   string `json:"name"`
	Year   int    `json:"year"`
}

// Params are the settings the BIR can change. Each has a default the tool
// ships with and is shown to the owner as "check current rules". The schedule
// number is not among them: RMC No. 61-2024 Annex "A" gives each schedule its
// own field layout, so it follows from the form (see Schedule).
type Params struct {
	// BranchWidth is how many digits a branch code takes in the DAT file.
	BranchWidth int `json:"branchWidth"`
	// ThirteenthMonthCeiling is the most of the 13th month pay and other
	// benefits that is excluded from gross income (₱90,000 under TRAIN).
	ThirteenthMonthCeiling Centavos `json:"thirteenthMonthCeiling"`
}

// DefaultParams are the values the tool ships with.
func DefaultParams() Params {
	return Params{BranchWidth: 4, ThirteenthMonthCeiling: 90_000 * peso}
}

// Level says whether an issue stops the file being written.
type Level string

const (
	Error   Level = "error"
	Warning Level = "warning"
)

// Issue is one finding on one CSV line (Line 0 means the return as a whole).
type Issue struct {
	Line    int    `json:"line"`
	Field   string `json:"field,omitempty"`
	Level   Level  `json:"level"`
	Message string `json:"message"`
}

// Employee is one line of a 1604-C alphalist, the figures off the employee's
// BIR Form 2316.
type Employee struct {
	Line        int       `json:"line"`
	Schedule    int       `json:"schedule"`
	Seq         int       `json:"seq"`
	TIN         string    `json:"tin"`
	Branch      string    `json:"branch"`
	Last        string    `json:"lastName"`
	First       string    `json:"firstName"`
	Middle      string    `json:"middleName"`
	From        time.Time `json:"from"`
	To          time.Time `json:"to"`
	Gross       Centavos  `json:"gross"`
	NT13th      Centavos  `json:"nt13thMonth"`
	NTDeMinimis Centavos  `json:"ntDeMinimis"`
	NTContrib   Centavos  `json:"ntContributions"`
	NTOther     Centavos  `json:"ntOther"`
	NTTotal     Centavos  `json:"ntTotal"`
	TXBasic     Centavos  `json:"txBasic"`
	TX13th      Centavos  `json:"tx13thMonth"`
	TXOther     Centavos  `json:"txOther"`
	TXTotal     Centavos  `json:"txTotal"`
	TaxDue      Centavos  `json:"taxDue"`
	ComputedTax Centavos  `json:"computedTax"`
	WHJanNov    Centavos  `json:"withheldJanNov"`
	WHDec       Centavos  `json:"withheldDecember"`
	Refunded    Centavos  `json:"overWithheldRefunded"`
	WHAdjusted  Centavos  `json:"withheldAdjusted"`
	Substituted bool      `json:"substitutedFiling"`
	MWE         bool      `json:"minimumWageEarner"`
}

// Payee is one line of a 1604-E alphalist: one payee under one ATC.
type Payee struct {
	Line     int      `json:"line"`
	Schedule int      `json:"schedule"`
	Seq      int      `json:"seq"`
	TIN      string   `json:"tin"`
	Branch   string   `json:"branch"`
	RegName  string   `json:"registeredName"`
	Last     string   `json:"lastName"`
	First    string   `json:"firstName"`
	Middle   string   `json:"middleName"`
	ATC      string   `json:"atc"`
	RateBP   int64    `json:"rateBasisPoints"`
	Rate     string   `json:"rate"`
	Income   Centavos `json:"income"`
	Withheld Centavos `json:"withheld"`
	Expected Centavos `json:"expected"`
}

// Totals is the control record of one schedule.
type Totals struct {
	Schedule int `json:"schedule"`
	Rows     int `json:"rows"`
	// Sums is in the order of the schedule's amount columns in the DAT file.
	Sums []Centavos `json:"sums"`
}

// Result is a validated alphalist ready to be written, or the reasons it is not.
type Result struct {
	Form      Form       `json:"form"`
	Agent     Agent      `json:"agent"`
	Params    Params     `json:"params"`
	Employees []Employee `json:"employees,omitempty"`
	Payees    []Payee    `json:"payees,omitempty"`
	Totals    []Totals   `json:"totals"`
	Issues    []Issue    `json:"issues"`
	FileName  string     `json:"fileName"`
	Errors    int        `json:"errors"`
	Warnings  int        `json:"warnings"`
}

// OK is true when nothing stops the DAT file being written.
func (r *Result) OK() bool { return r.Errors == 0 }

func (r *Result) add(line int, field string, level Level, format string, a ...any) {
	r.Issues = append(r.Issues, Issue{Line: line, Field: field, Level: level, Message: fmt.Sprintf(format, a...)})
	if level == Error {
		r.Errors++
	} else {
		r.Warnings++
	}
}

// Columns lists the CSV columns each form reads, in template order.
var Columns = map[Form][]string{
	Form1604C: {
		"schedule", "tin", "branch", "last_name", "first_name", "middle_name",
		"employed_from", "employed_to", "gross_compensation",
		"nontaxable_13th_month", "nontaxable_de_minimis", "nontaxable_contributions", "nontaxable_other",
		"taxable_basic", "taxable_13th_month", "taxable_other",
		"tax_due", "withheld_jan_nov", "withheld_december", "over_withheld_refunded",
		"substituted_filing", "minimum_wage_earner",
	},
	Form1604E: {
		"schedule", "tin", "branch", "registered_name", "last_name", "first_name", "middle_name",
		"atc", "rate", "income_payment", "tax_withheld",
	},
}

var required = map[Form][]string{
	Form1604C: {"tin", "last_name", "first_name"},
	Form1604E: {"tin", "atc", "rate", "income_payment"},
}

// Template is a header line and one example row for a form, for people to
// fill in a spreadsheet.
func Template(f Form) string {
	example := map[Form]string{
		Form1604C: "1,123-456-789,0000,DELA CRUZ,JUAN,SANTOS,2025-01-01,2025-12-31,520000.00,40000.00,10000.00,18000.00,0,452000.00,0,0,32900.00,30150.00,2750.00,0,Y,N",
		Form1604E: "3,987-654-321,0000,ACME TRADING INC,,,,WC158,1,150000.00,1500.00",
	}
	return strings.Join(Columns[f], ",") + "\r\n" + example[f] + "\r\n"
}

// Build reads the CSV and returns every row checked and every total added.
// It only returns an error when the input cannot be read at all; everything
// else — a bad TIN, a tax figure that does not reconcile — is an Issue.
func Build(form Form, agent Agent, params Params, in io.Reader) (*Result, error) {
	if params.BranchWidth < 3 || params.BranchWidth > 5 {
		return nil, fmt.Errorf("branch code width %d: use 3, 4 or 5", params.BranchWidth)
	}
	r := &Result{Form: form, Agent: agent, Params: params, Issues: []Issue{}, Totals: []Totals{}}
	r.checkAgent()

	cr := csv.NewReader(in)
	cr.FieldsPerRecord = -1
	cr.TrimLeadingSpace = true
	header, err := cr.Read()
	if errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("the CSV is empty; it needs a header line")
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the CSV header: %w", err)
	}
	index := map[string]int{}
	known := map[string]bool{}
	for _, c := range Columns[form] {
		known[c] = true
	}
	for i, h := range header {
		key := strings.ToLower(strings.Join(strings.Fields(strings.TrimPrefix(h, "\ufeff")), "_"))
		if !known[key] {
			if key != "" {
				r.add(1, key, Warning, "column %q is not used by the %s alphalist and was ignored", h, form)
			}
			continue
		}
		index[key] = i
	}
	for _, c := range required[form] {
		if _, ok := index[c]; !ok {
			return nil, fmt.Errorf("the CSV has no %q column; download the %s template to see the columns", c, form)
		}
	}

	line := 1
	for {
		rec, err := cr.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line++
		if err != nil {
			return nil, fmt.Errorf("CSV line %d: %w", line, err)
		}
		row := cells{rec: rec, index: index}
		if row.blank() {
			continue
		}
		if form == Form1604C {
			r.addEmployee(line, row)
		} else {
			r.addPayee(line, row)
		}
	}
	if len(r.Employees)+len(r.Payees) == 0 {
		r.add(0, "", Error, "the CSV has no data rows")
	}
	r.number()
	r.total()
	if r.Agent.Year >= 1900 && len(r.Agent.TIN) == 9 {
		r.FileName = FileName(form, r.Agent)
	}
	return r, nil
}

type cells struct {
	rec   []string
	index map[string]int
}

func (c cells) get(name string) string {
	i, ok := c.index[name]
	if !ok || i >= len(c.rec) {
		return ""
	}
	return strings.TrimSpace(c.rec[i])
}

func (c cells) blank() bool {
	for _, v := range c.rec {
		if strings.TrimSpace(v) != "" {
			return false
		}
	}
	return true
}

func (r *Result) checkAgent() {
	a := &r.Agent
	tin, branch, err := SplitTIN(a.TIN)
	if err != nil {
		r.add(0, "agent.tin", Error, "withholding agent: %v", err)
	} else {
		a.TIN = tin
		if a.Branch == "" {
			a.Branch = branch
		}
	}
	if b, err := PadBranch(a.Branch, r.Params.BranchWidth); err != nil {
		r.add(0, "agent.branch", Error, "withholding agent: %v", err)
	} else {
		a.Branch = b
	}
	if r.Params.BranchWidth != 4 {
		r.add(0, "params.branchWidth", Warning,
			"branch codes are being written %d digits wide; RMC No. 61-2024 Annex \"A\" gives BRANCH_CODE as four digits and the BIR module writes four — check current rules",
			r.Params.BranchWidth)
	}
	if name, changes, err := CleanName(a.Name); err != nil {
		r.add(0, "agent.name", Error, "withholding agent name: %v", err)
	} else {
		a.Name = name
		for _, c := range changes {
			r.add(0, "agent.name", Warning, "withholding agent name: %s", c)
		}
	}
	if a.Name == "" {
		r.add(0, "agent.name", Error, "the withholding agent's registered name is blank")
	}
	if a.Year < 2018 || a.Year > 2100 {
		r.add(0, "agent.year", Error, "year %d: this tool covers taxable years from 2018", a.Year)
	}
}

// amount reads one money cell, recording an error and returning zero if bad.
func (r *Result) amount(line int, row cells, field string) Centavos {
	v, err := ParseAmount(row.get(field))
	if err != nil {
		r.add(line, field, Error, "%v", err)
		return 0
	}
	if v < 0 {
		r.add(line, field, Error, "%s is negative; the alphalist carries no negative amounts", field)
		return 0
	}
	return v
}

// schedule checks a row's schedule column against the one schedule this tool
// writes for the form. The number is not a free choice: it is field 1 of every
// detail record and it decides how many fields follow.
func (r *Result) schedule(line int, row cells) int {
	want := Schedule(r.Form)
	switch s := row.get("schedule"); {
	case s == "", s == strconv.Itoa(want):
	default:
		r.add(line, "schedule", Error,
			"schedule %q is not one this tool writes. RMC No. 61-2024 Annex \"A\" gives every schedule its own field layout: %s. Leave the column blank or enter %d, and put the rest into the BIR's Alphalist Data Entry module",
			s, officialSchedules[r.Form], want)
	}
	return want
}

func (r *Result) party(line int, row cells) (tin, branch string) {
	tin, typed, err := SplitTIN(row.get("tin"))
	if err != nil {
		r.add(line, "tin", Error, "%v", err)
	}
	if b := row.get("branch"); b != "" {
		typed = b
	}
	branch, err = PadBranch(typed, r.Params.BranchWidth)
	if err != nil {
		r.add(line, "branch", Error, "%v", err)
	}
	return tin, branch
}

func (r *Result) name(line int, row cells, field string) string {
	n, changes, err := CleanName(row.get(field))
	if err != nil {
		r.add(line, field, Error, "%v", err)
	}
	for _, c := range changes {
		r.add(line, field, Warning, "%s", c)
	}
	return n
}

// number gives each row its sequence number within its schedule, in the order
// the rows came in, and flags a TIN listed twice in one schedule.
func (r *Result) number() {
	seq := map[int]int{}
	seen := map[string]int{}
	for i := range r.Employees {
		e := &r.Employees[i]
		seq[e.Schedule]++
		e.Seq = seq[e.Schedule]
		key := fmt.Sprintf("%d/%s%s", e.Schedule, e.TIN, e.Branch)
		if prev, dup := seen[key]; dup && e.TIN != "" {
			r.add(e.Line, "tin", Error, "TIN %s is already on line %d of schedule %d; one employee is one line — combine them", e.TIN, prev, e.Schedule)
		}
		seen[key] = e.Line
	}
	for i := range r.Payees {
		p := &r.Payees[i]
		seq[p.Schedule]++
		p.Seq = seq[p.Schedule]
		key := fmt.Sprintf("%d/%s%s/%s", p.Schedule, p.TIN, p.Branch, p.ATC)
		if prev, dup := seen[key]; dup && p.TIN != "" {
			r.add(p.Line, "atc", Warning, "TIN %s under %s is already on line %d; payments to one payee under one ATC are normally one line", p.TIN, p.ATC, prev)
		}
		seen[key] = p.Line
	}
}

// total adds up every schedule's amount columns for its control record.
func (r *Result) total() {
	by := map[int]*Totals{}
	get := func(s, n int) *Totals {
		if by[s] == nil {
			by[s] = &Totals{Schedule: s, Sums: make([]Centavos, n)}
		}
		return by[s]
	}
	for _, e := range r.Employees {
		t := get(e.Schedule, len(employeeAmounts(e)))
		t.Rows++
		for i, v := range employeeAmounts(e) {
			t.Sums[i] += v
		}
	}
	for _, p := range r.Payees {
		// C3 carries one money column, ACTUAL_AMT_WTHLD.
		t := get(p.Schedule, 1)
		t.Rows++
		t.Sums[0] += p.Withheld
	}
	for _, t := range by {
		r.Totals = append(r.Totals, *t)
	}
	sort.Slice(r.Totals, func(i, j int) bool { return r.Totals[i].Schedule < r.Totals[j].Schedule })
}
