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

	"github.com/cteic/btc-hrt/internal/textfmt"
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

// chainParams maps the names accepted by Parse to chain parameters. A raw
// transaction does not say which network it belongs to, so the caller picks
// one for address encoding.
func chainParams(network string) (*chaincfg.Params, bool) {
	switch network {
	case "mainnet":
		return &chaincfg.MainNetParams, true
	case "testnet":
		return &chaincfg.TestNet3Params, true
	case "signet":
		return &chaincfg.SigNetParams, true
	case "regtest":
		return &chaincfg.RegressionNetParams, true
	default:
		return nil, false
	}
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

	// BIP 113: a timestamp locktime is compared with the median time past
	// of the previous 11 blocks, which runs about an hour behind the wall
	// clock. A lock counts as passed only once the clock is this far past
	// it, so a lock that has only just passed is never called stale.
	medianTimePastLag = 2 * time.Hour

	// No output, and no sum of outputs, may exceed the 21 million bitcoin
	// that can ever exist (MAX_MONEY in Bitcoin Core's
	// src/consensus/amount.h).
	maxMoneySats = 21_000_000 * 100_000_000
)

// LockStatus says whether nLockTime can delay a transaction. The values are
// stable strings because they cross to JavaScript.
type LockStatus string

// The locktime cases. See lockTime for the consensus rules behind them.
const (
	// LockNone: nLockTime is zero, so there is no lock.
	LockNone LockStatus = "none"

	// LockDisabled: nLockTime is set, but every input has sequence
	// 0xffffffff, which switches the lock off.
	LockDisabled LockStatus = "disabled"

	// LockHeight: a block-height lock. Whether the chain has reached the
	// height needs the current tip, which a raw transaction does not carry.
	LockHeight LockStatus = "height"

	// LockPassed: a timestamp lock that is already in the past.
	LockPassed LockStatus = "passed"

	// LockPending: a timestamp lock in the future, or so recent that the
	// median time past may not have reached it yet.
	LockPending LockStatus = "pending"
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

	// LockTimeMeaning explains the locktime in words, relative to the
	// clock passed to Parse.
	LockTimeMeaning string `json:"locktime_meaning"`

	// LockTimeStatus is the machine-readable form of LockTimeMeaning.
	LockTimeStatus LockStatus `json:"locktime_status"`

	// Coinbase is true when the transaction is a block's coinbase.
	Coinbase bool `json:"coinbase"`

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
// encoding for outputs: "mainnet", "testnet", "signet" or "regtest". now
// decides whether a timestamp locktime has passed; it is a parameter so the
// function stays pure and testable.
func Parse(input, network string, now time.Time) (*Summary, error) {
	params, ok := chainParams(network)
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
	if err := checkOutputValues(&msg); err != nil {
		return nil, err
	}

	return summarise(&msg, network, params, now), nil
}

// checkOutputValues applies the value rules of CheckTransaction in Bitcoin
// Core's src/consensus/tx_check.cpp: no output is negative or above
// maxMoneySats, and neither is the running total. btcd's Deserialize accepts
// any int64, so without this a malformed transaction could wrap the total
// and read as a small or zero amount.
func checkOutputValues(msg *wire.MsgTx) error {
	var total int64
	for i, out := range msg.TxOut {
		if out.Value < 0 {
			return fmt.Errorf("%w: output %d has a negative value of %d sats", ErrInvalidTx, i, out.Value)
		}
		if out.Value > maxMoneySats {
			return fmt.Errorf("%w: output %d is %d sats, more than the 21 million bitcoin that can exist", ErrInvalidTx, i, out.Value)
		}
		// Both operands are at most maxMoneySats, so the sum cannot
		// overflow an int64 before it is checked.
		total += out.Value
		if total > maxMoneySats {
			return fmt.Errorf("%w: the outputs add up to more than the 21 million bitcoin that can exist", ErrInvalidTx)
		}
	}
	return nil
}

func summarise(msg *wire.MsgTx, network string, params *chaincfg.Params, now time.Time) *Summary {
	size := msg.SerializeSize()
	stripped := msg.SerializeSizeStripped()
	weight := stripped*(witnessScaleFactor-1) + size

	status, meaning := lockTime(msg, now)
	s := &Summary{
		Network:         network,
		TxID:            msg.TxHash().String(),
		WTxID:           msg.WitnessHash().String(),
		Version:         msg.Version,
		LockTime:        msg.LockTime,
		LockTimeMeaning: meaning,
		LockTimeStatus:  status,
		Coinbase:        isCoinbase(msg),
		Segwit:          msg.HasWitness(),
		SizeBytes:       size,
		StrippedBytes:   stripped,
		Weight:          weight,
		VSize:           (weight + witnessScaleFactor - 1) / witnessScaleFactor,
		Inputs:          make([]Input, 0, len(msg.TxIn)),
		Outputs:         make([]Output, 0, len(msg.TxOut)),
	}

	coinbase := s.Coinbase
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

// lockTime explains nLockTime against the caller's clock.
//
// The consensus rule is IsFinalTx in Bitcoin Core's
// src/consensus/tx_verify.cpp:
//
//   - nLockTime 0 means no lock.
//   - If every input has nSequence 0xffffffff (SEQUENCE_FINAL), the lock is
//     ignored whatever its value.
//   - Below 500,000,000 (LOCKTIME_THRESHOLD) it is a block height: the
//     transaction may go in a block whose height is greater than nLockTime.
//   - At or above it, it is a Unix timestamp: the transaction may go in a
//     block whose median time past (BIP 113) is greater than nLockTime.
func lockTime(msg *wire.MsgTx, now time.Time) (LockStatus, string) {
	if msg.LockTime == 0 {
		return LockNone, "none, so it can be mined in any block"
	}

	isHeight := msg.LockTime < lockTimeThreshold
	at := time.Unix(int64(msg.LockTime), 0).UTC()
	value := textfmt.DateTime(at)
	if isHeight {
		value = "block " + textfmt.Group(uint64(msg.LockTime))
	}

	enforced := false
	for _, in := range msg.TxIn {
		if in.Sequence != wire.MaxTxInSequenceNum {
			enforced = true
			break
		}
	}
	if !enforced {
		return LockDisabled, value + " (switched off: every input has sequence 0xffffffff, so it does not delay this transaction)"
	}

	if isHeight {
		return LockHeight, fmt.Sprintf("%s (it can be mined from block %s on; whether the chain has reached that height needs the current block height, which a raw transaction does not include)",
			value, textfmt.Group(uint64(msg.LockTime)+1))
	}
	if !now.Before(at.Add(medianTimePastLag)) {
		return LockPassed, value + " (already passed, so it does not delay this transaction)"
	}
	return LockPending, value + " (not yet passed: miners cannot include it until the median time past of recent blocks, about an hour behind the clock, is after this)"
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

// scriptTypeName gives a btcd script class the name people use, or btcd's
// own name for a class not listed here.
func scriptTypeName(class txscript.ScriptClass) string {
	names := map[txscript.ScriptClass]string{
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
	if name, ok := names[class]; ok {
		return name
	}
	return class.String()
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

	o.ScriptType = scriptTypeName(class)

	// Bare multisig lists several pubkeys, which are not an address a
	// person can pay. Only show an address when there is exactly one.
	if len(addrs) == 1 && class != txscript.PubKeyTy {
		o.Address = addrs[0].EncodeAddress()
	}
	return o
}

// Headline is a one-line, plain-English summary of the transaction.
//
// It says only what the raw bytes prove: the total of the outputs, the
// counts, and flags read from the transaction itself. It never states a fee
// or a sender, because a raw transaction carries neither the values nor the
// owners of the outputs it spends.
func (s *Summary) Headline() string {
	total := textfmt.Amount(uint64(max(s.TotalOutSats, 0)))
	outputs := textfmt.Plural(len(s.Outputs), "output")

	var lead string
	if s.Coinbase {
		lead = fmt.Sprintf("Coinbase: pays %s to %s, the block reward claimed by a miner.", total, outputs)
	} else {
		lead = fmt.Sprintf("Moves %s from %s to %s.", total, textfmt.Plural(len(s.Inputs), "input"), outputs)
	}

	traits := s.traits()
	if len(traits) == 0 {
		return lead
	}
	return lead + " " + textfmt.Sentence(traits)
}

// traits lists the flags worth a mention in the headline, most important
// first.
func (s *Summary) traits() []string {
	var traits []string
	if s.SignalsRBF {
		traits = append(traits, "replaceable")
	}
	if s.Segwit {
		traits = append(traits, "segwit")
	} else {
		traits = append(traits, "legacy")
	}

	taproot, opReturn := s.countOutputs()
	if taproot > 0 {
		traits = append(traits, "pays to taproot")
	}
	if opReturn > 0 {
		traits = append(traits, "carries OP_RETURN data")
	}
	if lock := s.lockTrait(); lock != "" {
		traits = append(traits, lock)
	}
	if relative := s.countRelativeLocks(); relative > 0 {
		traits = append(traits, "relative timelock on "+textfmt.Plural(relative, "input"))
	}
	return traits
}

// countOutputs counts the outputs that pay to taproot and those that carry
// OP_RETURN data.
func (s *Summary) countOutputs() (taproot, opReturn int) {
	for _, out := range s.Outputs {
		switch out.ScriptType {
		case scriptTypeName(txscript.WitnessV1TaprootTy):
			taproot++
		case scriptTypeName(txscript.NullDataTy):
			opReturn++
		}
	}
	return taproot, opReturn
}

// countRelativeLocks counts the inputs with a BIP 68 relative timelock.
func (s *Summary) countRelativeLocks() int {
	relative := 0
	for _, in := range s.Inputs {
		if in.RelativeLock != "" {
			relative++
		}
	}
	return relative
}

// lockTrait describes a locktime worth a mention in the headline, or returns
// an empty string. A lock that is off or already passed is not worth one.
func (s *Summary) lockTrait() string {
	switch s.LockTimeStatus {
	case LockPending:
		at := time.Unix(int64(s.LockTime), 0)
		return "time-locked until " + textfmt.DateTime(at)
	case LockHeight:
		return "locktime at block " + textfmt.Group(uint64(s.LockTime))
	case LockNone, LockDisabled, LockPassed:
		return ""
	default:
		return ""
	}
}

// Write prints the summary as plain English, headline first.
func (s *Summary) Write(w io.Writer) error {
	p := &printer{w: w}
	p.line("%s", s.Headline())
	p.line("")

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
	p.line("Locktime: %s.", s.LockTimeMeaning)
	p.line("Size: %d bytes, weight %d, virtual size %d vbytes. Fees are paid per vbyte.",
		s.SizeBytes, s.Weight, s.VSize)

	if s.SignalsRBF {
		p.line("Replace-by-fee: signalled (BIP 125). The sender can bump the fee and replace it while unconfirmed.")
	} else {
		p.line("Replace-by-fee: not signalled by any input.")
	}

	s.writeInputs(p)
	s.writeOutputs(p)
	p.line("Fee: unknown. A raw transaction does not include the values of the outputs it spends.")

	return p.err
}

// writeInputs prints one line per input.
func (s *Summary) writeInputs(p *printer) {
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

}

// writeOutputs prints one line per output and the total.
func (s *Summary) writeOutputs(p *printer) {
	p.line("Outputs: %d, paying %s in total.", len(s.Outputs), formatSats(s.TotalOutSats))
	for i, out := range s.Outputs {
		dest := out.Address
		if dest == "" {
			dest = "script " + out.ScriptHex
		}
		p.line("  %d. %s to %s [%s]", i, formatSats(out.ValueSats), dest, out.ScriptType)
	}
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
