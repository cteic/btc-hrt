// Package explain is the pure core of plain: it takes a string a person
// pasted, works out whether it is a Lightning invoice or a raw Bitcoin
// transaction, and returns a plain-data summary.
//
// The package does no I/O of its own and imports nothing from os, net or
// cgo, so it can be compiled to WebAssembly and called from a browser.
package explain

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pete-watters/plain/invoice"
	"github.com/pete-watters/plain/tx"
)

// Kind says what sort of input was recognised.
type Kind string

// The kinds of input Explain understands.
const (
	KindInvoice     Kind = "invoice"
	KindTransaction Kind = "transaction"
)

// DefaultNetwork is used for transaction addresses when Options.Network is
// empty. Invoices carry their own network in the prefix.
const DefaultNetwork = "mainnet"

// Errors for input that is neither kind. Errors from the invoice and tx
// packages pass through wrapped, so errors.Is works on those too.
var (
	ErrEmptyInput   = errors.New("input is empty")
	ErrUnrecognised = errors.New("input is not a Lightning invoice or a raw transaction")

	// ErrMissingNow means an invoice was given but Options.Now was not
	// set, so expiry cannot be judged. This is a caller bug, not bad input.
	ErrMissingNow = errors.New("options.Now is required to check invoice expiry")
)

// Options tunes Explain. Now must be set for invoices. It is not read from
// the clock here so that Explain stays a pure function.
type Options struct {
	// Network picks the address encoding for transaction outputs:
	// "mainnet", "testnet", "signet" or "regtest". Empty means mainnet.
	Network string

	// Now decides whether an invoice has expired.
	Now time.Time
}

// Result is the summary of one input. Exactly one of Invoice and
// Transaction is set, matching Kind.
type Result struct {
	Kind        Kind             `json:"kind"`
	Invoice     *invoice.Summary `json:"invoice,omitempty"`
	Transaction *tx.Summary      `json:"transaction,omitempty"`
}

// Explain detects the input type and decodes it.
func Explain(input string, opts Options) (*Result, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return nil, ErrEmptyInput
	}

	switch {
	case invoice.LooksLikeInvoice(trimmed):
		if opts.Now.IsZero() {
			return nil, ErrMissingNow
		}
		s, err := invoice.Parse(trimmed, opts.Now)
		if err != nil {
			return nil, err
		}
		return &Result{Kind: KindInvoice, Invoice: s}, nil

	case tx.LooksLikeTx(trimmed):
		network := opts.Network
		if network == "" {
			network = DefaultNetwork
		}
		s, err := tx.Parse(trimmed, network)
		if err != nil {
			return nil, err
		}
		return &Result{Kind: KindTransaction, Transaction: s}, nil
	}

	return nil, fmt.Errorf("%w: %s", ErrUnrecognised, hint(trimmed))
}

// Text renders the result as plain English.
func (r *Result) Text() (string, error) {
	var b strings.Builder
	var err error
	switch {
	case r.Kind == KindInvoice && r.Invoice != nil:
		err = r.Invoice.Write(&b)
	case r.Kind == KindTransaction && r.Transaction != nil:
		err = r.Transaction.Write(&b)
	default:
		err = fmt.Errorf("result of kind %q has no matching summary", r.Kind)
	}
	if err != nil {
		return "", fmt.Errorf("render %s: %w", r.Kind, err)
	}
	return b.String(), nil
}

// hint gives a short reason the input was not recognised, so the error says
// what to fix rather than only that something is wrong.
func hint(s string) string {
	lower := strings.ToLower(s)
	switch {
	case strings.HasPrefix(lower, "lno") || strings.HasPrefix(lower, "lni"):
		return "this looks like a BOLT 12 offer or invoice, which is not supported yet"
	case strings.HasPrefix(lower, "lnurl"):
		return "this looks like an LNURL, which needs a network request to resolve"
	case strings.HasPrefix(lower, "ln"):
		return "it starts with ln but not lnbc, lntb, lntbs or lnbcrt"
	case len(s)%2 != 0 && isHex(s):
		return "hex must have an even number of characters"
	case isHex(s):
		return "hex is too short to be a transaction"
	case strings.HasPrefix(lower, "bc1") || strings.HasPrefix(lower, "tb1") ||
		strings.HasPrefix(lower, "bcrt1") || strings.HasPrefix(lower, "1") || strings.HasPrefix(lower, "3"):
		return "this looks like a Bitcoin address, not a transaction"
	default:
		return "want a BOLT 11 invoice (lnbc...) or transaction hex"
	}
}

func isHex(s string) bool {
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}
