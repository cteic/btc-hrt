package invoice

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/ecdsa"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/lightningnetwork/lnd/lnwire"
	"github.com/lightningnetwork/lnd/zpay32"
)

// specPrivKey is the publicly documented key that signs every example in
// BOLT 11. It is test material from the spec, not a secret.
const specPrivKey = "e126f68f7eafcc8b74f54d269fe206be715000f94dac067d1c04a8ca3b2db734"

// encodeTestInvoice builds and signs an invoice so the regtest and signet
// prefixes, which have no BOLT 11 example, are covered too.
func encodeTestInvoice(t *testing.T, net *chaincfg.Params, created time.Time, msat uint64) string {
	t.Helper()

	keyBytes, err := hex.DecodeString(specPrivKey)
	if err != nil {
		t.Fatalf("decode key: %v", err)
	}
	priv, _ := btcec.PrivKeyFromBytes(keyBytes)

	var hash, secret [32]byte
	hash[0], secret[0] = 0xaa, 0x11

	inv, err := zpay32.NewInvoice(net, hash, created,
		zpay32.Amount(lnwire.MilliSatoshi(msat)),
		zpay32.Description("regtest coffee"),
		zpay32.Expiry(10*time.Minute),
		zpay32.PaymentAddr(secret),
	)
	if err != nil {
		t.Fatalf("NewInvoice: %v", err)
	}

	encoded, err := inv.Encode(zpay32.MessageSigner{
		SignCompact: func(msg []byte) ([]byte, error) {
			digest := sha256.Sum256(msg)
			return ecdsa.SignCompact(priv, digest[:], true), nil
		},
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	return encoded
}

func TestParseRoundTripTestNetworks(t *testing.T) {
	created := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name       string
		net        *chaincfg.Params
		wantPrefix string
		wantName   string
	}{
		{"regtest", &chaincfg.RegressionNetParams, "lnbcrt", "regtest"},
		{"signet", &chaincfg.SigNetParams, "lntbs", "signet"},
		{"testnet", &chaincfg.TestNet3Params, "lntb", "testnet"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			encoded := encodeTestInvoice(t, tc.net, created, 21_000)
			if !strings.HasPrefix(encoded, tc.wantPrefix) {
				t.Fatalf("encoded %q, want prefix %q", encoded, tc.wantPrefix)
			}

			t.Logf("encoded: %s", encoded)

			got, err := Parse(encoded, created.Add(5*time.Minute))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if got.Network != tc.wantName {
				t.Errorf("Network = %q, want %q", got.Network, tc.wantName)
			}
			if got.AmountMsat == nil || *got.AmountMsat != 21_000 {
				t.Errorf("AmountMsat = %v, want 21000", deref(got.AmountMsat))
			}
			if got.Expired {
				t.Errorf("Expired = true five minutes into a ten minute expiry")
			}
			if got.Payee != specPayee {
				t.Errorf("Payee = %q, want %q", got.Payee, specPayee)
			}
		})
	}
}
