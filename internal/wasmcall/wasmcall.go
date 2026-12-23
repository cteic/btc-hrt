// Package wasmcall is the JavaScript-facing contract of the btc-hrt-wasm
// binary, written as plain Go so it can be tested without a browser.
//
// It parses the options a caller passes, runs explain.Explain, maps each
// sentinel error to a stable error code, and shapes the result into the
// {ok, value} or {ok: false, error: {code, message}} envelope that
// @cteic/go-wasm expects. The only code left untested natively is the
// syscall/js glue in cmd/btc-hrt-wasm, which converts the envelope to a
// js.Value.
//
// Every value in an envelope is one of the types js.ValueOf accepts:
// map[string]any, []any, string, float64, bool or nil.
package wasmcall

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/cteic/btc-hrt/explain"
	"github.com/cteic/btc-hrt/invoice"
	"github.com/cteic/btc-hrt/tx"
)

// Code is a stable error code. JavaScript branches on it, never on the
// message text, so a code never changes once it ships.
type Code string

// The error codes explain can return.
const (
	CodeEmptyInput     Code = "empty_input"
	CodeUnrecognised   Code = "unrecognised"
	CodeInputTooLong   Code = "input_too_long"
	CodeMissingNow     Code = "missing_now"
	CodeInvalidInvoice Code = "invalid_invoice"
	CodeUnknownNetwork Code = "unknown_network"
	CodeNotHex         Code = "not_hex"
	CodeInvalidTx      Code = "invalid_tx"
	CodeBadArgument    Code = "bad_argument"
	CodeOutOfRange     Code = "out_of_range"
	CodeInternal       Code = "internal"
)

// Errors raised at the boundary itself, before or after explain runs.
var (
	// ErrBadArgument means JavaScript passed arguments of the wrong shape.
	ErrBadArgument = errors.New("bad argument")

	// ErrOutOfRange means a number in the result does not fit in a
	// JavaScript number without losing precision.
	ErrOutOfRange = errors.New("number out of range for JavaScript")
)

// maxSafeInteger is Number.MAX_SAFE_INTEGER, 2^53 - 1. A larger integer
// loses precision as a float64.
const maxSafeInteger = 1<<53 - 1

// amountKeys are the JSON fields that carry money. They cross as decimal
// strings, so the page can do exact BigInt maths. Msat amounts can exceed
// 2^53, and an output value in a malformed transaction can be any int64.
func isAmountKey(key string) bool {
	switch key {
	case "amount_msat", "value_sats", "total_out_sats":
		return true
	default:
		return false
	}
}

// Codes lists every code CodeFor can return, in a stable order. The npm
// package's error-code union is checked against it.
func Codes() []Code {
	return []Code{
		CodeEmptyInput, CodeUnrecognised, CodeInputTooLong, CodeMissingNow,
		CodeInvalidInvoice, CodeUnknownNetwork, CodeNotHex, CodeInvalidTx,
		CodeBadArgument, CodeOutOfRange, CodeInternal,
	}
}

// codeMatch pairs a code with the sentinel errors that map to it.
type codeMatch struct {
	code    Code
	targets []error
}

// codeMatches is the table CodeFor walks, first match wins.
func codeMatches() []codeMatch {
	return []codeMatch{
		{CodeEmptyInput, []error{explain.ErrEmptyInput}},
		{CodeUnrecognised, []error{explain.ErrUnrecognised}},
		{CodeInputTooLong, []error{explain.ErrInputTooLong}},
		{CodeMissingNow, []error{explain.ErrMissingNow}},
		{CodeInvalidInvoice, []error{invoice.ErrInvalidInvoice}},
		{CodeUnknownNetwork, []error{invoice.ErrUnknownNetwork, tx.ErrUnknownNetwork}},
		{CodeNotHex, []error{tx.ErrNotHex}},
		{CodeInvalidTx, []error{tx.ErrInvalidTx}},
		{CodeBadArgument, []error{ErrBadArgument}},
		{CodeOutOfRange, []error{ErrOutOfRange}},
	}
}

// CodeFor maps an error from explain or this package to its stable code.
// An error it does not know maps to CodeInternal.
func CodeFor(err error) Code {
	for _, match := range codeMatches() {
		for _, target := range match.targets {
			if errors.Is(err, target) {
				return match.code
			}
		}
	}
	return CodeInternal
}

// rawOptions is the JSON shape of the options object. Pointers tell a
// missing field from a zero one.
type rawOptions struct {
	Network *string         `json:"network"`
	NowUnix json.RawMessage `json:"nowUnix"`
}

// ParseOptions validates the JSON text of the options object JavaScript
// passed. nowUnix, whole seconds since the Unix epoch, is required: the
// caller owns the clock, so explain never reads it. network is optional.
// Unknown fields are refused, so a typo such as "netwrk" fails loudly.
// encoding/json matches field names without regard to case, so "nowunix"
// is still read as nowUnix.
func ParseOptions(text string) (explain.Options, error) {
	decoder := json.NewDecoder(bytes.NewReader([]byte(text)))
	decoder.DisallowUnknownFields()
	decoder.UseNumber()
	var raw rawOptions
	if err := decoder.Decode(&raw); err != nil {
		return explain.Options{}, fmt.Errorf("%w: options: %w", ErrBadArgument, err)
	}
	if decoder.More() {
		return explain.Options{}, fmt.Errorf("%w: options: trailing data", ErrBadArgument)
	}
	seconds, err := parseNowUnix(raw.NowUnix)
	if err != nil {
		return explain.Options{}, err
	}
	opts := explain.Options{Now: time.Unix(seconds, 0).UTC()}
	if raw.Network != nil {
		opts.Network = *raw.Network
	}
	return opts, nil
}

// parseNowUnix reads nowUnix as a JSON number holding a whole, safe
// integer. json.Number alone would also accept a quoted string.
func parseNowUnix(raw json.RawMessage) (int64, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return 0, fmt.Errorf("%w: options.nowUnix is required", ErrBadArgument)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return 0, fmt.Errorf("%w: options.nowUnix: %w", ErrBadArgument, err)
	}
	number, ok := value.(json.Number)
	if !ok {
		return 0, fmt.Errorf("%w: options.nowUnix must be a number, got %s", ErrBadArgument, raw)
	}
	seconds, err := number.Int64()
	if err != nil || seconds < -maxSafeInteger || seconds > maxSafeInteger {
		return 0, fmt.Errorf("%w: options.nowUnix must be a whole number of seconds, got %s", ErrBadArgument, raw)
	}
	return seconds, nil
}

// Encode turns a Result into JavaScript-ready data: the same fields as its
// JSON form, with amounts as decimal strings and every other integer checked
// to fit in a float64 exactly.
func Encode(result *explain.Result) (map[string]any, error) {
	data, err := json.Marshal(result)
	if err != nil {
		return nil, fmt.Errorf("marshal result: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var tree map[string]any
	if err = decoder.Decode(&tree); err != nil {
		return nil, fmt.Errorf("decode result: %w", err)
	}
	converted, err := convert(tree, "")
	if err != nil {
		return nil, err
	}
	out, ok := converted.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("result is %T, not an object", converted)
	}
	return out, nil
}

// convert walks a decoded JSON tree and replaces each json.Number. key is
// the field name the value sits under, or the parent's name inside an array.
func convert(value any, key string) (any, error) {
	switch v := value.(type) {
	case map[string]any:
		for k, child := range v {
			c, err := convert(child, k)
			if err != nil {
				return nil, err
			}
			v[k] = c
		}
		return v, nil
	case []any:
		for i, child := range v {
			c, err := convert(child, key)
			if err != nil {
				return nil, err
			}
			v[i] = c
		}
		return v, nil
	case json.Number:
		return convertNumber(v, key)
	default:
		return v, nil
	}
}

func convertNumber(n json.Number, key string) (any, error) {
	if isAmountKey(key) {
		return n.String(), nil
	}
	i, err := n.Int64()
	if err != nil || i < -maxSafeInteger || i > maxSafeInteger {
		return nil, fmt.Errorf("%w: %s is %s", ErrOutOfRange, key, n.String())
	}
	return float64(i), nil
}

// CheckInputLength refuses an input of more than explain.MaxInputBytes
// characters. The js/wasm entry point calls it with the length of the
// JavaScript string, before copying the string into Go memory.
func CheckInputLength(length int) error {
	if length > explain.MaxInputBytes {
		return fmt.Errorf("%w: %d characters, and the limit is %d bytes",
			explain.ErrInputTooLong, length, explain.MaxInputBytes)
	}
	return nil
}

// Explain runs explain.Explain for JavaScript and returns the envelope.
// optionsJSON is the JSON text of the options object.
func Explain(input, optionsJSON string) map[string]any {
	opts, err := ParseOptions(optionsJSON)
	if err != nil {
		return Failure(err)
	}
	result, err := explain.Explain(input, opts)
	if err != nil {
		return Failure(err)
	}
	value, err := Encode(result)
	if err != nil {
		return Failure(err)
	}
	return Success(value)
}

// Success wraps a value in the {ok: true, value} envelope.
func Success(value any) map[string]any {
	return map[string]any{"ok": true, "value": value}
}

// Failure wraps an error in the {ok: false, error: {code, message}}
// envelope, with the code from CodeFor.
func Failure(err error) map[string]any {
	return failure(CodeFor(err), err.Error())
}

func failure(code Code, message string) map[string]any {
	return map[string]any{
		"ok":    false,
		"error": map[string]any{"code": string(code), "message": message},
	}
}

// Guard runs call and turns a panic into an internal error envelope, so no
// Go panic crosses into JavaScript and kills the runtime.
func Guard(call func() map[string]any) (envelope map[string]any) {
	defer func() {
		if recovered := recover(); recovered != nil {
			envelope = failure(CodeInternal, fmt.Sprintf("panic: %v", recovered))
		}
	}()
	return call()
}
