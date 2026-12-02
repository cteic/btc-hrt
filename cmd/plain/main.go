// Command plain prints a plain-English summary of a BOLT 11 Lightning
// invoice or a raw Bitcoin transaction.
//
// Usage:
//
//	plain [-network mainnet|testnet|signet|regtest] [-json] <invoice-or-tx-hex>
//	echo <invoice-or-tx-hex> | plain
//
// This is the only package that touches os. All decoding lives in the
// explain package so it can be reused, for example from WebAssembly.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/pete-watters/plain/explain"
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
	fs := flag.NewFlagSet("plain", flag.ContinueOnError)
	fs.SetOutput(stderr)
	network := fs.String("network", explain.DefaultNetwork,
		"network used to show transaction output addresses: mainnet, testnet, signet or regtest")
	asJSON := fs.Bool("json", false, "print the summary as JSON instead of prose")
	fs.Usage = func() {
		fmt.Fprintln(stderr, "usage: plain [-network NAME] [-json] <bolt11-invoice | raw-tx-hex>")
		fmt.Fprintln(stderr, "       reads stdin when no argument is given")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return exitUsage
	}

	var input string
	switch fs.NArg() {
	case 0:
		b, err := io.ReadAll(io.LimitReader(stdin, maxInput+1))
		if err != nil {
			fmt.Fprintf(stderr, "plain: read stdin: %v\n", err)
			return exitBadInput
		}
		if len(b) > maxInput {
			fmt.Fprintf(stderr, "plain: input is larger than %d bytes\n", maxInput)
			return exitBadInput
		}
		input = string(b)
	case 1:
		input = fs.Arg(0)
	default:
		fs.Usage()
		return exitUsage
	}

	result, err := explain.Explain(input, explain.Options{Network: *network, Now: time.Now()})
	if err != nil {
		fmt.Fprintf(stderr, "plain: %v\n", err)
		return exitBadInput
	}

	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(result); err != nil {
			fmt.Fprintf(stderr, "plain: encode JSON: %v\n", err)
			return exitBadInput
		}
		return exitOK
	}

	text, err := result.Text()
	if err != nil {
		fmt.Fprintf(stderr, "plain: %v\n", err)
		return exitBadInput
	}
	if _, err := io.WriteString(stdout, text); err != nil {
		fmt.Fprintf(stderr, "plain: write output: %v\n", err)
		return exitBadInput
	}
	return exitOK
}
