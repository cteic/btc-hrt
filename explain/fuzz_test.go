package explain

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode"
)

// FuzzExplain feeds Explain arbitrary text, seeded with the inputs the table
// tests use. It checks detection, the result's shape and the headline.
func FuzzExplain(f *testing.F) {
	seeds := []string{
		coffeeInvoice,
		"  \n" + coffeeInvoice + "\n",
		"lightning:" + coffeeInvoice,
		"LIGHTNING:" + strings.ToUpper(coffeeInvoice),
		strings.ToUpper(coffeeInvoice),
		coffeeInvoice[:len(coffeeInvoice)-1] + "q",
		segwitTx,
		strings.ToUpper(segwitTx),
		segwitTx[:200],
		"   ",
		"bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4",
		"lno1qcp4256ypq",
		"LNURL1DP68GURN8GHJ7",
		"abc",
		"abcd",
		"send me some sats",
	}
	networks := []string{"", "mainnet", "testnet", "signet", "regtest", "mainet"}
	for _, seed := range seeds {
		f.Add(seed, uint8(0))
	}
	f.Add(segwitTx, uint8(3))
	f.Add(segwitTx, uint8(5))

	f.Fuzz(func(t *testing.T, input string, pick uint8) {
		opts := Options{Network: networks[int(pick)%len(networks)], Now: now()}
		r, err := Explain(input, opts)
		if err != nil {
			if r != nil {
				t.Errorf("Explain(%q) = %+v with error %v, want a nil result", input, r, err)
			}
			if err.Error() == "" {
				t.Errorf("Explain(%q) returned an error with no message", input)
			}
			return
		}
		if len(strings.TrimSpace(input)) > MaxInputBytes {
			t.Errorf("Explain read %d bytes, over the limit of %d", len(input), MaxInputBytes)
		}
		checkResult(t, r)
	})
}

// checkResult holds the properties every result must have.
func checkResult(t *testing.T, r *Result) {
	t.Helper()
	switch r.Kind {
	case KindInvoice:
		if r.Invoice == nil || r.Transaction != nil {
			t.Fatalf("Kind = %q but Invoice = %v, Transaction = %v", r.Kind, r.Invoice, r.Transaction)
		}
	case KindTransaction:
		if r.Transaction == nil || r.Invoice != nil {
			t.Fatalf("Kind = %q but Invoice = %v, Transaction = %v", r.Kind, r.Invoice, r.Transaction)
		}
	default:
		t.Fatalf("Kind = %q, want invoice or transaction", r.Kind)
	}
	if quotes := strings.Count(r.Headline, `"`); r.Headline == "" || (quotes != 0 && quotes != 2) {
		t.Errorf("Headline = %q with %d double quotes, want text with none or one pair", r.Headline, quotes)
	}
	for _, c := range r.Headline {
		if unicode.IsControl(c) || unicode.Is(unicode.Cf, c) {
			t.Errorf("Headline = %q holds %U", r.Headline, c)
		}
	}
	if _, err := r.Text(); err != nil {
		t.Errorf("Text() error = %v", err)
	}
	if _, err := json.Marshal(r); err != nil {
		t.Errorf("json.Marshal(Result) error = %v", err)
	}
}
