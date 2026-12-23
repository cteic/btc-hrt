package wasmcall

import (
	"slices"
	"strings"
	"testing"
)

// FuzzExplain runs the whole JavaScript-facing call on arbitrary input and
// options text. The envelope must always be well formed, and no input may
// reach a panic, which Guard would report as the internal code.
func FuzzExplain(f *testing.F) {
	inputs := []string{
		coffeeInvoice, fallbackInvoice, routeHintInvoice, donationInvoice,
		"LIGHTNING:" + strings.ToUpper(coffeeInvoice),
		coffeeInvoice[:len(coffeeInvoice)-1] + "q",
		segwitTx, relativeLockTx, negativeOutputTx, segwitTx[:120],
		"  ", "hello", "lno1qcp4256ypq",
	}
	options := []string{
		nowJSON,
		`{"nowUnix": 1, "network": "mainnet"}`,
		`{"nowUnix": 1496314658, "network": "regtest"}`,
		`{"nowUnix": 1, "network": "moon"}`,
		`{"nowUnix": -62135596800}`,
		`{"nowUnix": 1.5}`,
		`{}`,
		`[1]`,
		``,
	}
	for i, input := range inputs {
		f.Add(input, options[i%len(options)])
	}
	for _, text := range options {
		f.Add(segwitTx, text)
	}

	f.Fuzz(func(t *testing.T, input, optionsJSON string) {
		envelope := Guard(func() map[string]any { return Explain(input, optionsJSON) })
		switch envelope["ok"] {
		case true:
			value, ok := envelope["value"].(map[string]any)
			if !ok {
				t.Fatalf("Explain(%q, %q) value = %#v, want an object", input, optionsJSON, envelope["value"])
			}
			if headline, ok := value["headline"].(string); !ok || headline == "" {
				t.Errorf("Explain(%q, %q) headline = %#v, want text", input, optionsJSON, value["headline"])
			}
		case false:
			checkFailure(t, envelope, input, optionsJSON)
		default:
			t.Fatalf("Explain(%q, %q) ok = %#v, want a boolean", input, optionsJSON, envelope["ok"])
		}
	})
}

func checkFailure(t *testing.T, envelope map[string]any, input, optionsJSON string) {
	t.Helper()
	detail, ok := envelope["error"].(map[string]any)
	if !ok {
		t.Fatalf("Explain(%q, %q) error = %#v, want an object", input, optionsJSON, envelope["error"])
	}
	code, ok := detail["code"].(string)
	if !ok || !slices.Contains(Codes(), Code(code)) {
		t.Errorf("Explain(%q, %q) code = %#v, want one of Codes()", input, optionsJSON, detail["code"])
	}
	if code == string(CodeInternal) {
		t.Errorf("Explain(%q, %q) hit an internal error: %v", input, optionsJSON, detail["message"])
	}
	if message, ok := detail["message"].(string); !ok || message == "" {
		t.Errorf("Explain(%q, %q) message = %#v, want text", input, optionsJSON, detail["message"])
	}
}
