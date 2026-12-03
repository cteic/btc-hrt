package main

import (
	"bytes"
	"strings"
	"testing"
)

// From BOLT 11 "Examples": "Please make a donation of any amount ...".
const donationInvoice = "lnbc1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdpl2pkx2ctnv5sxxmmwwd5kgetjypeh2ursdae8g6twvus8g6rfwvs8qun0dfjkxaq9qrsgq357wnc5r2ueh7ck6q93dj32dlqnls087fxdwk8qakdyafkq3yap9us6v52vjjsrvywa6rt52cm9r9zqt8r2t7mlcwspyetp5h2tztugp9lfyql"

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		stdin      string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{
			name:       "invoice as argument",
			args:       []string{donationInvoice},
			wantCode:   exitOK,
			wantStdout: "Amount: not set. The payer chooses how much to send.",
		},
		{
			name:       "headline comes first",
			args:       []string{donationInvoice},
			wantCode:   exitOK,
			wantStdout: "Pay any amount of sats (the payer chooses) to 03e715...d9ad for \"Please consider supporting this project\". Expired 1 Jun 2017.\n\nLightning invoice on mainnet.",
		},
		{
			name:       "invoice on stdin",
			stdin:      donationInvoice + "\n",
			wantCode:   exitOK,
			wantStdout: "Lightning invoice on mainnet.",
		},
		{
			name:       "JSON output",
			args:       []string{"-json", donationInvoice},
			wantCode:   exitOK,
			wantStdout: `"kind": "invoice"`,
		},
		{
			name:       "garbage",
			args:       []string{"hello"},
			wantCode:   exitBadInput,
			wantStderr: "btc-hrt: input is not a Lightning invoice or a raw transaction",
		},
		{
			name:       "empty stdin",
			stdin:      "",
			wantCode:   exitBadInput,
			wantStderr: "input is empty",
		},
		{
			name:       "too many arguments",
			args:       []string{"a", "b"},
			wantCode:   exitUsage,
			wantStderr: "usage: btc-hrt",
		},
		{
			name:       "unknown flag",
			args:       []string{"-mainnet"},
			wantCode:   exitUsage,
			wantStderr: "flag provided but not defined",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, strings.NewReader(tc.stdin), &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %s)", code, tc.wantCode, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.wantStdout) {
				t.Errorf("stdout missing %q:\n%s", tc.wantStdout, stdout.String())
			}
			if !strings.Contains(stderr.String(), tc.wantStderr) {
				t.Errorf("stderr missing %q:\n%s", tc.wantStderr, stderr.String())
			}
		})
	}
}
