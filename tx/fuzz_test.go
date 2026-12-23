package tx

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"unicode"

	"github.com/btcsuite/btcd/chaincfg"
)

// FuzzParse feeds Parse arbitrary text, seeded with the transactions the
// table tests use. It checks the properties every summary must have.
func FuzzParse(f *testing.F) {
	var genesis bytes.Buffer
	if err := chaincfg.MainNetParams.GenesisBlock.Transactions[0].Serialize(&genesis); err != nil {
		f.Fatalf("serialise genesis coinbase: %v", err)
	}
	seeds := []string{
		p2shP2wpkhTx,
		taprootTx,
		strings.ToUpper(p2shP2wpkhTx),
		p2shP2wpkhTx[:100],
		p2shP2wpkhTx + "00",
		"zz" + p2shP2wpkhTx[2:],
		"",
		// One input, one output worth -1 sats.
		"02000000" + "01" + strings.Repeat("00", 32) + "00000000" + "00" + "ffffffff" + "01" + "ffffffffffffffff" + "0151" + "00000000",
		// One input, two outputs of the largest int64, whose sum wraps.
		"02000000" + "01" + strings.Repeat("00", 32) + "00000000" + "00" + "ffffffff" + "02" + "ffffffffffffff7f" + "0151" + "ffffffffffffff7f" + "0151" + "00000000",
	}
	for _, seed := range seeds {
		f.Add(seed, uint8(0))
	}
	f.Add(hex.EncodeToString(genesis.Bytes()), uint8(0))
	f.Add(taprootTx, uint8(3))

	networks := []string{"mainnet", "testnet", "signet", "regtest"}
	f.Fuzz(func(t *testing.T, input string, pick uint8) {
		network := networks[int(pick)%len(networks)]
		s, err := Parse(input, network, testNow())
		if err != nil {
			if s != nil {
				t.Errorf("Parse(%q) = %+v with error %v, want a nil summary", input, s, err)
			}
			return
		}
		if !LooksLikeTx(input) {
			t.Errorf("Parse(%q) succeeded but LooksLikeTx is false", input)
		}
		checkSummary(t, s)
	})
}

// checkSummary holds the properties every parsed transaction must have.
func checkSummary(t *testing.T, s *Summary) {
	t.Helper()
	if len(s.Inputs) == 0 || len(s.Outputs) == 0 {
		t.Fatalf("Summary has %d inputs and %d outputs, want at least one of each", len(s.Inputs), len(s.Outputs))
	}
	var total int64
	for i, out := range s.Outputs {
		if out.ValueSats < 0 || out.ValueSats > maxMoneySats {
			t.Errorf("Outputs[%d].ValueSats = %d, want 0 to %d", i, out.ValueSats, int64(maxMoneySats))
		}
		total += out.ValueSats
	}
	if s.TotalOutSats != total || total < 0 || total > maxMoneySats {
		t.Errorf("TotalOutSats = %d, sum of outputs = %d, want them equal and 0 to %d", s.TotalOutSats, total, int64(maxMoneySats))
	}
	if len(s.TxID) != 64 || len(s.WTxID) != 64 {
		t.Errorf("TxID %q and WTxID %q, want 64 hex characters each", s.TxID, s.WTxID)
	}
	if s.StrippedBytes > s.SizeBytes || s.Weight != s.StrippedBytes*3+s.SizeBytes || s.VSize != (s.Weight+3)/4 {
		t.Errorf("size %d, stripped %d, weight %d, vsize %d do not agree", s.SizeBytes, s.StrippedBytes, s.Weight, s.VSize)
	}
	if s.Segwit == (s.TxID == s.WTxID) {
		t.Errorf("Segwit = %t but TxID == WTxID is %t", s.Segwit, s.TxID == s.WTxID)
	}

	headline := s.Headline()
	if headline == "" {
		t.Error("Headline() is empty")
	}
	for _, r := range headline {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			t.Errorf("Headline() = %q holds %U", headline, r)
		}
	}
	var buf bytes.Buffer
	if err := s.Write(&buf); err != nil {
		t.Errorf("Write error = %v", err)
	}
	if _, err := json.Marshal(s); err != nil {
		t.Errorf("json.Marshal(Summary) error = %v", err)
	}
}
