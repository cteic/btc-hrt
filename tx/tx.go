// Package tx turns a raw Bitcoin transaction, as hex, into a plain-English
// summary.
//
// Deserialisation is delegated to btcd's wire package, which handles both
// the legacy and the segwit (BIP 144) encodings. Output scripts are
// classified with btcd's txscript package.
package tx

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
)

// Errors returned for bad input. Callers can match them with errors.Is.
var (
	// ErrNotHex means the input has characters outside 0-9 and a-f, or an
	// odd length.
	ErrNotHex = errors.New("transaction is not valid hex")

	// ErrInvalidTx means the bytes are not a well-formed transaction.
	ErrInvalidTx = errors.New("invalid transaction")

	// ErrUnknownNetwork means the requested network name is not supported.
	ErrUnknownNetwork = errors.New("unknown network")
)

// Networks maps the names accepted by Parse to chain parameters. A raw
// transaction does not say which network it belongs to, so the caller picks
// one for address encoding.
var networks = map[string]*chaincfg.Params{
	"mainnet": &chaincfg.MainNetParams,
	"testnet": &chaincfg.TestNet3Params,
	"signet":  &chaincfg.SigNetParams,
	"regtest": &chaincfg.RegressionNetParams,
}

// Consensus thresholds, named so the code reads like the rules.
const (
	// A locktime below this is a block height; at or above it is a Unix
	// timestamp.
	lockTimeThreshold = 500_000_000

	// BIP 125: any input with a sequence below this signals that the
	// transaction may be replaced by one paying a higher fee.
	rbfSequenceLimit = wire.MaxTxInSequenceNum - 1

	// BIP 141: a byte of witness data weighs 1, any other byte weighs 4.
	witnessScaleFactor = 4

	// BIP 68 relative locktimes only apply from transaction version 2.
	relativeLockTimeMinVersion = 2
)

// Input is one spent output.
type Input struct {
	// Outpoint is "txid:vout" of the output being spent.
	Outpoint string `json:"outpoint"`
	Sequence uint32 `json:"sequence"`

	// SignalsRBF is true when this input opts in to replace-by-fee.
	SignalsRBF bool `json:"signals_rbf"`

	// RelativeLock describes a BIP 68 relative timelock, or is empty.
	RelativeLock string `json:"relative_lock,omitempty"`

	// WitnessItems is the number of witness stack items. Zero for a
	// legacy input.
	WitnessItems int `json:"witness_items"`

	Coinbase bool `json:"coinbase"`
}

// Output is one newly created output.
type Output struct {
	ValueSats int64  `json:"value_sats"`
	ScriptHex string `json:"script_hex"`

	// ScriptType is a human name such as "P2WPKH" or "P2TR".
	ScriptType string `json:"script_type"`

	// Address is empty when the script has no standard address form, such
	// as OP_RETURN data or a non-standard script.
	Address string `json:"address,omitempty"`
}

// Summary holds the decoded fields of a transaction in display-ready form.
// It is plain data so it marshals cleanly to JSON.
type Summary struct {
	Network string `json:"network"`

	TxID  string `json:"txid"`
	WTxID string `json:"wtxid"`

	Version  int32  `json:"version"`
	LockTime uint32 `json:"locktime"`

	// LockTimeMeaning explains the locktime in words.
	LockTimeMeaning string `json:"locktime_meaning"`

	Segwit bool `json:"segwit"`

	SizeBytes     int `json:"size_bytes"`
	StrippedBytes int `json:"stripped_bytes"`
	Weight        int `json:"weight"`
	VSize         int `json:"vsize"`

	SignalsRBF bool `json:"signals_rbf"`

	Inputs  []Input  `json:"inputs"`
	Outputs []Output `json:"outputs"`

	TotalOutSats int64 `json:"total_out_sats"`
}

// LooksLikeTx reports whether the input is plausibly transaction hex: even
// length, hex characters only, and at least the 10 bytes an empty
// transaction needs. It is a cheap check for input-type detection.
func LooksLikeTx(input string) bool {
	s := strings.TrimSpace(input)
	if len(s) < 20 || len(s)%2 != 0 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// Parse decodes a raw transaction from hex. network picks the address
// encoding for outputs: "mainnet", "testnet", "signet" or "regtest".
func Parse(input, network string) (*Summary, error) {
	params, ok := networks[network]
	if !ok {
		return nil, fmt.Errorf("%w %q: want mainnet, testnet, signet or regtest", ErrUnknownNetwork, network)
	}

	raw, err := hex.DecodeString(strings.TrimSpace(input))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotHex, err)
	}

	var msg wire.MsgTx
	r := bytes.NewReader(raw)
	if err := msg.Deserialize(r); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidTx, err)
	}
	if r.Len() != 0 {
		return nil, fmt.Errorf("%w: %d unexpected bytes after the transaction", ErrInvalidTx, r.Len())
	}
	if len(msg.TxIn) == 0 {
		return nil, fmt.Errorf("%w: no inputs", ErrInvalidTx)
	}
	if len(msg.TxOut) == 0 {
		return nil, fmt.Errorf("%w: no outputs", ErrInvalidTx)
	}

	return summarise(&msg, network, params), nil
}

func summarise(msg *wire.MsgTx, network string, params *chaincfg.Params) *Summary {
	size := msg.SerializeSize()
	stripped := msg.SerializeSizeStripped()
	weight := stripped*(witnessScaleFactor-1) + size

	s := &Summary{
		Network:         network,
		TxID:            msg.TxHash().String(),
		WTxID:           msg.WitnessHash().String(),
		Version:         msg.Version,
		LockTime:        msg.LockTime,
		LockTimeMeaning: lockTimeMeaning(msg),
		Segwit:          msg.HasWitness(),
		SizeBytes:       size,
		StrippedBytes:   stripped,
		Weight:          weight,
		VSize:           (weight + witnessScaleFactor - 1) / witnessScaleFactor,
		Inputs:          make([]Input, 0, len(msg.TxIn)),
		Outputs:         make([]Output, 0, len(msg.TxOut)),
	}

	coinbase := isCoinbase(msg)
	for _, in := range msg.TxIn {
		input := Input{
			Outpoint:     in.PreviousOutPoint.String(),
			Sequence:     in.Sequence,
			SignalsRBF:   in.Sequence < rbfSequenceLimit,
			WitnessItems: len(in.Witness),
			Coinbase:     coinbase,
		}
		if msg.Version >= relativeLockTimeMinVersion && !coinbase {
			input.RelativeLock = relativeLock(in.Sequence)
		}
		s.SignalsRBF = s.SignalsRBF || input.SignalsRBF
		s.Inputs = append(s.Inputs, input)
	}

	for _, out := range msg.TxOut {
		s.Outputs = append(s.Outputs, describeOutput(out, params))
		s.TotalOutSats += out.Value
	}

	return s
}

// isCoinbase follows the consensus rule: exactly one input, spending the
// all-zero txid at index 0xffffffff.
func isCoinbase(msg *wire.MsgTx) bool {
	if len(msg.TxIn) != 1 {
		return false
	}
	prev := msg.TxIn[0].PreviousOutPoint
	var zero [32]byte
	return prev.Index == wire.MaxPrevOutIndex && bytes.Equal(prev.Hash[:], zero[:])
}

// lockTimeMeaning explains nLockTime. It only takes effect if at least one
// input has a sequence below 0xffffffff.
func lockTimeMeaning(msg *wire.MsgTx) string {
	if msg.LockTime == 0 {
		return "none: the transaction can be mined at any time"
	}

	enforced := false
	for _, in := range msg.TxIn {
		if in.Sequence != wire.MaxTxInSequenceNum {
			enforced = true
			break
		}
	}

	var meaning string
	if msg.LockTime < lockTimeThreshold {
		meaning = fmt.Sprintf("cannot be mined until after block %d", msg.LockTime)
	} else {
		at := time.Unix(int64(msg.LockTime), 0).UTC().Format(time.RFC3339)
		meaning = fmt.Sprintf("cannot be mined until after %s (median time past)", at)
	}
	if !enforced {
		return meaning + ", but every input has sequence 0xffffffff so the lock is ignored"
	}
	return meaning
}

// relativeLock decodes a BIP 68 relative timelock from a sequence number.
func relativeLock(seq uint32) string {
	if seq&wire.SequenceLockTimeDisabled != 0 {
		return ""
	}
	value := seq & wire.SequenceLockTimeMask
	if seq&wire.SequenceLockTimeIsSeconds != 0 {
		seconds := int64(value) << wire.SequenceLockTimeGranularity
		return fmt.Sprintf("spendable %s after the spent output confirms", time.Duration(seconds)*time.Second)
	}
	if value == 0 {
		return ""
	}
	return fmt.Sprintf("spendable %d blocks after the spent output confirms", value)
}

// scriptTypeNames gives each btcd script class the name people use.
var scriptTypeNames = map[txscript.ScriptClass]string{
	txscript.NonStandardTy:         "non-standard",
	txscript.PubKeyTy:              "P2PK (pay to public key)",
	txscript.PubKeyHashTy:          "P2PKH (legacy)",
	txscript.WitnessV0PubKeyHashTy: "P2WPKH (native segwit)",
	txscript.ScriptHashTy:          "P2SH (script hash)",
	txscript.WitnessV0ScriptHashTy: "P2WSH (segwit script hash)",
	txscript.MultiSigTy:            "bare multisig",
	txscript.NullDataTy:            "OP_RETURN data (unspendable)",
	txscript.WitnessV1TaprootTy:    "P2TR (taproot)",
	txscript.WitnessUnknownTy:      "unknown witness version",
}

func describeOutput(out *wire.TxOut, params *chaincfg.Params) Output {
	o := Output{
		ValueSats: out.Value,
		ScriptHex: hex.EncodeToString(out.PkScript),
	}

	class, addrs, _, err := txscript.ExtractPkScriptAddrs(out.PkScript, params)
	if err != nil {
		// ExtractPkScriptAddrs only fails on scripts it cannot parse.
		// That is a fact about the output, not a reason to reject the
		// whole transaction.
		o.ScriptType = "unparseable script"
		return o
	}

	name, ok := scriptTypeNames[class]
	if !ok {
		name = class.String()
	}
	o.ScriptType = name

	// Bare multisig lists several pubkeys, which are not an address a
	// person can pay. Only show an address when there is exactly one.
	if len(addrs) == 1 && class != txscript.PubKeyTy {
		o.Address = addrs[0].EncodeAddress()
	}
	return o
}

// Write prints the summary as plain English.
func (s *Summary) Write(w io.Writer) error {
	p := &printer{w: w}

	kind := "Legacy (non-segwit)"
	if s.Segwit {
		kind = "Segwit"
	}
	p.line("%s Bitcoin transaction. Addresses shown for %s.", kind, s.Network)
	p.line("TXID: %s", s.TxID)
	if s.Segwit {
		p.line("WTXID: %s (differs because it covers the witness data)", s.WTxID)
	}
	p.line("Version: %d.", s.Version)
	p.line("Locktime: %d, %s.", s.LockTime, s.LockTimeMeaning)
	p.line("Size: %d bytes, weight %d, virtual size %d vbytes. Fees are paid per vbyte.",
		s.SizeBytes, s.Weight, s.VSize)

	if s.SignalsRBF {
		p.line("Replace-by-fee: signalled (BIP 125). The sender can bump the fee and replace it while unconfirmed.")
	} else {
		p.line("Replace-by-fee: not signalled by any input.")
	}

	p.line("Inputs: %d.", len(s.Inputs))
	for i, in := range s.Inputs {
		if in.Coinbase {
			p.line("  %d. coinbase: new coins created by the miner, no previous output spent", i)
			continue
		}
		details := []string{fmt.Sprintf("sequence 0x%08x", in.Sequence)}
		if in.SignalsRBF {
			details = append(details, "signals RBF")
		}
		if in.RelativeLock != "" {
			details = append(details, in.RelativeLock)
		}
		if in.WitnessItems > 0 {
			details = append(details, plural(in.WitnessItems, "witness item"))
		}
		p.line("  %d. spends %s (%s)", i, in.Outpoint, strings.Join(details, ", "))
	}

	p.line("Outputs: %d, paying %s in total.", len(s.Outputs), formatSats(s.TotalOutSats))
	for i, out := range s.Outputs {
		dest := out.Address
		if dest == "" {
			dest = "script " + out.ScriptHex
		}
		p.line("  %d. %s to %s [%s]", i, formatSats(out.ValueSats), dest, out.ScriptType)
	}
	p.line("Fee: unknown. A raw transaction does not include the values of the outputs it spends.")

	return p.err
}

// plural renders a count with a noun, adding "s" unless the count is one.
func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

// formatSats shows sats and BTC using integer maths only.
func formatSats(sats int64) string {
	const satsPerBTC = 100_000_000
	sign := ""
	abs := sats
	if sats < 0 {
		sign = "-"
		abs = -sats
	}
	frac := strings.TrimRight(fmt.Sprintf("%08d", abs%satsPerBTC), "0")
	btc := fmt.Sprintf("%s%d", sign, abs/satsPerBTC)
	if frac != "" {
		btc += "." + frac
	}
	return fmt.Sprintf("%d sats (%s BTC)", sats, btc)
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
