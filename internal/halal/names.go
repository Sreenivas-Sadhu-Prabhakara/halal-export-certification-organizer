package halal

import (
	"strings"
	"unicode"
)

// Key is a name with case, spaces and punctuation removed, so "Chicken
// Sausage", "chicken-sausage" and "CHICKEN SAUSAGE." are one product.
func Key(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(name) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// LookAlike reports two different keys where one holds the other, such as
// "chickensausage" and "chickensausages", or "beefcubes" and "frozenbeefcubes".
// It is shown beside a result it could have changed, never used to merge.
func LookAlike(a, b string) bool {
	a, b = Key(a), Key(b)
	if a == "" || b == "" || a == b {
		return false
	}
	short, long := a, b
	if len(short) > len(long) {
		short, long = long, short
	}
	return len(short) >= 4 && strings.Contains(long, short)
}
