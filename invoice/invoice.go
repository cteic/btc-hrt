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

	"github.com/pete-watters/plain/internal/textfmt"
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
func networks() []network {
	return []network{
		{prefix: "lnbcrt", name: "regtest", params: &chaincfg.RegressionNetParams},
		{prefix: "lntbs", name: "signet", params: &chaincfg.SigNetParams},
		{prefix: "lntb", name: "testnet", params: &chaincfg.TestNet3Params},
		{prefix: "lnbc", name: "mainnet", params: &chaincfg.MainNetParams},
	}
}

// Feature is one feature bit the payee signalled.
type Feature struct {
	Bit      int    `json:"bit"`
	Name     string `json:"name"`
	Required bool   `json:"required"`
}

// Summary holds the decoded fields of an invoice in display-ready form. It is
// plain data so it marshals cleanly to JSON.
type Summary struct {
	Network string `json:"network"`

	// AmountMsat is nil when the invoice lets the payer choose the amount.
	AmountMsat *uint64 `json:"amount_msat,omitempty"`

	// Exactly one of Description and DescriptionHash is set.
	Description     *string `json:"description,omitempty"`
	DescriptionHash string  `json:"description_hash,omitempty"`

	PaymentHash string `json:"payment_hash"`
	Payee       string `json:"payee"`

	CreatedAt     time.Time `json:"created_at"`
	ExpirySeconds int64     `json:"expiry_seconds"`
	ExpiresAt     time.Time `json:"expires_at"`

	// Expired is relative to the "now" passed to Parse.
	Expired bool `json:"expired"`

	MinFinalCLTVDelta uint64    `json:"min_final_cltv_delta"`
	FallbackAddress   string    `json:"fallback_address,omitempty"`
	RouteHints        int       `json:"route_hints"`
	BlindedPaths      int       `json:"blinded_paths"`
	Features          []Feature `json:"features"`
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
	for _, n := range networks() {
		if strings.HasPrefix(lower, n.prefix) {
			return n, true
		}
	}
	return network{}, false
}

// Parse decodes and verifies a BOLT 11 invoice. It accepts an optional
// "lightning:" URI prefix. now decides whether the invoice has expired; it is
// a parameter so the function stays pure and testable.
func Parse(input string, now time.Time) (*Summary, error) {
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

	return summarise(inv, net.name, now), nil
}

func summarise(inv *zpay32.Invoice, networkName string, now time.Time) *Summary {
	expiresAt := inv.Timestamp.Add(inv.Expiry())
	s := &Summary{
		Network:           networkName,
		CreatedAt:         inv.Timestamp.UTC(),
		ExpirySeconds:     int64(inv.Expiry() / time.Second),
		ExpiresAt:         expiresAt.UTC(),
		Expired:           !now.Before(expiresAt),
		Features:          []Feature{},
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

// headlineDescriptionRunes caps the description quoted in a headline. The
// full text stays in the details.
const headlineDescriptionRunes = 60

// Headline is a one-line, plain-English summary of the invoice, such as:
//
//	Pay 250,000 sats to 03e715...d9ad for "1 cup coffee". Expired 1 Jun 2017.
//
// Every part comes from a signed invoice field. The payee is the node key
// that signed it, shortened; the invoice proves nothing about who runs that
// node, so no name is ever given.
func (s *Summary) Headline() string {
	unit := ""
	if s.Network != "mainnet" {
		unit = s.Network + " "
	}

	amount := "any amount of " + unit + "sats (the payer chooses)"
	if s.AmountMsat != nil {
		amount = strings.Replace(textfmt.Msat(*s.AmountMsat), "sats", unit+"sats", 1)
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Pay %s to %s", amount, textfmt.ShortHex(s.Payee))
	switch {
	case s.Description != nil && strings.TrimSpace(*s.Description) != "":
		fmt.Fprintf(&b, " for %s", textfmt.Quote(*s.Description, headlineDescriptionRunes))
	case s.DescriptionHash != "":
		b.WriteString(", with the description given only as a hash")
	}
	b.WriteString(". ")

	if s.Expired {
		fmt.Fprintf(&b, "Expired %s.", textfmt.Date(s.ExpiresAt))
	} else {
		fmt.Fprintf(&b, "Expires %s.", textfmt.DateTime(s.ExpiresAt))
	}
	return b.String()
}

// Write prints the summary as plain English, headline first.
func (s *Summary) Write(w io.Writer) error {
	p := &printer{w: w}
	p.line("%s", s.Headline())
	p.line("")

	p.line("Lightning invoice on %s.", s.Network)
	s.writeWhat(p)

	p.line("Payment hash: %s.", s.PaymentHash)
	p.line("Payee node: %s.", s.Payee)
	s.writeExpiry(p)
	p.line("Final hop time lock: at least %d blocks.", s.MinFinalCLTVDelta)
	s.writeRouting(p)
	s.writeFeatures(p)

	return p.err
}

// writeWhat prints the amount and the description.
func (s *Summary) writeWhat(p *printer) {
	if s.AmountMsat == nil {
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
}

// writeExpiry prints when the invoice was made and when it stops being
// payable.
func (s *Summary) writeExpiry(p *printer) {
	p.line("Created: %s.", s.CreatedAt.Format(time.RFC3339))
	expiry := time.Duration(s.ExpirySeconds) * time.Second
	expires := s.ExpiresAt.Format(time.RFC3339)
	if s.Expired {
		p.line("Expiry: %s after creation, so it expired at %s. Do not pay it.", expiry, expires)
	} else {
		p.line("Expiry: %s after creation, so it is valid until %s.", expiry, expires)
	}
}

// writeRouting prints the fallback address, route hints and blinded paths.
func (s *Summary) writeRouting(p *printer) {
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
}

// writeFeatures prints the feature bits the payee signalled.
func (s *Summary) writeFeatures(p *printer) {
	if len(s.Features) == 0 {
		p.line("Features: none signalled.")
		return
	}
	p.line("Features:")
	for _, f := range s.Features {
		kind := "optional"
		if f.Required {
			kind = "required"
		}
		p.line("  - bit %d: %s (%s)", f.Bit, f.Name, kind)
	}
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
