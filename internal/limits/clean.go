package limits

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// maxName caps an account id or label, in characters.
const maxName = 60

// clean makes a name safe to hand to a model: escape sequences are removed,
// control, format and line separator characters become spaces, runs of spaces
// collapse, and the result is cut to max characters.
func clean(s string, max int) string {
	s = strings.ToValidUTF8(ansi.Strip(s), "")
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp) {
			return ' '
		}
		return r
	}, s)
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > max {
		s = string([]rune(s)[:max])
	}
	return strings.TrimSpace(s)
}

// NoEmail keeps an email address out of what is printed: a value with an at
// sign is cut there, and one that starts with it becomes "account".
func NoEmail(s string) string {
	if i := strings.Index(s, "@"); i >= 0 {
		s = strings.TrimSpace(s[:i])
		if s == "" {
			return "account"
		}
	}
	return s
}
