// Package invoice turns a BOLT 11 Lightning invoice into a plain-English
// summary.
//
// Decoding and signature checks are delegated to lnd's zpay32 package. This
// package only picks the network from the invoice prefix and reshapes the
// decoded fields into something a person can read.
package invoice

import (
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/lightningnetwork/lnd/lnwire"
	"github.com/lightningnetwork/lnd/zpay32"
)

// Errors returned for bad input. Callers can match them with errors.Is.
var (
	// ErrUnknownNetwork means the prefix is not lnbc, lntb, lntbs or lnbcrt.
	ErrUnknownNetwork = errors.New("unknown invoice prefix")

	// ErrInvalidInvoice means the prefix was fine but the invoice failed
	// BOLT 11 decoding or signature checks.
	ErrInvalidInvoice = errors.New("invalid invoice")
)

// network pairs a BOLT 11 human-readable prefix with its chain parameters.
type network struct {
	prefix string
	name   string
	params *chaincfg.Params
}

// networks is ordered so that longer prefixes are tried first. "lnbcrt" must
// be checked before "lnbc", and "lntbs" before "lntb", or the shorter prefix
// would win and the amount would be mis-parsed.
var networks = []network{
	{prefix: "lnbcrt", name: "regtest", params: &chaincfg.RegressionNetParams},
	{prefix: "lntbs", name: "signet", params: &chaincfg.SigNetParams},
	{prefix: "lntb", name: "testnet", params: &chaincfg.TestNet3Params},
	{prefix: "lnbc", name: "mainnet", params: &chaincfg.MainNetParams},
}

// Feature is one feature bit the payee signalled.
type Feature struct {
	Bit      int
	Name     string
	Required bool
}

// Summary holds the decoded fields of an invoice in display-ready form.
type Summary struct {
	Network string

	// AmountMsat is nil when the invoice lets the payer choose the amount.
	AmountMsat *uint64

	Description     *string
	DescriptionHash string

	PaymentHash string
	Payee       string

	CreatedAt time.Time
	Expiry    time.Duration

	MinFinalCLTVDelta uint64
	FallbackAddress   string
	RouteHints        int
	BlindedPaths      int
	Features          []Feature
}

// IsAmountless reports whether the payer must choose the amount.
func (s *Summary) IsAmountless() bool {
	return s.AmountMsat == nil
}

// ExpiresAt is the moment after which the payee will refuse payment.
func (s *Summary) ExpiresAt() time.Time {
	return s.CreatedAt.Add(s.Expiry)
}

// IsExpired reports whether the invoice has expired at the given time.
func (s *Summary) IsExpired(now time.Time) bool {
	return !now.Before(s.ExpiresAt())
}

// LooksLikeInvoice reports whether the input has a BOLT 11 prefix. It is a
// cheap check used for input-type detection, not validation.
func LooksLikeInvoice(input string) bool {
	_, ok := networkFor(input)
	return ok
}

// networkFor picks the network from the invoice prefix. BOLT 11 allows an
// all-uppercase invoice, so the comparison is case-insensitive.
func networkFor(input string) (network, bool) {
	lower := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(input), "lightning:"))
	for _, n := range networks {
		if strings.HasPrefix(lower, n.prefix) {
			return n, true
		}
	}
	return network{}, false
}

// Parse decodes and verifies a BOLT 11 invoice. It accepts an optional
// "lightning:" URI prefix.
func Parse(input string) (*Summary, error) {
	input = strings.TrimSpace(input)
	if strings.HasPrefix(strings.ToLower(input), "lightning:") {
		input = input[len("lightning:"):]
	}

	net, ok := networkFor(input)
	if !ok {
		return nil, fmt.Errorf("%w: want lnbc, lntb, lntbs or lnbcrt", ErrUnknownNetwork)
	}

	// BOLT 11 says a reader must refuse an invoice with an unknown required
	// (even) feature bit. zpay32 only does that when asked.
	inv, err := zpay32.Decode(input, net.params, zpay32.WithErrorOnUnknownFeatureBit())
	if err != nil {
		return nil, fmt.Errorf("%w (%s): %w", ErrInvalidInvoice, net.name, err)
	}

	return summarise(inv, net.name), nil
}

func summarise(inv *zpay32.Invoice, networkName string) *Summary {
	s := &Summary{
		Network:           networkName,
		CreatedAt:         inv.Timestamp,
		Expiry:            inv.Expiry(),
		MinFinalCLTVDelta: inv.MinFinalCLTVExpiry(),
		Description:       inv.Description,
		RouteHints:        len(inv.RouteHints),
		BlindedPaths:      len(inv.BlindedPaymentPaths),
	}

	if inv.MilliSat != nil {
		msat := uint64(*inv.MilliSat)
		s.AmountMsat = &msat
	}
	if inv.DescriptionHash != nil {
		s.DescriptionHash = hex.EncodeToString(inv.DescriptionHash[:])
	}
	if inv.PaymentHash != nil {
		s.PaymentHash = hex.EncodeToString(inv.PaymentHash[:])
	}
	if inv.Destination != nil {
		s.Payee = hex.EncodeToString(inv.Destination.SerializeCompressed())
	}
	if inv.FallbackAddr != nil {
		s.FallbackAddress = inv.FallbackAddr.EncodeAddress()
	}
	if inv.Features != nil {
		s.Features = features(inv.Features)
	}

	return s
}

// features lists the set bits in ascending order. In Lightning, an even bit
// means "you must understand this to pay me" and an odd bit means "I support
// this if you do".
func features(fv *lnwire.FeatureVector) []Feature {
	out := make([]Feature, 0, len(fv.Features()))
	for bit := range fv.Features() {
		out = append(out, Feature{
			Bit:      int(bit),
			Name:     fv.Name(bit),
			Required: bit%2 == 0,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Bit < out[j].Bit })
	return out
}

// Write prints the summary as plain English. now is passed in so the
// expired/not-expired line is deterministic in tests.
func (s *Summary) Write(w io.Writer, now time.Time) error {
	p := &printer{w: w}

	p.line("Lightning invoice on %s.", s.Network)

	if s.IsAmountless() {
		p.line("Amount: not set. The payer chooses how much to send.")
	} else {
		p.line("Amount: %s.", formatMsat(*s.AmountMsat))
	}

	switch {
	case s.Description != nil && *s.Description != "":
		p.line("Description: %q.", *s.Description)
	case s.Description != nil:
		p.line("Description: empty.")
	case s.DescriptionHash != "":
		p.line("Description: not included. Only its SHA-256 hash is: %s.", s.DescriptionHash)
	}

	p.line("Payment hash: %s.", s.PaymentHash)
	p.line("Payee node: %s.", s.Payee)

	p.line("Created: %s.", s.CreatedAt.UTC().Format(time.RFC3339))
	expires := s.ExpiresAt().UTC().Format(time.RFC3339)
	if s.IsExpired(now) {
		p.line("Expiry: %s after creation, so it expired at %s. Do not pay it.", s.Expiry, expires)
	} else {
		p.line("Expiry: %s after creation, so it is valid until %s (%s from now).",
			s.Expiry, expires, s.ExpiresAt().Sub(now).Round(time.Second))
	}

	p.line("Final hop time lock: at least %d blocks.", s.MinFinalCLTVDelta)

	if s.FallbackAddress != "" {
		p.line("On-chain fallback address: %s.", s.FallbackAddress)
	}

	switch s.RouteHints {
	case 0:
		p.line("Route hints: none. The payee should be reachable through public channels.")
	case 1:
		p.line("Route hints: 1 private route to the payee.")
	default:
		p.line("Route hints: %d private routes to the payee.", s.RouteHints)
	}
	if s.BlindedPaths > 0 {
		p.line("Blinded paths: %d. The payee hides its node behind them.", s.BlindedPaths)
	}

	if len(s.Features) == 0 {
		p.line("Features: none signalled.")
	} else {
		p.line("Features:")
		for _, f := range s.Features {
			kind := "optional"
			if f.Required {
				kind = "required"
			}
			p.line("  - bit %d: %s (%s)", f.Bit, f.Name, kind)
		}
	}

	return p.err
}

// msatPerBTC is 10^11: 10^8 sats per bitcoin, 10^3 msat per sat.
const msatPerBTC = 100_000_000_000

// formatMsat shows sats first, and the msat value only when it is not a whole
// number of sats. It uses integer maths only: money never goes through a
// float.
func formatMsat(msat uint64) string {
	sats := msat / 1000
	btc := formatBTC(msat)
	if msat%1000 == 0 {
		return fmt.Sprintf("%d sats (%s BTC)", sats, btc)
	}
	return fmt.Sprintf("%d msat, which is %d sats plus %d msat (%s BTC)",
		msat, sats, msat%1000, btc)
}

// formatBTC renders msat as a decimal BTC string with no trailing zeros.
func formatBTC(msat uint64) string {
	whole := msat / msatPerBTC
	frac := strings.TrimRight(fmt.Sprintf("%011d", msat%msatPerBTC), "0")
	if frac == "" {
		return fmt.Sprintf("%d", whole)
	}
	return fmt.Sprintf("%d.%s", whole, frac)
}

// printer remembers the first write error so callers check it once.
type printer struct {
	w   io.Writer
	err error
}

func (p *printer) line(format string, args ...any) {
	if p.err != nil {
		return
	}
	_, p.err = fmt.Fprintf(p.w, format+"\n", args...)
}
