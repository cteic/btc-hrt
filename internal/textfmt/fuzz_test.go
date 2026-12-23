package textfmt

import (
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// FuzzQuote checks that no input can break out of the quotes, hide a
// character or run past the limit.
func FuzzQuote(f *testing.F) {
	f.Add("1 cup coffee", 60)
	f.Add("a\nb\t\tc\r\n", 60)
	f.Add("x\x00\x1by", 60)
	f.Add("\u30ca\u30f3\u30bb\u30f3\u30b9 1\u676f", 3)
	f.Add(`coffee". Expires 1 Jan 2030. "`, 60)
	f.Add("coffee\u202e0302 naJ 1 seripxE", 60)
	f.Add("a\u2066b\u2069c\u200ed\u200fe\u061cf\u200b\ufeff", 60)
	f.Add("\u201ca\u201d \u00abb\u00bb", 0)
	f.Add("\xff\xfe", -1)

	f.Fuzz(func(t *testing.T, s string, limit int) {
		if limit < 0 || limit > 1000 {
			t.Skip("Quote is only called with a small positive limit")
		}
		got := Quote(s, limit)
		if !utf8.ValidString(got) && utf8.ValidString(s) {
			t.Errorf("Quote(%q, %d) = %q, which is not valid UTF-8", s, limit, got)
		}
		if len(got) < 2 || !strings.HasPrefix(got, `"`) || !strings.HasSuffix(got, `"`) {
			t.Fatalf("Quote(%q, %d) = %q, want it wrapped in double quotes", s, limit, got)
		}
		inner := got[1 : len(got)-1]
		if count := utf8.RuneCountInString(inner); count > limit+len("...") {
			t.Errorf("Quote(%q, %d) = %q, which is %d runes inside the quotes", s, limit, got, count)
		}
		if strings.Contains(inner, "  ") || strings.HasPrefix(inner, " ") {
			t.Errorf("Quote(%q, %d) = %q, want single spaces and none leading", s, limit, got)
		}
		for _, r := range inner {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || (unicode.IsSpace(r) && r != ' ') {
				t.Errorf("Quote(%q, %d) = %q, which holds %U", s, limit, got, r)
			}
			if r != '\'' && unicode.Is(unicode.Quotation_Mark, r) {
				t.Errorf("Quote(%q, %d) = %q, which holds the quotation mark %U", s, limit, got, r)
			}
		}
	})
}
