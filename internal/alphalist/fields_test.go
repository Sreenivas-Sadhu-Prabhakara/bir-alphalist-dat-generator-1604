package alphalist

import "testing"

func TestSplitTIN(t *testing.T) {
	cases := []struct{ in, tin, branch string }{
		{"123-456-789", "123456789", ""},
		{"123 456 789 000", "123456789", "000"},
		{"123456789-00002", "123456789", "00002"},
	}
	for _, c := range cases {
		tin, branch, err := SplitTIN(c.in)
		if err != nil || tin != c.tin || branch != c.branch {
			t.Errorf("SplitTIN(%q) = %q %q %v", c.in, tin, branch, err)
		}
	}
	for _, bad := range []string{"", "12345678", "000-000-000", "12345678X", "123456789012345"} {
		if _, _, err := SplitTIN(bad); err == nil {
			t.Errorf("SplitTIN(%q) accepted", bad)
		}
	}
}

func TestPadBranch(t *testing.T) {
	for in, want := range map[string]string{"": "0000", "0": "0000", "2": "0002", "00002": "0002", "123": "0123"} {
		if got, err := PadBranch(in, 4); err != nil || got != want {
			t.Errorf("PadBranch(%q) = %q %v, want %q", in, got, err, want)
		}
	}
	if _, err := PadBranch("12345", 4); err == nil {
		t.Error("five significant digits do not fit in four")
	}
	if _, err := PadBranch("A1", 4); err == nil {
		t.Error("letters accepted")
	}
}

func TestCleanName(t *testing.T) {
	got, changes, err := CleanName("  dela  peña ")
	if err != nil || got != "DELA PENA" || len(changes) != 1 {
		t.Errorf("CleanName = %q %v %v", got, changes, err)
	}
	got, changes, _ = CleanName(`ACME, Inc. "Main"`)
	if got != "ACME INC. MAIN" || len(changes) != 1 {
		t.Errorf("CleanName = %q %v", got, changes)
	}
	if _, _, err := CleanName("Zoë"); err == nil {
		t.Error("non-ASCII letter accepted")
	}
}

func TestCleanATCAndDates(t *testing.T) {
	if a, err := CleanATC(" wi 010 "); err != nil || a != "WI010" {
		t.Errorf("CleanATC = %q %v", a, err)
	}
	if _, err := CleanATC("W010"); err == nil {
		t.Error("bad ATC accepted")
	}
	for _, in := range []string{"2025-03-01", "03/01/2025", "3/1/2025"} {
		d, err := ParseDate(in)
		if err != nil || DATDate(d) != "03/01/2025" {
			t.Errorf("ParseDate(%q) = %v %v", in, d, err)
		}
	}
	if _, err := ParseDate("1 March 2025"); err == nil {
		t.Error("free-text date accepted")
	}
	if _, err := ParseYesNo("maybe"); err == nil {
		t.Error("maybe accepted")
	}
}
