// Package alphalist turns a payroll or payee spreadsheet into the year-end
// alphalist a Philippine withholding agent attaches to BIR Form 1604-C
// (compensation) or BIR Form 1604-E (expanded withholding), written as the
// comma-separated .DAT file the BIR's Alphalist Data Entry module produces.
//
// Everything here is pure: no files, no network, no clock. Money is held in
// whole centavos so every total in the control record is exact.
package alphalist

import (
	"fmt"
	"strconv"
	"strings"
)

// Centavos is an amount of Philippine pesos in hundredths. It is never a float.
type Centavos int64

// ParseAmount reads "12,345.67", "₱12345.6", "PHP 100" or "" (zero). Commas
// and a peso sign are tolerated because spreadsheets add them; more than two
// decimal places is an error rather than a silent rounding.
func ParseAmount(s string) (Centavos, error) {
	t := strings.TrimSpace(s)
	t = strings.TrimPrefix(t, "₱")
	t = strings.TrimPrefix(strings.ToUpper(t), "PHP")
	t = strings.TrimSpace(strings.ReplaceAll(t, ",", ""))
	if t == "" || t == "-" {
		return 0, nil
	}
	neg := false
	if strings.HasPrefix(t, "(") && strings.HasSuffix(t, ")") { // accounting negative
		neg, t = true, t[1:len(t)-1]
	} else if strings.HasPrefix(t, "-") {
		neg, t = true, t[1:]
	}
	whole, frac, hasDot := strings.Cut(t, ".")
	if whole == "" {
		whole = "0"
	}
	if !allDigits(whole) || (hasDot && !allDigits(frac)) || (hasDot && frac == "") {
		return 0, fmt.Errorf("%q is not an amount", s)
	}
	if len(frac) > 2 {
		return 0, fmt.Errorf("%q has more than two decimal places", s)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	if len(whole) > 15 {
		return 0, fmt.Errorf("%q is too large", s)
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	v := Centavos(w*100 + f)
	if neg {
		v = -v
	}
	return v, nil
}

// String writes the plain DAT form: no thousands separator, two decimals.
func (c Centavos) String() string {
	sign := ""
	v := int64(c)
	if v < 0 {
		sign, v = "-", -v
	}
	return fmt.Sprintf("%s%d.%02d", sign, v/100, v%100)
}

// Peso writes the amount for people: ₱1,234,567.89.
func (c Centavos) Peso() string {
	s := c.String()
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return sign + "₱" + b.String() + "." + frac
}

// mulRate returns amount × rate, where rate is in hundredths of a percent
// (basis points), rounded half away from zero to the centavo.
func mulRate(amount Centavos, basisPoints int64) Centavos {
	p := int64(amount) * basisPoints
	q, r := p/10000, p%10000
	if r >= 5000 {
		q++
	} else if r <= -5000 {
		q--
	}
	return Centavos(q)
}

// ParseRate reads a percentage such as "1", "2.5" or "15%" into basis points.
func ParseRate(s string) (int64, error) {
	t := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "%"))
	if t == "" {
		return 0, fmt.Errorf("the rate is blank")
	}
	whole, frac, hasDot := strings.Cut(t, ".")
	if whole == "" {
		whole = "0"
	}
	if !allDigits(whole) || (hasDot && !allDigits(frac)) || len(frac) > 2 || len(whole) > 3 {
		return 0, fmt.Errorf("%q is not a percentage with at most two decimals", s)
	}
	for len(frac) < 2 {
		frac += "0"
	}
	w, _ := strconv.ParseInt(whole, 10, 64)
	f, _ := strconv.ParseInt(frac, 10, 64)
	bp := w*100 + f
	if bp > 10000 {
		return 0, fmt.Errorf("%q is more than 100%%", s)
	}
	return bp, nil
}

// FormatRate writes basis points back as a percentage without trailing zeros.
func FormatRate(bp int64) string {
	s := fmt.Sprintf("%d.%02d", bp/100, bp%100)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
