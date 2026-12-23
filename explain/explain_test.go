package explain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cteic/btc-hrt/invoice"
	"github.com/cteic/btc-hrt/tx"
)

// From BOLT 11 "Examples": "Please send $30 for coffee beans ...".
const coffeeInvoice = "lnbc25m1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5vdhkven9v5sxyetpdeessp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9q5sqqqqqqqqqqqqqqqqsgq2a25dxl5hrntdtn6zvydt7d66hyzsyhqs4wdynavys42xgl6sgx9c4g7me86a27t07mdtfry458rtjr0v92cnmswpsjscgt2vcse3sgpz3uapa"

// From the BIP 143 "P2SH-P2WPKH" example.
const segwitTx = "01000000000101db6b1b20aa0fd7b23880be2ecbd4a98130974cf4748fb66092ac4d3ceb1a5477010000001716001479091972186c449eb1ded22b78e40d009bdf0089feffffff02b8b4eb0b000000001976a914a457b684d7f0d539a46a45bbc043f35b59d0d96388ac0008af2f000000001976a914fd270b1ee6abcaea97fea7ad0402e8bd8ad6d77c88ac02473044022047ac8e878352d3ebbde1c94ce3a10d057c24175747116f8288e5d794d12d482f0220217f36a485cae903c713331d877c1f64677e3622ad4010726870540656fe9dcb012103ad1d8e89212f0b92c74d23bb710c00662ad1470198ac48c43f7d6f93a2a2687392040000"

// now is the fixed clock the tests pass as Options.Now.
func now() time.Time { return time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC) }

func TestExplainDetectsKind(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  Kind
	}{
		{"invoice", coffeeInvoice, KindInvoice},
		{"invoice with whitespace", "  \n" + coffeeInvoice + "\n", KindInvoice},
		{"lightning URI", "lightning:" + coffeeInvoice, KindInvoice},
		{"upper-case invoice", strings.ToUpper(coffeeInvoice), KindInvoice},
		{"upper-case lightning URI, as in a QR code", "LIGHTNING:" + strings.ToUpper(coffeeInvoice), KindInvoice},
		{"transaction hex", segwitTx, KindTransaction},
		{"upper-case transaction hex", strings.ToUpper(segwitTx), KindTransaction},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Explain(tc.input, Options{Now: now()})
			if err != nil {
				t.Fatalf("Explain: %v", err)
			}
			if got.Kind != tc.want {
				t.Errorf("Kind = %q, want %q", got.Kind, tc.want)
			}
			if _, err := got.Text(); err != nil {
				t.Errorf("Text: %v", err)
			}
		})
	}
}

func TestExplainRejectsBadInput(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		opts     Options
		wantErr  error
		wantHint string
	}{
		{"empty", "   ", Options{}, ErrEmptyInput, ""},
		{"address", "bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4", Options{}, ErrUnrecognised, "Bitcoin address"},
		{"BOLT 12 offer", "lno1qcp4256ypq", Options{}, ErrUnrecognised, "BOLT 12"},
		{"LNURL", "LNURL1DP68GURN8GHJ7", Options{}, ErrUnrecognised, "LNURL"},
		{"odd hex", "abc", Options{}, ErrUnrecognised, "even number"},
		{"short hex", "abcd", Options{}, ErrUnrecognised, "too short"},
		{"prose", "send me some sats", Options{}, ErrUnrecognised, "want a BOLT 11"},
		{"broken invoice", coffeeInvoice[:len(coffeeInvoice)-1] + "q", Options{Now: now()}, invoice.ErrInvalidInvoice, "checksum"},
		{"truncated tx", segwitTx[:200], Options{Now: now()}, tx.ErrInvalidTx, ""},
		{"bad network", segwitTx, Options{Network: "mainet", Now: now()}, tx.ErrUnknownNetwork, "mainet"},
		{"invoice without Now", coffeeInvoice, Options{}, ErrMissingNow, "Now"},
		{"transaction without Now", segwitTx, Options{}, ErrMissingNow, "locktime"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Explain(tc.input, tc.opts)
			if err == nil {
				t.Fatalf("Explain succeeded with kind %q, want error", got.Kind)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want errors.Is %v", err, tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantHint) {
				t.Errorf("err = %q, want it to mention %q", err, tc.wantHint)
			}
		})
	}
}

func TestResultMarshalsToJSON(t *testing.T) {
	tests := []struct {
		name  string
		input string
		keys  []string
	}{
		{"invoice", coffeeInvoice, []string{`"kind":"invoice"`, `"headline":"Pay 2,500,000 sats to 03e715...d9ad for \"coffee beans\". Expired 1 Jun 2017."`, `"amount_msat":2500000000`, `"expired":true`, `"description":"coffee beans"`}},
		{"transaction", segwitTx, []string{`"kind":"transaction"`, `"headline":"Moves 9.999966 BTC from 1 input to 2 outputs. Segwit, locktime at block 1,170."`, `"locktime_status":"height"`, `"txid":"ef48d9d0f595052e0f8cdcf825f7a5e50b6a388a81f206f3f4846e5ecd7a0c23"`, `"vsize":170`}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Explain(tc.input, Options{Now: now()})
			if err != nil {
				t.Fatalf("Explain: %v", err)
			}
			b, err := json.Marshal(r)
			if err != nil {
				t.Fatalf("json.Marshal: %v", err)
			}
			for _, k := range tc.keys {
				if !strings.Contains(string(b), k) {
					t.Errorf("JSON missing %s:\n%s", k, b)
				}
			}
		})
	}
}

func TestTextRejectsMismatchedResult(t *testing.T) {
	r := &Result{Kind: KindInvoice}
	if _, err := r.Text(); err == nil {
		t.Fatal("Text succeeded on a result with no summary, want error")
	}
}

func TestExplainRefusesInputOverTheLimit(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"hex", strings.Repeat("00", MaxInputBytes/2+1)},
		{"invoice prefix", "lnbc" + strings.Repeat("q", MaxInputBytes)},
		{"prose", strings.Repeat("a ", MaxInputBytes)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Explain(tc.input, Options{Now: now()})
			if !errors.Is(err, ErrInputTooLong) {
				t.Fatalf("Explain(%d bytes) = %v, %v, want errors.Is %v", len(tc.input), got, err, ErrInputTooLong)
			}
		})
	}
}

func TestExplainReadsInputAtTheLimit(t *testing.T) {
	// Padding does not count: only the trimmed input is measured.
	padded := strings.Repeat(" ", MaxInputBytes) + coffeeInvoice + strings.Repeat("\n", MaxInputBytes)
	if _, err := Explain(padded, Options{Now: now()}); err != nil {
		t.Errorf("Explain(padded invoice) error = %v, want nil", err)
	}
	// Exactly at the limit the input is read, and fails for what it is.
	_, err := Explain(strings.Repeat("00", MaxInputBytes/2), Options{Now: now()})
	if !errors.Is(err, tx.ErrInvalidTx) {
		t.Errorf("Explain(%d bytes of hex) error = %v, want errors.Is %v", MaxInputBytes, err, tx.ErrInvalidTx)
	}
}
