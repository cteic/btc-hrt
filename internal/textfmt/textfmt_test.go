package textfmt

import (
	"math"
	"testing"
	"time"
	"unicode"
)

func TestGroup(t *testing.T) {
	tests := []struct {
		n    uint64
		want string
	}{
		{0, "0"},
		{999, "999"},
		{1000, "1,000"},
		{250000, "250,000"},
		{1234567, "1,234,567"},
		{math.MaxUint64, "18,446,744,073,709,551,615"},
	}
	for _, tc := range tests {
		if got := Group(tc.n); got != tc.want {
			t.Errorf("Group(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestGroupSigned(t *testing.T) {
	tests := []struct {
		n    int64
		want string
	}{
		{-1, "-1"},
		{-1234, "-1,234"},
		{math.MinInt64, "-9,223,372,036,854,775,808"},
		{42, "42"},
	}
	for _, tc := range tests {
		if got := GroupSigned(tc.n); got != tc.want {
			t.Errorf("GroupSigned(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

func TestAmount(t *testing.T) {
	tests := []struct {
		sats uint64
		want string
	}{
		{0, "0 sats"},
		{546, "546 sats"},
		{99_999, "99,999 sats"},
		{100_000, "0.001 BTC"},
		{4_410_000_000, "44.1 BTC"},
		{999_996_600, "9.999966 BTC"},
		{2_100_000_000_000_000, "21,000,000 BTC"},
		{100_000_001, "1.00000001 BTC"},
	}
	for _, tc := range tests {
		if got := Amount(tc.sats); got != tc.want {
			t.Errorf("Amount(%d) = %q, want %q", tc.sats, got, tc.want)
		}
	}
}

func TestMsat(t *testing.T) {
	tests := []struct {
		msat uint64
		want string
	}{
		{0, "0 sats"},
		{250_000_000, "250,000 sats"},
		{967_878_534, "967,878.534 sats"},
		{1_500, "1.5 sats"},
		{1, "0.001 sats"},
	}
	for _, tc := range tests {
		if got := Msat(tc.msat); got != tc.want {
			t.Errorf("Msat(%d) = %q, want %q", tc.msat, got, tc.want)
		}
	}
}

func TestShortHex(t *testing.T) {
	tests := []struct{ in, want string }{
		{"03e7156ae33b0a208d0744199163177e909e80176e55d97a2f221ede0f934dd9ad", "03e715...d9ad"},
		{"abcd", "abcd"},
		{"0123456789abc", "0123456789abc"},
	}
	for _, tc := range tests {
		if got := ShortHex(tc.in); got != tc.want {
			t.Errorf("ShortHex(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestDates(t *testing.T) {
	at := time.Date(2017, 6, 1, 10, 57, 38, 0, time.UTC)
	if got := Date(at); got != "1 Jun 2017" {
		t.Errorf("Date = %q", got)
	}
	if got := DateTime(at); got != "1 Jun 2017, 10:57 UTC" {
		t.Errorf("DateTime = %q", got)
	}
	// A time in another zone is shown in UTC.
	dublinSummer := time.FixedZone("IST", 3600)
	if got := DateTime(at.In(dublinSummer)); got != "1 Jun 2017, 10:57 UTC" {
		t.Errorf("DateTime in another zone = %q", got)
	}
}

func TestQuote(t *testing.T) {
	tests := []struct {
		name string
		in   string
		max  int
		want string
	}{
		{"plain", "1 cup coffee", 80, `"1 cup coffee"`},
		{"line breaks and tabs", "a\nb\t\tc\r\n", 80, `"a b c"`},
		{"control characters", "x\x00\x1by", 80, `"x y"`},
		{"cut at max runes", "abcdefghij", 4, `"abcd..."`},
		{"multi-byte runes are not split", "ナンセンス 1杯", 3, `"ナンセ..."`},
		{"no trailing space before the ellipsis", "ab cd", 3, `"ab..."`},
		{"double quotes cannot close the quote", `coffee". Expires 1 Jan 2030. "`, 80, `"coffee'. Expires 1 Jan 2030. '"`},
		{"curly and angle quotes", "\u201ca\u201d \u00abb\u00bb \uff02c\uff02", 80, `"'a' 'b' 'c'"`},
		{"apostrophe is kept", "don't", 80, `"don't"`},
		{"right-to-left override is dropped", "coffee\u202e0302 naJ 1 seripxE", 80, `"coffee0302 naJ 1 seripxE"`},
		{"bidi isolates and marks are dropped", "a\u2066b\u2069c\u200ed\u200fe\u061cf", 80, `"abcdef"`},
		{"zero-width characters are dropped", "pay\u200bpal\u200d\ufeff", 80, `"paypal"`},
		{"dropped characters do not count towards the limit", "\u202eabcd", 4, `"abcd"`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := Quote(tc.in, tc.max); got != tc.want {
				t.Errorf("Quote(%q, %d) = %s, want %s", tc.in, tc.max, got, tc.want)
			}
		})
	}
}

func TestPluralAndSentence(t *testing.T) {
	if got := Plural(1, "input"); got != "1 input" {
		t.Errorf("Plural(1) = %q", got)
	}
	if got := Plural(1200, "output"); got != "1,200 outputs" {
		t.Errorf("Plural(1200) = %q", got)
	}
	if got := Sentence([]string{"replaceable", "segwit"}); got != "Replaceable, segwit." {
		t.Errorf("Sentence = %q", got)
	}
	if got := Sentence(nil); got != "" {
		t.Errorf("Sentence(nil) = %q", got)
	}
}

func TestQuoteLeavesNothingThatRewritesTheLine(t *testing.T) {
	hostile := "a\"b\u201cc\u201dd\u202ee\u2067f\u200bg\x00h\u2028i\u0085j"
	got := Quote(hostile, 80)
	inner := got[1 : len(got)-1]
	for _, r := range inner {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || (r != '\'' && unicode.Is(unicode.Quotation_Mark, r)) {
			t.Errorf("Quote(%q) = %q, which still holds %U", hostile, got, r)
		}
	}
	if want := `"a'b'c'defg h i j"`; got != want {
		t.Errorf("Quote(%q) = %s, want %s", hostile, got, want)
	}
}
