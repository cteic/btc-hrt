// Command btc-hrt prints a plain-English summary of a BOLT 11 Lightning
// invoice or a raw Bitcoin transaction.
//
// Usage:
//
//	btc-hrt [-network mainnet|testnet|signet|regtest] [-json] <invoice-or-tx-hex>
//	echo <invoice-or-tx-hex> | btc-hrt
//
// This is the only package that touches os. All decoding lives in the
// explain package so it can be reused, for example from WebAssembly.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"time"

	"github.com/cteic/btc-hrt/explain"
)

// Exit codes.
const (
	exitOK       = 0
	exitBadInput = 1
	exitUsage    = 2
)

// maxInput caps stdin. The largest standard transaction is 400,000 weight
// units, so 1 MiB of hex is generous.
const maxInput = 1 << 20

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run is main without the process exit, so it can be tested.
func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	// A log.Logger reports to stderr without an error to check: if stderr
	// itself fails, there is nowhere left to report that.
	logger := log.New(stderr, "btc-hrt: ", 0)
	fs := flag.NewFlagSet("btc-hrt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	network := fs.String("network", explain.DefaultNetwork,
		"network used to show transaction output addresses: mainnet, testnet, signet or regtest")
	asJSON := fs.Bool("json", false, "print the summary as JSON instead of prose")
	fs.Usage = func() {
		usage := log.New(stderr, "", 0)
		usage.Println("usage: btc-hrt [-network NAME] [-json] <bolt11-invoice | raw-tx-hex>")
		usage.Println("       reads stdin when no argument is given")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return exitUsage
	}

	input, code := readInput(fs, stdin, logger)
	if code != exitOK {
		return code
	}

	result, err := explain.Explain(input, explain.Options{Network: *network, Now: time.Now()})
	if err != nil {
		logger.Printf("%v", err)
		return exitBadInput
	}
	if err := write(stdout, result, *asJSON); err != nil {
		logger.Printf("%v", err)
		return exitBadInput
	}
	return exitOK
}

// readInput takes the input from the one argument, or from stdin when there
// is none. It returns a non-zero exit code when there is no usable input.
func readInput(fs *flag.FlagSet, stdin io.Reader, logger *log.Logger) (string, int) {
	switch fs.NArg() {
	case 0:
		b, err := io.ReadAll(io.LimitReader(stdin, maxInput+1))
		if err != nil {
			logger.Printf("read stdin: %v", err)
			return "", exitBadInput
		}
		if len(b) > maxInput {
			logger.Printf("input is larger than %d bytes", maxInput)
			return "", exitBadInput
		}
		return string(b), exitOK
	case 1:
		return fs.Arg(0), exitOK
	default:
		fs.Usage()
		return "", exitUsage
	}
}

// write prints the result as JSON or as prose.
func write(stdout io.Writer, result *explain.Result, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			return fmt.Errorf("encode JSON: %w", err)
		}
		return nil
	}
	text, err := result.Text()
	if err != nil {
		return err
	}
	if _, err := io.WriteString(stdout, text); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}
