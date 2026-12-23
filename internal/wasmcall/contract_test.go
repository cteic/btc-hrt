package wasmcall

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cteic/btc-hrt/explain"
)

// contractPath is the golden file the npm package's tests read. It records
// the shape of the result envelope, the error codes and real envelopes for
// known inputs, so the TypeScript types cannot drift from the Go structs.
//
// Regenerate it after changing a result struct or an error code:
//
//	UPDATE_CONTRACT=1 go test ./internal/wasmcall -run TestContract
const contractPath = "testdata/contract.json"

// The BOLT 11 testnet vector with a P2PKH fallback address and a
// description hash instead of a description.
const fallbackInvoice = "lntb20m1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygshp58yjmdan79s6qqdhdzgynm4zwqd5d7xmw5fk98klysy043l2ahrqspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqfpp3x9et2e20v6pu37c5d9vax37wxq72un989qrsgqdj545axuxtnfemtpwkc45hx9d2ft7x04mt8q7y6t0k2dge9e7h8kpy9p34ytyslj3yu569aalz2xdk8xkd7ltxqld94u8h2esmsmacgpghe9k8"

// The BOLT 11 mainnet vector with route hints and a fallback address.
const routeHintInvoice = "lnbc20m1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqhp58yjmdan79s6qqdhdzgynm4zwqd5d7xmw5fk98klysy043l2ahrqsfpp3qjmp7lwpagxun9pygexvgpjdc4jdj85fr9yq20q82gphp2nflc7jtzrcazrra7wwgzxqc8u7754cdlpfrmccae92qgzqvzq2ps8pqqqqqqpqqqqq9qqqvpeuqafqxu92d8lr6fvg0r5gv0heeeqgcrqlnm6jhphu9y00rrhy4grqszsvpcgpy9qqqqqqgqqqqq7qqzq9qrsgqdfjcdk6w3ak5pca9hwfwfh63zrrz06wwfya0ydlzpgzxkn5xagsqz7x9j4jwe7yj7vaf2k9lqsdk45kts2fd0fkr28am0u4w95tt2nsq76cqw0"

// The BOLT 11 "donation" vector: no amount, so the payer chooses.
const donationInvoice = "lnbc1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdpl2pkx2ctnv5sxxmmwwd5kgetjypeh2ursdae8g6twvus8g6rfwvs8qun0dfjkxaq9qrsgq357wnc5r2ueh7ck6q93dj32dlqnls087fxdwk8qakdyafkq3yap9us6v52vjjsrvywa6rt52cm9r9zqt8r2t7mlcwspyetp5h2tztugp9lfyql"

// A version 2 transaction with a BIP 68 relative timelock of 144 blocks on
// its one input, built for this test: one P2WPKH output of 50,000 sats.
const relativeLockTx = "02000000" + // version 2
	"01" + "1111111111111111111111111111111111111111111111111111111111111111" + "00000000" + // one input, outpoint
	"00" + "90000000" + // empty scriptSig, sequence 144 (relative, blocks)
	"01" + "50c3000000000000" + // one output of 50,000 sats
	"16" + "0014" + "0102030405060708090a0b0c0d0e0f1011121314" + // P2WPKH
	"00000000" // locktime 0

// yearOneUnix is time.Time{} as Unix seconds. A caller that passes it makes
// Options.Now the zero time, which explain rejects as missing.
const yearOneUnix = -62135596800

// contractSample is one input run through Explain, with its envelope.
type contractSample struct {
	Name     string         `json:"name"`
	Input    string         `json:"input"`
	Options  map[string]any `json:"options"`
	Envelope map[string]any `json:"envelope"`
}

// contractField is one JSON field of a result object.
type contractField struct {
	Name string `json:"name"`
	// Type is string, boolean, integer, decimal (an integer sent as a
	// decimal string), timestamp, object or array.
	Type string `json:"type"`
	// Ref names the object type of an object field, or of an array's items.
	Ref      string `json:"ref,omitempty"`
	Optional bool   `json:"optional"`
}

// contract is the whole golden file.
type contract struct {
	Comment string                     `json:"comment"`
	Root    string                     `json:"root"`
	Objects map[string][]contractField `json:"objects"`
	Codes   []Code                     `json:"codes"`
	Samples []contractSample           `json:"samples"`
}

func TestContract(t *testing.T) {
	t.Parallel()
	got := buildContract(t)
	data, err := json.MarshalIndent(got, "", "  ")
	if err != nil {
		t.Fatalf("json.MarshalIndent(contract) error = %v", err)
	}
	data = append(data, '\n')

	if os.Getenv("UPDATE_CONTRACT") == "1" {
		if err = os.MkdirAll(filepath.Dir(contractPath), 0o750); err != nil {
			t.Fatalf("os.MkdirAll(%q) error = %v", filepath.Dir(contractPath), err)
		}
		if err = os.WriteFile(contractPath, data, 0o600); err != nil {
			t.Fatalf("os.WriteFile(%q) error = %v", contractPath, err)
		}
		return
	}
	want, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatalf("os.ReadFile(%q) error = %v; run UPDATE_CONTRACT=1 go test ./internal/wasmcall -run TestContract", contractPath, err)
	}
	if !bytes.Equal(data, want) {
		t.Errorf("%s is stale: the result structs, codes or samples changed. Run UPDATE_CONTRACT=1 go test ./internal/wasmcall -run TestContract, then update the npm package's types and guard until its contract test passes.", contractPath)
	}
}

func TestContractSamplesCoverEveryField(t *testing.T) {
	t.Parallel()
	c := buildContract(t)
	seen := map[string]bool{}
	for _, sample := range c.Samples {
		if value, ok := sample.Envelope["value"]; ok {
			collectPaths(value, c.Root, c.Objects, seen)
		}
	}
	for object, fields := range c.Objects {
		for _, field := range fields {
			if path := object + "." + field.Name; !seen[path] {
				t.Errorf("no success sample sets %s; add an input that does", path)
			}
		}
	}
}

func TestContractSamplesCoverReachableCodes(t *testing.T) {
	t.Parallel()
	c := buildContract(t)
	seen := map[string]bool{}
	for _, sample := range c.Samples {
		if detail, ok := sample.Envelope["error"].(map[string]any); ok {
			if code, ok := detail["code"].(string); ok {
				seen[code] = true
			}
		}
	}
	// Explain cannot return these through the JavaScript boundary: hex is
	// checked before parsing, every integer in a real result fits, and a
	// panic needs a bug.
	unreachable := []Code{CodeNotHex, CodeOutOfRange, CodeInternal}
	// A sample for this code would add 800 kB of input to the golden file.
	// TestExplainFailures covers it here, and the npm package's integration
	// test covers it through the built module.
	tooLargeToSample := []Code{CodeInputTooLong}
	for _, code := range Codes() {
		if !seen[string(code)] && !slices.Contains(unreachable, code) && !slices.Contains(tooLargeToSample, code) {
			t.Errorf("no failure sample returns code %q; add an input that does", code)
		}
	}
}

func buildContract(t *testing.T) contract {
	t.Helper()
	objects := map[string][]contractField{}
	root := describeObject(t, reflect.TypeFor[explain.Result](), objects)
	return contract{
		Comment: "Generated by internal/wasmcall/contract_test.go. Do not edit. Regenerate with UPDATE_CONTRACT=1 go test ./internal/wasmcall -run TestContract.",
		Root:    root,
		Objects: objects,
		Codes:   Codes(),
		Samples: samples(t),
	}
}

// describeObject records the JSON fields of a struct type, and of every
// struct type it reaches, under the struct's name.
func describeObject(t *testing.T, typ reflect.Type, objects map[string][]contractField) string {
	t.Helper()
	name := typ.String()
	if _, done := objects[name]; done {
		return name
	}
	objects[name] = nil
	fields := make([]contractField, 0, typ.NumField())
	for field := range typ.Fields() {
		jsonName, opts, _ := strings.Cut(field.Tag.Get("json"), ",")
		if jsonName == "" || jsonName == "-" {
			t.Fatalf("%s.%s has no JSON name", name, field.Name)
		}
		described := describeField(t, field.Type, jsonName, objects)
		described.Optional = described.Optional || strings.Contains(opts, "omitempty")
		fields = append(fields, described)
	}
	objects[name] = fields
	return name
}

func describeField(t *testing.T, typ reflect.Type, name string, objects map[string][]contractField) contractField {
	t.Helper()
	field := contractField{Name: name}
	if typ.Kind() == reflect.Pointer {
		field.Optional = true
		typ = typ.Elem()
	}
	switch {
	case typ == reflect.TypeFor[time.Time]():
		field.Type = "timestamp"
	case typ.Kind() == reflect.String:
		field.Type = "string"
	case typ.Kind() == reflect.Bool:
		field.Type = "boolean"
	case isInteger(typ.Kind()):
		field.Type = "integer"
		if isAmountKey(name) {
			field.Type = "decimal"
		}
	case typ.Kind() == reflect.Struct:
		field.Type = "object"
		field.Ref = describeObject(t, typ, objects)
	case typ.Kind() == reflect.Slice && typ.Elem().Kind() == reflect.Struct:
		field.Type = "array"
		field.Ref = describeObject(t, typ.Elem(), objects)
	default:
		t.Fatalf("field %s has type %s, which the contract does not describe", name, typ)
	}
	return field
}

// collectPaths marks every object.field path that a decoded value sets.
func collectPaths(value any, object string, objects map[string][]contractField, seen map[string]bool) {
	record, ok := value.(map[string]any)
	if !ok {
		return
	}
	for _, field := range objects[object] {
		child, present := record[field.Name]
		if !present {
			continue
		}
		seen[object+"."+field.Name] = true
		switch field.Type {
		case "object":
			collectPaths(child, field.Ref, objects, seen)
		case "array":
			items, ok := child.([]any)
			if !ok {
				continue
			}
			for _, item := range items {
				collectPaths(item, field.Ref, objects, seen)
			}
		}
	}
}

func samples(t *testing.T) []contractSample {
	t.Helper()
	const now = 1764000000
	cases := []struct {
		name    string
		input   string
		options map[string]any
	}{
		{name: "invoice: amount and description", input: coffeeInvoice, options: map[string]any{"nowUnix": now}},
		{name: "invoice: no amount", input: donationInvoice, options: map[string]any{"nowUnix": now}},
		{name: "invoice: description hash and fallback", input: fallbackInvoice, options: map[string]any{"nowUnix": now}},
		{name: "invoice: route hints", input: routeHintInvoice, options: map[string]any{"nowUnix": now}},
		{name: "invoice: not yet expired", input: coffeeInvoice, options: map[string]any{"nowUnix": 1496314658}},
		{name: "transaction: segwit", input: segwitTx, options: map[string]any{"nowUnix": now, "network": "mainnet"}},
		{name: "transaction: relative timelock", input: relativeLockTx, options: map[string]any{"nowUnix": now, "network": "regtest"}},
		{name: "error: empty_input", input: "  ", options: map[string]any{"nowUnix": now}},
		{name: "error: unrecognised", input: "lno1qcp4256ypq", options: map[string]any{"nowUnix": now}},
		{name: "error: missing_now", input: coffeeInvoice, options: map[string]any{"nowUnix": yearOneUnix}},
		{name: "error: invalid_invoice", input: coffeeInvoice[:len(coffeeInvoice)-1] + "q", options: map[string]any{"nowUnix": now}},
		{name: "error: unknown_network", input: segwitTx, options: map[string]any{"nowUnix": now, "network": "moon"}},
		{name: "error: invalid_tx", input: segwitTx[:120], options: map[string]any{"nowUnix": now}},
		{name: "error: bad_argument", input: segwitTx, options: map[string]any{"nowUnix": 1.5}},
	}
	out := make([]contractSample, 0, len(cases))
	for _, c := range cases {
		optionsJSON, err := json.Marshal(c.options)
		if err != nil {
			t.Fatalf("json.Marshal(%v) error = %v", c.options, err)
		}
		out = append(out, contractSample{
			Name:     c.name,
			Input:    c.input,
			Options:  c.options,
			Envelope: Guard(func() map[string]any { return Explain(c.input, string(optionsJSON)) }),
		})
	}
	return out
}

func isInteger(kind reflect.Kind) bool {
	integers := []reflect.Kind{
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
	}
	return slices.Contains(integers, kind)
}
