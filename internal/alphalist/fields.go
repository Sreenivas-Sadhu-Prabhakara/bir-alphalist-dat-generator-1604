package alphalist

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// SplitTIN reads a Taxpayer Identification Number as people write it —
// "123-456-789", "123 456 789 000", "123456789-00000" — and returns the nine
// digit TIN and any branch code typed after it.
func SplitTIN(s string) (tin, branch string, err error) {
	digits := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return r
		case r == '-' || r == ' ' || r == '.':
			return -1
		}
		return 'x'
	}, strings.TrimSpace(s))
	if strings.ContainsRune(digits, 'x') {
		return "", "", fmt.Errorf("TIN %q has characters other than digits and dashes", s)
	}
	switch {
	case digits == "":
		return "", "", fmt.Errorf("the TIN is blank")
	case len(digits) < 9:
		return "", "", fmt.Errorf("TIN %q has %d digits; a TIN has nine, plus an optional branch code", s, len(digits))
	case len(digits) > 14:
		return "", "", fmt.Errorf("TIN %q is too long", s)
	}
	tin, branch = digits[:9], digits[9:]
	if tin == "000000000" {
		return "", "", fmt.Errorf("TIN %q is all zeros", s)
	}
	return tin, branch, nil
}

// PadBranch left-pads a branch code with zeros to width; a head office is
// all zeros. A code longer than width is refused, never truncated.
func PadBranch(s string, width int) (string, error) {
	t := strings.TrimSpace(s)
	if !allDigits(t) && t != "" {
		return "", fmt.Errorf("branch code %q must be digits", s)
	}
	t = strings.TrimLeft(t, "0")
	if len(t) > width {
		return "", fmt.Errorf("branch code %q does not fit in %d digits", s, width)
	}
	return strings.Repeat("0", width-len(t)) + t, nil
}

// CleanName upper-cases a name, collapses spaces and makes it safe for a
// comma-separated line. It reports what it changed so nothing is altered
// silently. Ñ becomes N because the DAT is plain ASCII; any other non-ASCII
// letter is an error the owner must resolve.
func CleanName(s string) (name string, changes []string, err error) {
	t := strings.ToUpper(strings.Join(strings.Fields(s), " "))
	if strings.ContainsAny(t, "Ññ") {
		t = strings.NewReplacer("Ñ", "N", "ñ", "N").Replace(t)
		changes = append(changes, "Ñ written as N")
	}
	if strings.ContainsAny(t, ",\"") {
		t = strings.Join(strings.Fields(strings.NewReplacer(",", " ", "\"", " ").Replace(t)), " ")
		changes = append(changes, "commas and double quotes removed")
	}
	for _, r := range t {
		if r > 126 || r < 32 {
			return "", changes, fmt.Errorf("%q has the character %q, which the DAT file cannot carry; type it in plain letters", s, r)
		}
	}
	if len(t) > 50 {
		changes = append(changes, "longer than 50 characters — check the limit the BIR module accepts")
	}
	return t, changes, nil
}

var atcPattern = regexp.MustCompile(`^[A-Z]{2}[0-9]{3}$`)

// CleanATC normalises an alphanumeric tax code such as "wi 010" to "WI010".
func CleanATC(s string) (string, error) {
	t := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(s), " ", ""))
	if !atcPattern.MatchString(t) {
		return "", fmt.Errorf("ATC %q is not two letters and three digits (for example WI010)", s)
	}
	return t, nil
}

// ParseDate accepts 2025-03-01 or 03/01/2025 (month first, as the BIR writes
// dates). A blank cell returns the zero time.
func ParseDate(s string) (time.Time, error) {
	t := strings.TrimSpace(s)
	if t == "" {
		return time.Time{}, nil
	}
	for _, layout := range []string{"2006-01-02", "01/02/2006", "1/2/2006"} {
		if d, err := time.Parse(layout, t); err == nil {
			return d, nil
		}
	}
	return time.Time{}, fmt.Errorf("date %q is not YYYY-MM-DD or MM/DD/YYYY", s)
}

// DATDate writes a date the way the alphalist does: MM/DD/YYYY.
func DATDate(d time.Time) string { return d.Format("01/02/2006") }

// ParseYesNo reads Y/N, yes/no, true/false, 1/0; blank is no.
func ParseYesNo(s string) (bool, error) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "", "N", "NO", "FALSE", "0":
		return false, nil
	case "Y", "YES", "TRUE", "1":
		return true, nil
	}
	return false, fmt.Errorf("%q is not Y or N", s)
}
