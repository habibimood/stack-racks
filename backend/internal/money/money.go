// Package money converts external decimal amounts into int64 cents without
// ever using floating point.
package money

import (
	"errors"
	"strings"
)

// maxIntegerDigits bounds the dollar part so the result fits in int64 with
// lots of headroom (15 digits = up to ~$999 trillion).
const maxIntegerDigits = 15

var ErrInvalidAmount = errors.New("invalid decimal amount")

// ParseCents converts a plain decimal string such as "12.34", "-0.5", or "7"
// to cents. Digits beyond the second decimal place are rounded half away from
// zero using exact string arithmetic, so a serialized float artifact such as
// "0.30000000000000004" becomes 30. Exponent forms ("1e3"), signs other than a
// single leading '-', and empty parts are rejected.
func ParseCents(s string) (int64, error) {
	if s == "" {
		return 0, ErrInvalidAmount
	}
	neg := false
	if s[0] == '-' {
		neg = true
		s = s[1:]
	}
	intPart, fracPart, hasDot := strings.Cut(s, ".")
	if intPart == "" || (hasDot && fracPart == "") {
		return 0, ErrInvalidAmount
	}
	if len(intPart) > maxIntegerDigits || !allDigits(intPart) || !allDigits(fracPart) {
		return 0, ErrInvalidAmount
	}

	var cents int64
	for _, c := range intPart {
		cents = cents*10 + int64(c-'0')
	}
	cents *= 100

	// Pad the fraction to at least 3 digits: two for cents, one for rounding.
	frac := fracPart + "000"
	cents += int64(frac[0]-'0')*10 + int64(frac[1]-'0')
	if frac[2] >= '5' {
		cents++
	}

	if neg {
		cents = -cents
	}
	return cents, nil
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
