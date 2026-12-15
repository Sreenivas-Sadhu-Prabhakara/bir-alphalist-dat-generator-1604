package alphalist

import (
	"errors"
	"strings"
	"testing"
)

func agent() Agent {
	return Agent{TIN: "111-222-333", Branch: "0", Name: "Sari-Sari Ventures, Inc.", Year: 2025}
}

func build(t *testing.T, form Form, csv string) *Result {
	t.Helper()
	r, err := Build(form, agent(), DefaultParams(), strings.NewReader(csv))
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return r
}

func dat(t *testing.T, r *Result) string {
	t.Helper()
	var b strings.Builder
	if err := WriteDAT(&b, r); err != nil {
		t.Fatalf("WriteDAT: %v (issues %+v)", err, r.Issues)
	}
	return b.String()
}

func levels(r *Result, level Level) []string {
	var out []string
	for _, i := range r.Issues {
		if i.Level == level {
			out = append(out, i.Field+": "+i.Message)
		}
	}
	return out
}

func TestTemplatesBuildCleanly(t *testing.T) {
	for _, f := range []Form{Form1604C, Form1604E} {
		r := build(t, f, Template(f))
		if !r.OK() {
			t.Errorf("%s template has errors: %v", f, levels(r, Error))
		}
		// the only warning is the agent name losing its comma
		if w := levels(r, Warning); len(w) != 1 || !strings.HasPrefix(w[0], "agent.name") {
			t.Errorf("%s template warnings: %v", f, w)
		}
	}
}

func Test1604CGolden(t *testing.T) {
	csv := Template(Form1604C) +
		"1,444555666,,Reyes,Ana,,03/16/2025,2025-08-31,150000,12500,,6000,,131500,,,,,,,N,N\r\n"
	r := build(t, Form1604C, csv)
	got := dat(t, r)
	// Field for field, RMC No. 61-2024 Annex "A", 1604C - SCHEDULE 1:
	// a 4-field header, 49-field details, a 36-field control.
	want := strings.Join([]string{
		`H1604C,111222333,0000,12/31/2025`,
		`D1,1604C,111222333,0000,12/31/2025,1,123456789,0000,"DELA CRUZ","JUAN","SANTOS",,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,01/01/2025,12/31/2025,0.00,0.00,40000.00,10000.00,18000.00,0.00,68000.00,452000.00,0.00,0.00,452000.00,520000.00,452000.00,32900.00,0.00,30150.00,2750.00,0.00,32900.00,,,,Y,0.00`,
		`D1,1604C,111222333,0000,12/31/2025,2,444555666,0000,"REYES","ANA",,,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,03/16/2025,08/31/2025,0.00,0.00,12500.00,0.00,6000.00,0.00,18500.00,131500.00,0.00,0.00,131500.00,150000.00,131500.00,0.00,0.00,0.00,0.00,0.00,0.00,,,,N,0.00`,
		`C1,1604C,111222333,0000,12/31/2025,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,0.00,52500.00,10000.00,24000.00,0.00,86500.00,583500.00,0.00,0.00,583500.00,670000.00,583500.00,32900.00,0.00,30150.00,2750.00,0.00,32900.00,0.00`,
	}, "\r\n") + "\r\n"
	if got != want {
		t.Errorf("DAT mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
	if r.FileName != "111222333000012312025"+"1604C.DAT" {
		t.Errorf("file name %s", r.FileName)
	}
	// the only warning is the agent name losing its comma
	if w := levels(r, Warning); len(w) != 1 {
		t.Errorf("warnings: %v", w)
	}
}

func Test1604EGolden(t *testing.T) {
	csv := "TIN,Registered Name,Last Name,First Name,ATC,Rate,Income Payment,Tax Withheld,Notes\n" +
		"987-654-321-0002,Acme Trading Inc,,,WC158,1,\"150,000.00\",,paid quarterly\n" +
		"222333444,,Santos,Maria,WI010,5,80000,4000\n" +
		"555666777,Big Hardware,,,wc158,1,12345,123.45\n"
	r := build(t, Form1604E, csv)
	got := dat(t, r)
	// Field for field, RMC No. 61-2024 Annex "A", 1604E - SCHEDULE 3: D3 not
	// D1, INCOME_PAYMENT before TAX_RATE, the rate to the mask 9(2).99, and a
	// control carrying only the tax-withheld total.
	want := strings.Join([]string{
		`H1604E,111222333,0000,12/31/2025`,
		`D3,1604E,111222333,0000,12/31/2025,1,987654321,0002,"ACME TRADING INC",,,,WC158,150000.00,1.00,1500.00`,
		`D3,1604E,111222333,0000,12/31/2025,2,222333444,0000,,"SANTOS","MARIA",,WI010,80000.00,5.00,4000.00`,
		`D3,1604E,111222333,0000,12/31/2025,3,555666777,0000,"BIG HARDWARE",,,,WC158,12345.00,1.00,123.45`,
		`C3,1604E,111222333,0000,12/31/2025,5623.45`,
	}, "\r\n") + "\r\n"
	if got != want {
		t.Errorf("DAT mismatch\n got:\n%s\nwant:\n%s", got, want)
	}
	w := levels(r, Warning)
	if len(w) != 2 || !strings.Contains(strings.Join(w, "|"), "notes") {
		t.Errorf("want warnings for the ignored notes column and the agent comma, got %v", w)
	}
}

func Test1604CReconciliationErrors(t *testing.T) {
	head := strings.Join(Columns[Form1604C], ",") + "\n"
	cases := []struct {
		name, row, field string
	}{
		{"gross does not add up", "1,123456789,,A,B,,,,999,0,0,0,0,100,0,0,,,,,N,N", "gross_compensation"},
		{"13th month over ceiling", "1,123456789,,A,B,,,,,95000,0,0,0,0,0,0,,,,,N,N", "nontaxable_13th_month"},
		{"date outside the year", "1,123456789,,A,B,,2024-12-01,,,0,0,0,0,100,0,0,,,,,N,N", "employed_from"},
		{"ends before it starts", "1,123456789,,A,B,,2025-06-01,2025-05-01,,0,0,0,0,100,0,0,,,,,N,N", "employed_to"},
		{"refund larger than withheld", "1,123456789,,A,B,,,,,0,0,0,0,100,0,0,,1,0,5,N,N", "over_withheld_refunded"},
		{"no first name", "1,123456789,,A,,,,,,0,0,0,0,100,0,0,,,,,N,N", "last_name"},
		{"bad yes/no", "1,123456789,,A,B,,,,,0,0,0,0,100,0,0,,,,,maybe,N", "substituted_filing"},
		{"bad schedule", "x,123456789,,A,B,,,,,0,0,0,0,100,0,0,,,,,N,N", "schedule"},
		{"negative", "1,123456789,,A,B,,,,,0,0,0,0,-100,0,0,,,,,N,N", "taxable_basic"},
	}
	for _, c := range cases {
		r := build(t, Form1604C, head+c.row+"\n")
		found := false
		for _, i := range r.Issues {
			if i.Level == Error && i.Field == c.field && i.Line == 2 {
				found = true
			}
		}
		if !found {
			t.Errorf("%s: no error on %s; issues %+v", c.name, c.field, r.Issues)
		}
		if err := WriteDAT(&strings.Builder{}, r); !errors.Is(err, ErrHasErrors) {
			t.Errorf("%s: WriteDAT wrote a file with errors", c.name)
		}
	}
}

func Test1604CWarnings(t *testing.T) {
	head := strings.Join(Columns[Form1604C], ",") + "\n"
	// tax due typed wrong, under-withheld, substituted filing for a part-year employee
	r := build(t, Form1604C, head+"1,123456789,,A,B,,2025-02-01,,,0,0,0,0,452000,0,0,30000,20000,0,0,Y,N\n")
	if !r.OK() {
		t.Fatalf("errors: %v", levels(r, Error))
	}
	joined := strings.Join(levels(r, Warning), "|")
	for _, want := range []string{"tax_due:", "under-withheld by ₱10,000.00", "substituted_filing:"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing warning %q in %s", want, joined)
		}
	}
	if e := r.Employees[0]; e.ComputedTax != 32_900*peso || e.TaxDue != 30_000*peso {
		t.Errorf("computed %s, due %s", e.ComputedTax.Peso(), e.TaxDue.Peso())
	}
}

func TestDuplicatesAndAgent(t *testing.T) {
	head := strings.Join(Columns[Form1604C], ",") + "\n"
	row := "1,123456789,,A,B,,,,,0,0,0,0,100,0,0,,,,,N,N\n"
	r := build(t, Form1604C, head+row+row)
	if r.Errors != 1 || r.Issues[len(r.Issues)-1].Line != 3 {
		t.Errorf("duplicate TIN: %+v", r.Issues)
	}
	// RMC 61-2024 Annex "A" lays Schedule 2 out as its own record, so a row
	// filed under it is refused rather than written in the Schedule 1 shape.
	r = build(t, Form1604C, head+"2"+row[1:])
	if r.OK() || !strings.Contains(strings.Join(levels(r, Error), "|"), "not one this tool writes") {
		t.Errorf("schedule 2 should be refused: %v", levels(r, Error))
	}

	bad := Agent{TIN: "12", Branch: "99999", Name: "", Year: 2010}
	r, err := Build(Form1604E, bad, DefaultParams(), strings.NewReader("tin,atc,rate,income_payment\n"))
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]bool{}
	for _, i := range r.Issues {
		if i.Level == Error {
			fields[i.Field] = true
		}
	}
	for _, f := range []string{"agent.tin", "agent.branch", "agent.name", "agent.year", ""} {
		if !fields[f] {
			t.Errorf("no agent error on %q: %+v", f, r.Issues)
		}
	}
	if r.FileName != "" {
		t.Errorf("file name for a bad agent: %s", r.FileName)
	}
}

func Test1604EErrors(t *testing.T) {
	head := "tin,registered_name,last_name,first_name,atc,rate,income_payment,tax_withheld\n"
	cases := map[string]string{
		"both names":      "123456789,ACME,Cruz,Juan,WC158,1,100,1",
		"no name":         "123456789,,,,WC158,1,100,1",
		"half individual": "123456789,,Cruz,,WC158,1,100,1",
		"bad ATC":         "123456789,ACME,,,158,1,100,1",
		"bad rate":        "123456789,ACME,,,WC158,abc,100,1",
		"bad TIN":         "1234,ACME,,,WC158,1,100,1",
		"bad amount":      "123456789,ACME,,,WC158,1,1.234,1",
	}
	for name, row := range cases {
		if r := build(t, Form1604E, head+row+"\n"); r.OK() {
			t.Errorf("%s: no error", name)
		}
	}
	r := build(t, Form1604E, head+"123456789,ACME,,,WC158,1,100,1\n123456789,ACME,,,WC158,1,50,0.50\n")
	if !r.OK() || !strings.Contains(strings.Join(levels(r, Warning), "|"), "already on line 2") {
		t.Errorf("duplicate payee/ATC should warn: %+v", r.Issues)
	}
}

func TestBuildRefusesUnreadableInput(t *testing.T) {
	if _, err := Build(Form1604E, agent(), DefaultParams(), strings.NewReader("")); err == nil {
		t.Error("empty CSV accepted")
	}
	if _, err := Build(Form1604E, agent(), DefaultParams(), strings.NewReader("tin,rate\n")); err == nil {
		t.Error("missing required columns accepted")
	}
	if _, err := Build(Form1604E, agent(), DefaultParams(), strings.NewReader("tin,atc,rate,income_payment\n\"bad\n")); err == nil {
		t.Error("broken quoting accepted")
	}
	p := DefaultParams()
	p.BranchWidth = 9
	if _, err := Build(Form1604E, agent(), p, strings.NewReader(Template(Form1604E))); err == nil {
		t.Error("branch width 9 accepted")
	}
	p = DefaultParams()
	p.BranchWidth = 5
	r, _ := Build(Form1604E, agent(), p, strings.NewReader(Template(Form1604E)))
	if r.Agent.Branch != "00000" || r.Payees[0].Branch != "00000" {
		t.Errorf("width 5 branches: %s %s", r.Agent.Branch, r.Payees[0].Branch)
	}
}

func TestParseForm(t *testing.T) {
	for in, want := range map[string]Form{"1604-C": Form1604C, "1604c": Form1604C, "E": Form1604E, "1604 E": Form1604E} {
		if f, err := ParseForm(in); err != nil || f != want {
			t.Errorf("ParseForm(%q) = %s %v", in, f, err)
		}
	}
	if _, err := ParseForm("2316"); err == nil {
		t.Error("2316 accepted")
	}
}

// TestOfficialRecordShape pins the record shapes published in RMC No. 61-2024
// Annex "A", sheet "FILE STRUCTURES": the header is four fields and carries no
// RDO code or registered name, a 1604-C detail is D1 with 49 fields against a
// 36-field C1, and a 1604-E detail is D3 with 16 fields against a 6-field C3.
// These counts are the whole point of the layout — a row of the wrong length is
// rejected by the BIR's validation module whatever is in it.
func TestOfficialRecordShape(t *testing.T) {
	for _, c := range []struct {
		form                  Form
		csv                   string
		detail, control       string
		detailLen, controlLen int
	}{
		{Form1604C, Template(Form1604C), "D1,1604C,", "C1,1604C,", 49, 36},
		{Form1604E, Template(Form1604E), "D3,1604E,", "C3,1604E,", 16, 6},
	} {
		lines := strings.Split(strings.TrimSuffix(dat(t, build(t, c.form, c.csv)), "\r\n"), "\r\n")
		if len(lines) != 3 {
			t.Fatalf("%s: %d records, want header + detail + control", c.form, len(lines))
		}
		header, detail, control := lines[0], lines[1], lines[2]
		if n := strings.Count(header, ",") + 1; n != 4 {
			t.Errorf("%s header has %d fields, want 4: %s", c.form, n, header)
		}
		if want := "H" + string(c.form) + ",111222333,0000,12/31/2025"; header != want {
			t.Errorf("%s header %q, want %q", c.form, header, want)
		}
		if !strings.HasPrefix(detail, c.detail) {
			t.Errorf("%s detail starts %q, want %q", c.form, detail[:9], c.detail)
		}
		if n := strings.Count(detail, ",") + 1; n != c.detailLen {
			t.Errorf("%s detail has %d fields, want %d: %s", c.form, n, c.detailLen, detail)
		}
		if !strings.HasPrefix(control, c.control) {
			t.Errorf("%s control starts %q, want %q", c.form, control[:9], c.control)
		}
		if n := strings.Count(control, ",") + 1; n != c.controlLen {
			t.Errorf("%s control has %d fields, want %d: %s", c.form, n, c.controlLen, control)
		}
	}

	// The control record totals the detail columns it sits under, so the two
	// lists must stay the same length.
	if len(EmployeeAmountNames) != len(employeeAmounts(Employee{})) {
		t.Errorf("%d labels for %d control sums", len(EmployeeAmountNames), len(employeeAmounts(Employee{})))
	}
}
