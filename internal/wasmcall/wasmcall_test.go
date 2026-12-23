package wasmcall

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cteic/btc-hrt/explain"
	"github.com/cteic/btc-hrt/invoice"
	"github.com/cteic/btc-hrt/tx"
)

// The BOLT 11 "coffee beans" example (25 mBTC, mainnet).
const coffeeInvoice = "lnbc25m1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5vdhkven9v5sxyetpdeessp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9q5sqqqqqqqqqqqqqqqqsgq2a25dxl5hrntdtn6zvydt7d66hyzsyhqs4wdynavys42xgl6sgx9c4g7me86a27t07mdtfry458rtjr0v92cnmswpsjscgt2vcse3sgpz3uapa"

// BIP 143's signed P2SH-P2WPKH example.
const segwitTx = "01000000000101db6b1b20aa0fd7b23880be2ecbd4a98130974cf4748fb66092ac4d3ceb1a5477010000001716001479091972186c449eb1ded22b78e40d009bdf0089feffffff02b8b4eb0b000000001976a914a457b684d7f0d539a46a45bbc043f35b59d0d96388ac0008af2f000000001976a914fd270b1ee6abcaea97fea7ad0402e8bd8ad6d77c88ac02473044022047ac8e878352d3ebbde1c94ce3a10d057c24175747116f8288e5d794d12d482f0220217f36a485cae903c713331d877c1f64677e3622ad4010726870540656fe9dcb012103ad1d8e89212f0b92c74d23bb710c00662ad1470198ac48c43f7d6f93a2a2687392040000"

// negativeOutputTx has one input and one output worth -1 sats.
const negativeOutputTx = "020000000100000000000000000000000000000000000000000000000000000000000000000000000000ffffffff01ffffffffffffffff015100000000"

const nowJSON = `{"nowUnix": 1764000000}`

func TestCodeFor(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want Code
	}{
		{name: "empty", err: explain.ErrEmptyInput, want: CodeEmptyInput},
		{name: "unrecognised", err: fmt.Errorf("%w: hint", explain.ErrUnrecognised), want: CodeUnrecognised},
		{name: "input too long", err: fmt.Errorf("%w: 900000 bytes", explain.ErrInputTooLong), want: CodeInputTooLong},
		{name: "missing now", err: explain.ErrMissingNow, want: CodeMissingNow},
		{name: "invalid invoice", err: fmt.Errorf("%w (mainnet): %w", invoice.ErrInvalidInvoice, errors.New("bad checksum")), want: CodeInvalidInvoice},
		{name: "invoice network", err: invoice.ErrUnknownNetwork, want: CodeUnknownNetwork},
		{name: "tx network", err: fmt.Errorf("%w %q", tx.ErrUnknownNetwork, "moon"), want: CodeUnknownNetwork},
		{name: "not hex", err: fmt.Errorf("%w: odd length", tx.ErrNotHex), want: CodeNotHex},
		{name: "invalid tx", err: fmt.Errorf("%w: unexpected EOF", tx.ErrInvalidTx), want: CodeInvalidTx},
		{name: "bad argument", err: ErrBadArgument, want: CodeBadArgument},
		{name: "out of range", err: ErrOutOfRange, want: CodeOutOfRange},
		{name: "unknown error", err: errors.New("boom"), want: CodeInternal},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			if got := CodeFor(test.err); got != test.want {
				t.Errorf("CodeFor(%v) = %q, want %q", test.err, got, test.want)
			}
		})
	}
}

func TestParseOptions(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		text    string
		want    explain.Options
		wantErr bool
	}{
		{name: "now only", text: `{"nowUnix": 1700000000}`, want: explain.Options{Now: time.Unix(1700000000, 0).UTC()}},
		{name: "now and network", text: `{"nowUnix": 0, "network": "regtest"}`, want: explain.Options{Network: "regtest", Now: time.Unix(0, 0).UTC()}},
		{name: "empty network passes through", text: `{"nowUnix": 5, "network": ""}`, want: explain.Options{Now: time.Unix(5, 0).UTC()}},
		{name: "missing now", text: `{"network": "mainnet"}`, wantErr: true},
		{name: "fractional now", text: `{"nowUnix": 1.5}`, wantErr: true},
		{name: "now beyond safe integer", text: `{"nowUnix": 9007199254740992}`, wantErr: true},
		{name: "now as string", text: `{"nowUnix": "1700000000"}`, wantErr: true},
		{name: "network as number", text: `{"nowUnix": 1, "network": 3}`, wantErr: true},
		{name: "unknown field", text: `{"nowUnix": 1, "netwrok": "regtest"}`, wantErr: true}, //nolint:misspell // the misspelling is the case under test
		{name: "not an object", text: `[1]`, wantErr: true},
		{name: "null", text: `null`, wantErr: true},
		{name: "empty text", text: ``, wantErr: true},
		{name: "trailing data", text: `{"nowUnix": 1} {}`, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := ParseOptions(test.text)
			if test.wantErr {
				if !errors.Is(err, ErrBadArgument) {
					t.Fatalf("ParseOptions(%q) error = %v, want ErrBadArgument", test.text, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseOptions(%q) error = %v", test.text, err)
			}
			if got.Network != test.want.Network || !got.Now.Equal(test.want.Now) {
				t.Errorf("ParseOptions(%q) = %+v, want %+v", test.text, got, test.want)
			}
		})
	}
}

func TestExplainInvoiceEnvelope(t *testing.T) {
	t.Parallel()
	envelope := Explain(coffeeInvoice, nowJSON)
	value := successValue(t, envelope)
	if value["kind"] != "invoice" {
		t.Fatalf("kind = %v, want invoice", value["kind"])
	}
	inv := object(t, value, "invoice")
	checks := map[string]any{
		"network":        "mainnet",
		"amount_msat":    "2500000000",
		"description":    "coffee beans",
		"expired":        true,
		"expiry_seconds": float64(3600),
		"payment_hash":   "0001020304050607080900010203040506070809000102030405060708090102",
	}
	for key, want := range checks {
		if got := inv[key]; got != want {
			t.Errorf("invoice.%s = %#v, want %#v", key, got, want)
		}
	}
}

func TestExplainTransactionEnvelope(t *testing.T) {
	t.Parallel()
	value := successValue(t, Explain(segwitTx, `{"nowUnix": 1, "network": "mainnet"}`))
	if want := "Moves 9.999966 BTC from 1 input to 2 outputs. Segwit, locktime at block 1,170."; value["headline"] != want {
		t.Errorf("headline = %#v, want %q", value["headline"], want)
	}
	transaction := object(t, value, "transaction")
	checks := map[string]any{
		"txid":            "ef48d9d0f595052e0f8cdcf825f7a5e50b6a388a81f206f3f4846e5ecd7a0c23",
		"total_out_sats":  "999996600",
		"locktime":        float64(1170),
		"locktime_status": "height",
		"coinbase":        false,
		"segwit":          true,
	}
	for key, want := range checks {
		if got := transaction[key]; got != want {
			t.Errorf("transaction.%s = %#v, want %#v", key, got, want)
		}
	}
	outputs, ok := transaction["outputs"].([]any)
	if !ok || len(outputs) != 2 {
		t.Fatalf("outputs = %#v, want two items", transaction["outputs"])
	}
	first, ok := outputs[0].(map[string]any)
	if !ok || first["value_sats"] != "199996600" {
		t.Errorf("outputs[0] = %#v, want value_sats \"199996600\"", outputs[0])
	}
}

func TestExplainFailures(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		input   string
		options string
		want    Code
	}{
		{name: "empty", input: "  ", options: nowJSON, want: CodeEmptyInput},
		{name: "unrecognised", input: "hello", options: nowJSON, want: CodeUnrecognised},
		{name: "invoice with broken checksum", input: coffeeInvoice[:len(coffeeInvoice)-1] + "q", options: nowJSON, want: CodeInvalidInvoice},
		{name: "truncated tx", input: segwitTx[:120], options: nowJSON, want: CodeInvalidTx},
		{name: "input over the limit", input: strings.Repeat("00", explain.MaxInputBytes/2+1), options: nowJSON, want: CodeInputTooLong},
		{name: "tx with a negative output", input: negativeOutputTx, options: nowJSON, want: CodeInvalidTx},
		{name: "unknown network", input: segwitTx, options: `{"nowUnix": 1, "network": "moon"}`, want: CodeUnknownNetwork},
		{name: "bad options", input: segwitTx, options: `{}`, want: CodeBadArgument},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			envelope := Explain(test.input, test.options)
			if envelope["ok"] != false {
				t.Fatalf("ok = %v, want false; envelope %#v", envelope["ok"], envelope)
			}
			detail := object(t, envelope, "error")
			if detail["code"] != string(test.want) {
				t.Errorf("code = %v, want %q (message %v)", detail["code"], test.want, detail["message"])
			}
			if message, ok := detail["message"].(string); !ok || message == "" {
				t.Errorf("message = %#v, want a non-empty string", detail["message"])
			}
		})
	}
}

func TestConvertNumbers(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		key     string
		number  string
		want    any
		wantErr bool
	}{
		{name: "amount above 2^53 stays exact", key: "amount_msat", number: "18446744073709551615", want: "18446744073709551615"},
		{name: "negative output value", key: "value_sats", number: "-1", want: "-1"},
		{name: "small count", key: "vsize", number: "170", want: float64(170)},
		{name: "largest safe integer", key: "expiry_seconds", number: "9007199254740991", want: float64(9007199254740991)},
		{name: "unsafe integer", key: "expiry_seconds", number: "9007199254740992", wantErr: true},
		{name: "fraction", key: "weight", number: "1.5", wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			tree := map[string]any{"outer": []any{map[string]any{test.key: json.Number(test.number)}}}
			got, err := convert(tree, "")
			if test.wantErr {
				if !errors.Is(err, ErrOutOfRange) {
					t.Fatalf("convert error = %v, want ErrOutOfRange", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("convert error = %v", err)
			}
			if leaf := leafOf(t, got, test.key); leaf != test.want {
				t.Errorf("convert(%s: %s) = %#v, want %#v", test.key, test.number, leaf, test.want)
			}
		})
	}
}

func TestGuardRecoversPanic(t *testing.T) {
	t.Parallel()
	envelope := Guard(func() map[string]any { panic("kaboom") })
	detail := object(t, envelope, "error")
	if detail["code"] != string(CodeInternal) || detail["message"] != "panic: kaboom" {
		t.Errorf("error = %#v, want internal panic: kaboom", detail)
	}
	ok := Guard(func() map[string]any { return Success("fine") })
	if ok["ok"] != true || ok["value"] != "fine" {
		t.Errorf("Guard passthrough = %#v", ok)
	}
}

func successValue(t *testing.T, envelope map[string]any) map[string]any {
	t.Helper()
	if envelope["ok"] != true {
		t.Fatalf("ok = %v, want true; envelope %#v", envelope["ok"], envelope)
	}
	return object(t, envelope, "value")
}

func object(t *testing.T, parent map[string]any, key string) map[string]any {
	t.Helper()
	child, ok := parent[key].(map[string]any)
	if !ok {
		t.Fatalf("%s = %#v, want an object", key, parent[key])
	}
	return child
}

// leafOf digs the converted value back out of the {"outer": [{key: value}]}
// tree TestConvertNumbers builds.
func leafOf(t *testing.T, tree any, key string) any {
	t.Helper()
	root, ok := tree.(map[string]any)
	if !ok {
		t.Fatalf("convert returned %#v, want an object", tree)
	}
	outer, ok := root["outer"].([]any)
	if !ok || len(outer) != 1 {
		t.Fatalf("outer = %#v, want one item", root["outer"])
	}
	return object(t, map[string]any{"item": outer[0]}, "item")[key]
}

func TestCheckInputLength(t *testing.T) {
	t.Parallel()
	if err := CheckInputLength(explain.MaxInputBytes); err != nil {
		t.Errorf("CheckInputLength(%d) = %v, want nil", explain.MaxInputBytes, err)
	}
	err := CheckInputLength(explain.MaxInputBytes + 1)
	if got := CodeFor(err); err == nil || got != CodeInputTooLong {
		t.Errorf("CheckInputLength(%d) = %v with code %q, want code %q", explain.MaxInputBytes+1, err, got, CodeInputTooLong)
	}
}
