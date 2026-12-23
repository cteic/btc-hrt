// Package textfmt holds the small formatting rules shared by the invoice and
// tx packages, so a headline reads the same whichever kind produced it.
//
// Money is formatted with integer maths only: no value ever goes through a
// float, so nothing is rounded.
package textfmt

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

// Group writes a whole number with a comma between each group of three
// digits: 1234567 becomes "1,234,567".
func Group(n uint64) string {
	digits := fmt.Sprintf("%d", n)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(d)
	}
	return b.String()
}

// GroupSigned is Group for a value that may be negative.
func GroupSigned(n int64) string {
	if n < 0 {
		// -n overflows for math.MinInt64, so go through uint64.
		return "-" + Group(uint64(-(n+1))+1) //nolint:gosec // n < 0, so -(n+1) is in [0, MaxInt64]
	}
	return Group(uint64(n))
}

// satsPerBTC is 10^8.
const satsPerBTC = 100_000_000

// BTC renders sats as an exact decimal number of bitcoin with no trailing
// zeros: 4410000000 becomes "44.1".
func BTC(sats uint64) string {
	whole := sats / satsPerBTC
	frac := strings.TrimRight(fmt.Sprintf("%08d", sats%satsPerBTC), "0")
	if frac == "" {
		return Group(whole)
	}
	return Group(whole) + "." + frac
}

// btcThreshold is the amount from which Amount switches from sats to BTC:
// 0.001 BTC. Below it, a BTC figure has too many leading zeros to read.
const btcThreshold = 100_000

// Amount picks the friendlier unit for a headline and stays exact: "44.1 BTC"
// for large values, "12,345 sats" for small ones.
func Amount(sats uint64) string {
	if sats >= btcThreshold {
		return BTC(sats) + " BTC"
	}
	return Group(sats) + " sats"
}

// Msat renders a millisatoshi amount in sats, keeping any remainder as an
// exact three-digit fraction: 967878534 becomes "967,878.534 sats".
func Msat(msat uint64) string {
	sats := Group(msat / 1000)
	if rest := msat % 1000; rest != 0 {
		frac := strings.TrimRight(fmt.Sprintf("%03d", rest), "0")
		return sats + "." + frac + " sats"
	}
	return sats + " sats"
}

// ShortHex keeps the first six and last four characters of a long hex
// string, so a node key reads as "03e715...d9ad". Short strings pass through.
func ShortHex(s string) string {
	const head, tail = 6, 4
	if len(s) <= head+tail+3 {
		return s
	}
	return s[:head] + "..." + s[len(s)-tail:]
}

// Date renders a day in the style "1 Jun 2017", in UTC.
func Date(t time.Time) string {
	return t.UTC().Format("2 Jan 2006")
}

// DateTime renders a moment in the style "1 Jun 2017, 10:57 UTC".
func DateTime(t time.Time) string {
	return t.UTC().Format("2 Jan 2006, 15:04 UTC")
}

// Quote prepares text from an invoice for a headline. The payee writes that
// text, so nothing in it may change how the rest of the line reads:
//
//   - control characters and line breaks become spaces, and runs of spaces
//     collapse;
//   - format characters (Unicode category Cf) are dropped. They are
//     invisible, and the bidirectional overrides among them, such as U+202E,
//     reorder the text that follows on screen;
//   - every quotation mark becomes an apostrophe, so the text cannot close
//     the quotes early and pose as part of the sentence;
//   - text longer than limit runes is cut with "...".
//
// The result is wrapped in double quotes.
func Quote(s string, limit int) string {
	cleaned := strings.Map(quoteRune, s)
	cleaned = strings.Join(strings.Fields(cleaned), " ")
	runes := []rune(cleaned)
	if len(runes) > limit {
		cleaned = strings.TrimRight(string(runes[:limit]), " ") + "..."
	}
	return `"` + cleaned + `"`
}

// quoteRune maps one rune of quoted text. A negative result drops the rune.
func quoteRune(r rune) rune {
	switch {
	case unicode.IsControl(r), unicode.IsSpace(r):
		return ' '
	case unicode.Is(unicode.Cf, r):
		return -1
	case unicode.Is(unicode.Quotation_Mark, r):
		return '\''
	default:
		return r
	}
}

// Plural renders a count with a noun, adding "s" unless the count is one:
// "1 input", "9 inputs".
func Plural(n int, noun string) string {
	if n < 0 {
		n = 0
	}
	if n == 1 {
		return "1 " + noun
	}
	return Group(uint64(n)) + " " + noun + "s"
}

// Sentence joins clauses with commas, capitalises the first letter and adds
// a full stop: ["replaceable", "segwit"] becomes "Replaceable, segwit.".
// An empty list gives an empty string.
func Sentence(clauses []string) string {
	if len(clauses) == 0 {
		return ""
	}
	joined := strings.Join(clauses, ", ")
	runes := []rune(joined)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes) + "."
}
