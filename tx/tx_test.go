package tx

import (
	"bytes"
	"encoding/hex"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/wire"
)

// p2shP2wpkhTx is the signed transaction from the "P2SH-P2WPKH" example in
// BIP 143:
// https://github.com/bitcoin/bips/blob/master/bip-0143.mediawiki#p2sh-p2wpkh
const p2shP2wpkhTx = "01000000000101db6b1b20aa0fd7b23880be2ecbd4a98130974cf4748fb66092ac4d3ceb1a5477010000001716001479091972186c449eb1ded22b78e40d009bdf0089feffffff02b8b4eb0b000000001976a914a457b684d7f0d539a46a45bbc043f35b59d0d96388ac0008af2f000000001976a914fd270b1ee6abcaea97fea7ad0402e8bd8ad6d77c88ac02473044022047ac8e878352d3ebbde1c94ce3a10d057c24175747116f8288e5d794d12d482f0220217f36a485cae903c713331d877c1f64677e3622ad4010726870540656fe9dcb012103ad1d8e89212f0b92c74d23bb710c00662ad1470198ac48c43f7d6f93a2a2687392040000"

// taprootTx is keyPathSpending[0].auxiliary.fullySignedTx from the BIP 341
// wallet test vectors. It spends taproot key-path inputs alongside legacy
// and segwit v0 inputs:
// https://github.com/bitcoin/bips/blob/master/bip-0341/wallet-test-vectors.json
const taprootTx = "020000000001097de20cbff686da83a54981d2b9bab3586f4ca7e48f57f5b55963115f3b334e9c010000000000000000d7b7cab57b1393ace2d064f4d4a2cb8af6def61273e127517d44759b6dafdd990000000000fffffffff8e1f583384333689228c5d28eac13366be082dc57441760d957275419a41842000000006b4830450221008f3b8f8f0537c420654d2283673a761b7ee2ea3c130753103e08ce79201cf32a022079e7ab904a1980ef1c5890b648c8783f4d10103dd62f740d13daa79e298d50c201210279be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798fffffffff0689180aa63b30cb162a73c6d2a38b7eeda2a83ece74310fda0843ad604853b0100000000feffffffaa5202bdf6d8ccd2ee0f0202afbbb7461d9264a25e5bfd3c5a52ee1239e0ba6c0000000000feffffff956149bdc66faa968eb2be2d2faa29718acbfe3941215893a2a3446d32acd050000000000000000000e664b9773b88c09c32cb70a2a3e4da0ced63b7ba3b22f848531bbb1d5d5f4c94010000000000000000e9aa6b8e6c9de67619e6a3924ae25696bb7b694bb677a632a74ef7eadfd4eabf0000000000ffffffffa778eb6a263dc090464cd125c466b5a99667720b1c110468831d058aa1b82af10100000000ffffffff0200ca9a3b000000001976a91406afd46bcdfd22ef94ac122aa11f241244a37ecc88ac807840cb0000000020ac9a87f5594be208f8532db38cff670c450ed2fea8fcdefcc9a663f78bab962b0141ed7c1647cb97379e76892be0cacff57ec4a7102aa24296ca39af7541246d8ff14d38958d4cc1e2e478e4d4a764bbfd835b16d4e314b72937b29833060b87276c030141052aedffc554b41f52b521071793a6b88d6dbca9dba94cf34c83696de0c1ec35ca9c5ed4ab28059bd606a4f3a657eec0bb96661d42921b5f50a95ad33675b54f83000141ff45f742a876139946a149ab4d9185574b98dc919d2eb6754f8abaa59d18b025637a3aa043b91817739554f4ed2026cf8022dbd83e351ce1fabc272841d2510a010140b4010dd48a617db09926f729e79c33ae0b4e94b79f04a1ae93ede6315eb3669de185a17d2b0ac9ee09fd4c64b678a0b61a0a86fa888a273c8511be83bfd6810f0247304402202b795e4de72646d76eab3f0ab27dfa30b810e856ff3a46c9a702df53bb0d8cc302203ccc4d822edab5f35caddb10af1be93583526ccfbade4b4ead350781e2f8adcd012102f9308a019258c31049344f85f89d5229b531c845836f99b08601f113bce036f90141a3785919a2ce3c4ce26f298c3d51619bc474ae24014bcdd31328cd8cfbab2eff3395fa0a16fe5f486d12f22a9cedded5ae74feb4bbe5351346508c5405bcfee0020141ea0c6ba90763c2d3a296ad82ba45881abb4f426b3f87af162dd24d5109edc1cdd11915095ba47c3a9963dc1e6c432939872bc49212fe34c632cd3ab9fed429c4820141bbc9584a11074e83bc8c6759ec55401f0ae7b03ef290c3139814f545b58a9f8127258000874f44bc46db7646322107d4d86aec8e73b8719a61fff761d75b5dd9810065cd1d"

// testNow is the clock every test passes to Parse.
func testNow() time.Time { return time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC) }

// genesisCoinbaseHex serialises the coinbase of the Bitcoin genesis block, as
// shipped in btcd's chaincfg. Its txid equals the genesis merkle root.
func genesisCoinbaseHex(t *testing.T) string {
	t.Helper()
	var buf bytes.Buffer
	if err := chaincfg.MainNetParams.GenesisBlock.Transactions[0].Serialize(&buf); err != nil {
		t.Fatalf("serialise genesis coinbase: %v", err)
	}
	return hex.EncodeToString(buf.Bytes())
}

func TestParseKnownTransactions(t *testing.T) {
	// Expected txid, wtxid, sizes and weights were computed by an
	// independent script (scripts/crosscheck/txcheck.py, not btcd) that
	// strips the witness, double-SHA256s and counts bytes. P2PKH addresses
	// were base58check-encoded independently too. The genesis txid is
	// checked against btcd's genesis merkle root.
	type wantOutput struct {
		value      int64
		scriptType string
		address    string
	}
	tests := []struct {
		name         string
		hex          string
		network      string
		txid         string
		wtxid        string
		version      int32
		lockTime     uint32
		lockMeaning  string
		segwit       bool
		size         int
		weight       int
		vsize        int
		rbf          bool
		inputs       int
		firstOutpt   string
		firstSeq     uint32
		outputs      []wantOutput
		totalOutSats int64
	}{
		{
			name:        "genesis coinbase (legacy, P2PK)",
			hex:         genesisCoinbaseHex(t),
			network:     "mainnet",
			txid:        chaincfg.MainNetParams.GenesisBlock.Header.MerkleRoot.String(),
			wtxid:       chaincfg.MainNetParams.GenesisBlock.Header.MerkleRoot.String(),
			version:     1,
			lockMeaning: "none, so it can be mined in any block",
			size:        204,
			weight:      816,
			vsize:       204,
			inputs:      1,
			firstOutpt:  "0000000000000000000000000000000000000000000000000000000000000000:4294967295",
			firstSeq:    0xffffffff,
			outputs: []wantOutput{
				{value: 5_000_000_000, scriptType: "P2PK (pay to public key)"},
			},
			totalOutSats: 5_000_000_000,
		},
		{
			name:        "BIP 143 P2SH-P2WPKH (segwit)",
			hex:         p2shP2wpkhTx,
			network:     "mainnet",
			txid:        "ef48d9d0f595052e0f8cdcf825f7a5e50b6a388a81f206f3f4846e5ecd7a0c23",
			wtxid:       "680f483b2bf6c5dcbf111e69e885ba248a41a5e92070cfb0afec3cfc49a9fabb",
			version:     1,
			lockTime:    1170,
			lockMeaning: "block 1,170 (it can be mined from block 1,171 on; whether the chain has reached that height needs the current block height, which a raw transaction does not include)",
			segwit:      true,
			size:        251,
			weight:      677,
			vsize:       170,
			inputs:      1,
			firstOutpt:  "77541aeb3c4dac9260b68f74f44c973081a9d4cb2ebe8038b2d70faa201b6bdb:1",
			firstSeq:    0xfffffffe,
			outputs: []wantOutput{
				{value: 199_996_600, scriptType: "P2PKH (legacy)", address: "1Fyxts6r24DpEieygQiNnWxUdb18ANa5p7"},
				{value: 800_000_000, scriptType: "P2PKH (legacy)", address: "1Q5YjKVj5yQWHBBsyEBamkfph3cA6G9KK8"},
			},
			totalOutSats: 999_996_600,
		},
		{
			name:        "BIP 341 key-path spends (taproot inputs)",
			hex:         taprootTx,
			network:     "mainnet",
			txid:        "fea03dc5c362e2ebd71f90960803aaa2cdbbc6cd536135f49980afedc19e3552",
			wtxid:       "4a5d2b15622b0c8e857527a6a1fc3c614cf7991aad19548cae678aa8306becf7",
			version:     2,
			lockTime:    500_000_000,
			lockMeaning: "5 Nov 1985, 00:53 UTC (already passed, so it does not delay this transaction)",
			segwit:      true,
			size:        1139,
			weight:      2822,
			vsize:       706,
			rbf:         true,
			inputs:      9,
			firstOutpt:  "9c4e333b5f116359b5f5578fe4a74c6f58b3bab9d28149a583da86f6bf0ce27d:1",
			firstSeq:    0,
			outputs: []wantOutput{
				{value: 1_000_000_000, scriptType: "P2PKH (legacy)", address: "1cMh228HTCiwS8ZsaakH8A8wze1JR5ZsP"},
				{value: 3_410_000_000, scriptType: "non-standard"},
			},
			totalOutSats: 4_410_000_000,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.hex, tc.network, testNow())
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}

			checks := []struct {
				field     string
				got, want any
			}{
				{"TxID", got.TxID, tc.txid},
				{"WTxID", got.WTxID, tc.wtxid},
				{"Version", got.Version, tc.version},
				{"LockTime", got.LockTime, tc.lockTime},
				{"LockTimeMeaning", got.LockTimeMeaning, tc.lockMeaning},
				{"Segwit", got.Segwit, tc.segwit},
				{"SizeBytes", got.SizeBytes, tc.size},
				{"Weight", got.Weight, tc.weight},
				{"VSize", got.VSize, tc.vsize},
				{"SignalsRBF", got.SignalsRBF, tc.rbf},
				{"len(Inputs)", len(got.Inputs), tc.inputs},
				{"Inputs[0].Outpoint", got.Inputs[0].Outpoint, tc.firstOutpt},
				{"Inputs[0].Sequence", got.Inputs[0].Sequence, tc.firstSeq},
				{"len(Outputs)", len(got.Outputs), len(tc.outputs)},
				{"TotalOutSats", got.TotalOutSats, tc.totalOutSats},
			}
			for _, c := range checks {
				if c.got != c.want {
					t.Errorf("%s = %v, want %v", c.field, c.got, c.want)
				}
			}

			for i, want := range tc.outputs {
				if i >= len(got.Outputs) {
					break
				}
				out := got.Outputs[i]
				if out.ValueSats != want.value || out.ScriptType != want.scriptType || out.Address != want.address {
					t.Errorf("Outputs[%d] = {%d %q %q}, want {%d %q %q}", i,
						out.ValueSats, out.ScriptType, out.Address,
						want.value, want.scriptType, want.address)
				}
			}
		})
	}
}

func TestDescribeOutputScriptTypes(t *testing.T) {
	// Script/address pairs are from the BIP 173 and BIP 350 valid address
	// test vectors.
	tests := []struct {
		name       string
		script     string
		network    *chaincfg.Params
		scriptType string
		address    string
	}{
		{
			name:       "P2WPKH, BIP 173",
			script:     "0014751e76e8199196d454941c45d1b3a323f1433bd6",
			network:    &chaincfg.MainNetParams,
			scriptType: "P2WPKH (native segwit)",
			address:    "bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4",
		},
		{
			name:       "P2WSH on testnet, BIP 173",
			script:     "00201863143c14c5166804bd19203356da136c985678cd4d27a1b8c6329604903262",
			network:    &chaincfg.TestNet3Params,
			scriptType: "P2WSH (segwit script hash)",
			address:    "tb1qrp33g0q5c5txsp9arysrx4k6zdkfs4nce4xj0gdcccefvpysxf3q0sl5k7",
		},
		{
			name:       "P2TR, BIP 350",
			script:     "512079be667ef9dcbbac55a06295ce870b07029bfcdb2dce28d959f2815b16f81798",
			network:    &chaincfg.MainNetParams,
			scriptType: "P2TR (taproot)",
			address:    "bc1p0xlxvlhemja6c4dqv22uapctqupfhlxm9h8z3k2e72q4k9hcz7vqzk5jj0",
		},
		{
			name:       "OP_RETURN",
			script:     "6a0b68656c6c6f20776f726c64",
			network:    &chaincfg.MainNetParams,
			scriptType: "OP_RETURN data (unspendable)",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			script, err := hex.DecodeString(tc.script)
			if err != nil {
				t.Fatalf("bad test script: %v", err)
			}
			got := describeOutput(&wire.TxOut{Value: 1, PkScript: script}, tc.network)
			if got.ScriptType != tc.scriptType {
				t.Errorf("ScriptType = %q, want %q", got.ScriptType, tc.scriptType)
			}
			if got.Address != tc.address {
				t.Errorf("Address = %q, want %q", got.Address, tc.address)
			}
		})
	}
}

func TestRelativeLock(t *testing.T) {
	tests := []struct {
		seq  uint32
		want string
	}{
		{0xffffffff, ""},
		{0, ""},
		{144, "spendable 144 blocks after the spent output confirms"},
		{wire.SequenceLockTimeIsSeconds | 2, "spendable 17m4s after the spent output confirms"},
		{wire.SequenceLockTimeDisabled | 144, ""},
	}
	for _, tc := range tests {
		if got := relativeLock(tc.seq); got != tc.want {
			t.Errorf("relativeLock(0x%08x) = %q, want %q", tc.seq, got, tc.want)
		}
	}
}

func TestParseRejectsBadInput(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		network string
		wantErr error
	}{
		{"not hex", "zz" + p2shP2wpkhTx[2:], "mainnet", ErrNotHex},
		{"odd length", p2shP2wpkhTx[:len(p2shP2wpkhTx)-1], "mainnet", ErrNotHex},
		{"truncated", p2shP2wpkhTx[:100], "mainnet", ErrInvalidTx},
		{"trailing bytes", p2shP2wpkhTx + "00", "mainnet", ErrInvalidTx},
		{"empty", "", "mainnet", ErrInvalidTx},
		{"unknown network", p2shP2wpkhTx, "litecoin", ErrUnknownNetwork},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.input, tc.network, testNow())
			if err == nil {
				t.Fatalf("Parse succeeded with %+v, want error", got)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want errors.Is %v", err, tc.wantErr)
			}
		})
	}
}

func TestWriteMentionsKeyFacts(t *testing.T) {
	s, err := Parse(taprootTx, "regtest", testNow())
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var buf bytes.Buffer
	if err := s.Write(&buf); err != nil {
		t.Fatalf("Write: %v", err)
	}
	out := buf.String()
	for _, want := range []string{
		"Moves 44.1 BTC from 9 inputs to 2 outputs. Replaceable, segwit.\n\n",
		"Segwit Bitcoin transaction. Addresses shown for regtest.",
		"Locktime: 5 Nov 1985, 00:53 UTC (already passed, so it does not delay this transaction).",
		"TXID: fea03dc5c362e2ebd71f90960803aaa2cdbbc6cd536135f49980afedc19e3552",
		"Replace-by-fee: signalled",
		"Inputs: 9.",
		"Outputs: 2, paying 4410000000 sats (44.1 BTC) in total.",
		"Fee: unknown.",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestFormatSats(t *testing.T) {
	tests := []struct {
		sats int64
		want string
	}{
		{0, "0 sats (0 BTC)"},
		{1, "1 sats (0.00000001 BTC)"},
		{5_000_000_000, "5000000000 sats (50 BTC)"},
		{199_996_600, "199996600 sats (1.999966 BTC)"},
	}
	for _, tc := range tests {
		if got := formatSats(tc.sats); got != tc.want {
			t.Errorf("formatSats(%d) = %q, want %q", tc.sats, got, tc.want)
		}
	}
}

func TestPlural(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{0, "0 witness items"},
		{1, "1 witness item"},
		{2, "2 witness items"},
	}
	for _, tc := range tests {
		if got := plural(tc.n, "witness item"); got != tc.want {
			t.Errorf("plural(%d) = %q, want %q", tc.n, got, tc.want)
		}
	}
}

// lockTx builds a transaction with the given locktime and one input per
// sequence number, enough for lockTime to judge.
func lockTx(lockTime uint32, sequences ...uint32) *wire.MsgTx {
	msg := wire.NewMsgTx(2)
	msg.LockTime = lockTime
	for _, seq := range sequences {
		in := wire.NewTxIn(&wire.OutPoint{Index: 0}, nil, nil)
		in.Sequence = seq
		msg.AddTxIn(in)
	}
	msg.AddTxOut(wire.NewTxOut(1000, []byte{0x51}))
	return msg
}

func TestLockTime(t *testing.T) {
	// The rules come from IsFinalTx in Bitcoin Core
	// (src/consensus/tx_verify.cpp) and BIP 113: nLockTime 0 is no lock;
	// if every input has nSequence 0xffffffff the lock is ignored; below
	// 500,000,000 it is a block height, otherwise a Unix time compared with
	// the median time past.
	const final = wire.MaxTxInSequenceNum
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	unix := func(t time.Time) uint32 { return uint32(t.Unix()) } //nolint:gosec // test dates fall between 1970 and 2106, inside uint32

	tests := []struct {
		name        string
		msg         *wire.MsgTx
		wantStatus  LockStatus
		wantMeaning string
	}{
		{
			name:        "zero locktime",
			msg:         lockTx(0, 0),
			wantStatus:  LockNone,
			wantMeaning: "none, so it can be mined in any block",
		},
		{
			name:        "zero locktime with final sequences is still none",
			msg:         lockTx(0, final),
			wantStatus:  LockNone,
			wantMeaning: "none, so it can be mined in any block",
		},
		{
			name:        "block height, enforced",
			msg:         lockTx(1170, final-1),
			wantStatus:  LockHeight,
			wantMeaning: "block 1,170 (it can be mined from block 1,171 on; whether the chain has reached that height needs the current block height, which a raw transaction does not include)",
		},
		{
			name:        "highest block height, just below the threshold",
			msg:         lockTx(499_999_999, 0),
			wantStatus:  LockHeight,
			wantMeaning: "block 499,999,999 (it can be mined from block 500,000,000 on; whether the chain has reached that height needs the current block height, which a raw transaction does not include)",
		},
		{
			name:        "block height, every input final so the lock is off",
			msg:         lockTx(840_000, final, final),
			wantStatus:  LockDisabled,
			wantMeaning: "block 840,000 (switched off: every input has sequence 0xffffffff, so it does not delay this transaction)",
		},
		{
			name:        "timestamp at the threshold, long past",
			msg:         lockTx(500_000_000, 0),
			wantStatus:  LockPassed,
			wantMeaning: "5 Nov 1985, 00:53 UTC (already passed, so it does not delay this transaction)",
		},
		{
			name:        "timestamp in the past, every input final so the lock is off",
			msg:         lockTx(500_000_000, final),
			wantStatus:  LockDisabled,
			wantMeaning: "5 Nov 1985, 00:53 UTC (switched off: every input has sequence 0xffffffff, so it does not delay this transaction)",
		},
		{
			name:        "one non-final input is enough to enforce the lock",
			msg:         lockTx(unix(now.Add(24*time.Hour)), final, 0),
			wantStatus:  LockPending,
			wantMeaning: "3 Dec 2026, 12:00 UTC (not yet passed: miners cannot include it until the median time past of recent blocks, about an hour behind the clock, is after this)",
		},
		{
			name:        "timestamp in the future, every input final so the lock is off",
			msg:         lockTx(unix(now.Add(24*time.Hour)), final),
			wantStatus:  LockDisabled,
			wantMeaning: "3 Dec 2026, 12:00 UTC (switched off: every input has sequence 0xffffffff, so it does not delay this transaction)",
		},
		{
			name:        "timestamp one hour ago may still be ahead of median time past",
			msg:         lockTx(unix(now.Add(-time.Hour)), 0),
			wantStatus:  LockPending,
			wantMeaning: "2 Dec 2026, 11:00 UTC (not yet passed: miners cannot include it until the median time past of recent blocks, about an hour behind the clock, is after this)",
		},
		{
			name:        "timestamp two hours ago counts as passed",
			msg:         lockTx(unix(now.Add(-2*time.Hour)), 0),
			wantStatus:  LockPassed,
			wantMeaning: "2 Dec 2026, 10:00 UTC (already passed, so it does not delay this transaction)",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status, meaning := lockTime(tc.msg, now)
			if status != tc.wantStatus {
				t.Errorf("status = %q, want %q", status, tc.wantStatus)
			}
			if meaning != tc.wantMeaning {
				t.Errorf("meaning =\n  %q\nwant\n  %q", meaning, tc.wantMeaning)
			}
		})
	}
}

func TestHeadline(t *testing.T) {
	future := uint32(testNow().Add(30 * 24 * time.Hour).Unix()) //nolint:gosec // a 2027 date fits in uint32
	taprootScript, err := hex.DecodeString("5120" + strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}

	synthetic := func(build func(*wire.MsgTx)) string {
		msg := wire.NewMsgTx(2)
		in := wire.NewTxIn(&wire.OutPoint{Hash: [32]byte{1}, Index: 0}, nil, nil)
		in.Sequence = wire.MaxTxInSequenceNum
		msg.AddTxIn(in)
		msg.AddTxOut(wire.NewTxOut(50_000, []byte{0x51}))
		build(msg)
		var buf bytes.Buffer
		if err := msg.Serialize(&buf); err != nil {
			t.Fatal(err)
		}
		return hex.EncodeToString(buf.Bytes())
	}

	tests := []struct {
		name string
		hex  string
		want string
	}{
		{
			name: "BIP 341 vector: replaceable segwit, past timestamp lock not mentioned",
			hex:  taprootTx,
			want: "Moves 44.1 BTC from 9 inputs to 2 outputs. Replaceable, segwit.",
		},
		{
			name: "BIP 143 vector: height lock is stated, not claimed in force",
			hex:  p2shP2wpkhTx,
			want: "Moves 9.999966 BTC from 1 input to 2 outputs. Segwit, locktime at block 1,170.",
		},
		{
			name: "genesis coinbase",
			hex:  genesisCoinbaseHex(t),
			want: "Coinbase: pays 50 BTC to 1 output, the block reward claimed by a miner. Legacy.",
		},
		{
			name: "small amount in sats, taproot and OP_RETURN outputs",
			hex: synthetic(func(m *wire.MsgTx) {
				m.AddTxOut(wire.NewTxOut(546, taprootScript))
				m.AddTxOut(wire.NewTxOut(0, []byte{0x6a, 0x02, 0x68, 0x69}))
			}),
			want: "Moves 50,546 sats from 1 input to 3 outputs. Legacy, pays to taproot, carries OP_RETURN data.",
		},
		{
			name: "future timestamp lock and a relative timelock",
			hex: synthetic(func(m *wire.MsgTx) {
				m.LockTime = future
				m.TxIn[0].Sequence = 144
			}),
			want: "Moves 50,000 sats from 1 input to 1 output. Replaceable, legacy, time-locked until 1 Jan 2027, 12:00 UTC, relative timelock on 1 input.",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s, err := Parse(tc.hex, "mainnet", testNow())
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			got := s.Headline()
			if got != tc.want {
				t.Errorf("Headline =\n  %q\nwant\n  %q", got, tc.want)
			}
			for _, banned := range []string{"fee", "sender", "from address"} {
				if strings.Contains(strings.ToLower(got), banned) {
					t.Errorf("Headline claims %q, which a raw transaction cannot prove: %q", banned, got)
				}
			}
		})
	}
}

// valuesTx serialises a transaction with one input and one output per value.
func valuesTx(t *testing.T, values ...int64) string {
	t.Helper()
	msg := wire.NewMsgTx(2)
	msg.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: 0}, nil, nil))
	for _, value := range values {
		msg.AddTxOut(wire.NewTxOut(value, []byte{0x51}))
	}
	var buf bytes.Buffer
	if err := msg.Serialize(&buf); err != nil {
		t.Fatalf("Serialize: %v", err)
	}
	return hex.EncodeToString(buf.Bytes())
}

func TestParseRejectsImpossibleOutputValues(t *testing.T) {
	tests := []struct {
		name     string
		values   []int64
		wantHint string
	}{
		{"negative", []int64{-1}, "output 0 has a negative value"},
		{"most negative", []int64{1000, math.MinInt64}, "output 1 has a negative value"},
		{"one sat over 21 million bitcoin", []int64{maxMoneySats + 1}, "output 0 is 2100000000000001 sats"},
		{"largest int64", []int64{math.MaxInt64}, "output 0 is 9223372036854775807 sats"},
		{"sum over 21 million bitcoin", []int64{maxMoneySats, 1}, "outputs add up to more"},
		// Without the check these two wrap to a total of -2, which the
		// headline showed as "Moves 0 sats".
		{"sum that wraps an int64", []int64{math.MaxInt64, math.MaxInt64}, "output 0 is"},
		{"many outputs whose sum is too large", []int64{maxMoneySats / 2, maxMoneySats / 2, 2}, "outputs add up to more"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(valuesTx(t, tc.values...), "mainnet", testNow())
			if !errors.Is(err, ErrInvalidTx) {
				t.Fatalf("Parse(values %v) = %+v, %v, want errors.Is %v", tc.values, got, err, ErrInvalidTx)
			}
			if !strings.Contains(err.Error(), tc.wantHint) {
				t.Errorf("Parse(values %v) error = %q, want it to mention %q", tc.values, err, tc.wantHint)
			}
		})
	}
}

func TestParseAcceptsOutputValuesUpToTheSupply(t *testing.T) {
	tests := []struct {
		name   string
		values []int64
	}{
		{"zero", []int64{0}},
		{"all 21 million bitcoin in one output", []int64{maxMoneySats}},
		{"all 21 million bitcoin across outputs", []int64{maxMoneySats - 1, 1, 0}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(valuesTx(t, tc.values...), "mainnet", testNow())
			if err != nil {
				t.Fatalf("Parse(values %v): %v", tc.values, err)
			}
			var want int64
			for _, value := range tc.values {
				want += value
			}
			if got.TotalOutSats != want {
				t.Errorf("TotalOutSats = %d, want %d", got.TotalOutSats, want)
			}
		})
	}
}
