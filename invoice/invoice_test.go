package invoice

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// Test vectors come from the BOLT 11 specification, "Examples" and
// "Examples of Invalid Invoices":
// https://github.com/lightning/bolts/blob/master/11-payment-encoding.md
// All valid examples are signed by the same key, so they share a payee and a
// timestamp.
const (
	specPayee       = "03e7156ae33b0a208d0744199163177e909e80176e55d97a2f221ede0f934dd9ad"
	specPaymentHash = "0001020304050607080900010203040506070809000102030405060708090102"
	specDescHash    = "3925b6f67e2c340036ed12093dd44e0368df1b6ea26c53dbe4811f58fd5db8c1"
)

// specTimestamp is the creation time shared by the BOLT 11 test vectors.
func specTimestamp() time.Time { return time.Unix(1496314658, 0) }

func TestParseValidSpecVectors(t *testing.T) {
	tests := []struct {
		name        string
		invoice     string
		network     string
		amountMsat  *uint64
		description *string
		descHash    string
		paymentHash string
		createdAt   time.Time
		expiry      time.Duration
		fallback    string
		routeHints  int
		featureBits []int
	}{
		{
			name:        "donation of any amount",
			invoice:     "lnbc1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdpl2pkx2ctnv5sxxmmwwd5kgetjypeh2ursdae8g6twvus8g6rfwvs8qun0dfjkxaq9qrsgq357wnc5r2ueh7ck6q93dj32dlqnls087fxdwk8qakdyafkq3yap9us6v52vjjsrvywa6rt52cm9r9zqt8r2t7mlcwspyetp5h2tztugp9lfyql",
			network:     "mainnet",
			description: new("Please consider supporting this project"),
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Hour,
			featureBits: []int{8, 14},
		},
		{
			name:        "cup of coffee within one minute",
			invoice:     "lnbc2500u1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5xysxxatsyp3k7enxv4jsxqzpu9qrsgquk0rl77nj30yxdy8j9vdx85fkpmdla2087ne0xh8nhedh8w27kyke0lp53ut353s06fv3qfegext0eh0ymjpf39tuven09sam30g4vgpfna3rh",
			network:     "mainnet",
			amountMsat:  new(uint64(250_000_000)),
			description: new("1 cup coffee"),
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Minute,
			featureBits: []int{8, 14},
		},
		{
			name:        "UTF-8 description",
			invoice:     "lnbc2500u1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdpquwpc4curk03c9wlrswe78q4eyqc7d8d0xqzpu9qrsgqhtjpauu9ur7fw2thcl4y9vfvh4m9wlfyz2gem29g5ghe2aak2pm3ps8fdhtceqsaagty2vph7utlgj48u0ged6a337aewvraedendscp573dxr",
			network:     "mainnet",
			amountMsat:  new(uint64(250_000_000)),
			description: new("ナンセンス 1杯"),
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Minute,
			featureBits: []int{8, 14},
		},
		{
			name:        "hashed description",
			invoice:     "lnbc20m1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqhp58yjmdan79s6qqdhdzgynm4zwqd5d7xmw5fk98klysy043l2ahrqs9qrsgq7ea976txfraylvgzuxs8kgcw23ezlrszfnh8r6qtfpr6cxga50aj6txm9rxrydzd06dfeawfk6swupvz4erwnyutnjq7x39ymw6j38gp7ynn44",
			network:     "mainnet",
			amountMsat:  new(uint64(2_000_000_000)),
			descHash:    specDescHash,
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Hour,
			featureBits: []int{8, 14},
		},
		{
			name:        "testnet with P2PKH fallback",
			invoice:     "lntb20m1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygshp58yjmdan79s6qqdhdzgynm4zwqd5d7xmw5fk98klysy043l2ahrqspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqfpp3x9et2e20v6pu37c5d9vax37wxq72un989qrsgqdj545axuxtnfemtpwkc45hx9d2ft7x04mt8q7y6t0k2dge9e7h8kpy9p34ytyslj3yu569aalz2xdk8xkd7ltxqld94u8h2esmsmacgpghe9k8",
			network:     "testnet",
			amountMsat:  new(uint64(2_000_000_000)),
			descHash:    specDescHash,
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Hour,
			fallback:    "mk2QpYatsKicvFVuTAQLBryyccRXMUaGHP",
			featureBits: []int{8, 14},
		},
		{
			name:        "mainnet with route hints and fallback",
			invoice:     "lnbc20m1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqhp58yjmdan79s6qqdhdzgynm4zwqd5d7xmw5fk98klysy043l2ahrqsfpp3qjmp7lwpagxun9pygexvgpjdc4jdj85fr9yq20q82gphp2nflc7jtzrcazrra7wwgzxqc8u7754cdlpfrmccae92qgzqvzq2ps8pqqqqqqpqqqqq9qqqvpeuqafqxu92d8lr6fvg0r5gv0heeeqgcrqlnm6jhphu9y00rrhy4grqszsvpcgpy9qqqqqqgqqqqq7qqzq9qrsgqdfjcdk6w3ak5pca9hwfwfh63zrrz06wwfya0ydlzpgzxkn5xagsqz7x9j4jwe7yj7vaf2k9lqsdk45kts2fd0fkr28am0u4w95tt2nsq76cqw0",
			network:     "mainnet",
			amountMsat:  new(uint64(2_000_000_000)),
			descHash:    specDescHash,
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Hour,
			fallback:    "1RustyRX2oai4EYYDpQGWvEL62BBGqN9T",
			routeHints:  1,
			featureBits: []int{8, 14},
		},
		{
			name:        "mainnet with P2TR fallback",
			invoice:     "lnbc20m1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqhp58yjmdan79s6qqdhdzgynm4zwqd5d7xmw5fk98klysy043l2ahrqsfp4pptdvg0d2nj99568qn6ssdy4cygnwuxgw2ukmnwgwz7jpqjz2kszs9qrsgqy606dznq28exnydt2r4c29y56xjtn3sk4mhgjtl4pg2y4ar3249rq4ajlmj9jy8zvlzw7cr8mggqzm842xfr0v72rswzq9xvr4hknfsqwmn6xd",
			network:     "mainnet",
			amountMsat:  new(uint64(2_000_000_000)),
			descHash:    specDescHash,
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Hour,
			fallback:    "bc1pptdvg0d2nj99568qn6ssdy4cygnwuxgw2ukmnwgwz7jpqjz2kszse2s3lm",
			featureBits: []int{8, 14},
		},
		{
			name:        "amount in pico-BTC, one week expiry",
			invoice:     "lnbc9678785340p1pwmna7lpp5gc3xfm08u9qy06djf8dfflhugl6p7lgza6dsjxq454gxhj9t7a0sd8dgfkx7cmtwd68yetpd5s9xar0wfjn5gpc8qhrsdfq24f5ggrxdaezqsnvda3kkum5wfjkzmfqf3jkgem9wgsyuctwdus9xgrcyqcjcgpzgfskx6eqf9hzqnteypzxz7fzypfhg6trddjhygrcyqezcgpzfysywmm5ypxxjemgw3hxjmn8yptk7untd9hxwg3q2d6xjcmtv4ezq7pqxgsxzmnyyqcjqmt0wfjjq6t5v4khxsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygsxqyjw5qcqp2rzjq0gxwkzc8w6323m55m4jyxcjwmy7stt9hwkwe2qxmy8zpsgg7jcuwz87fcqqeuqqqyqqqqlgqqqqn3qq9q9qrsgqrvgkpnmps664wgkp43l22qsgdw4ve24aca4nymnxddlnp8vh9v2sdxlu5ywdxefsfvm0fq3sesf08uf6q9a2ke0hc9j6z6wlxg5z5kqpu2v9wz",
			network:     "mainnet",
			amountMsat:  new(uint64(967_878_534)),
			description: new("Blockstream Store: 88.85 USD for Blockstream Ledger Nano S x 1, \"Back In My Day\" Sticker x 2, \"I Got Lightning Working\" Sticker x 2 and 1 more items"),
			paymentHash: "462264ede7e14047e9b249da94fefc47f41f7d02ee9b091815a5506bc8abf75f",
			createdAt:   time.Unix(1572468703, 0),
			expiry:      7 * 24 * time.Hour,
			routeHints:  1,
			featureBits: []int{8, 14},
		},
		{
			name:        "features 8, 14 and 99",
			invoice:     "lnbc25m1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5vdhkven9v5sxyetpdeessp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9q5sqqqqqqqqqqqqqqqqsgq2a25dxl5hrntdtn6zvydt7d66hyzsyhqs4wdynavys42xgl6sgx9c4g7me86a27t07mdtfry458rtjr0v92cnmswpsjscgt2vcse3sgpz3uapa",
			network:     "mainnet",
			amountMsat:  new(uint64(2_500_000_000)),
			description: new("coffee beans"),
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Hour,
			featureBits: []int{8, 14, 99},
		},
		{
			name:        "all upper case",
			invoice:     "LNBC25M1PVJLUEZPP5QQQSYQCYQ5RQWZQFQQQSYQCYQ5RQWZQFQQQSYQCYQ5RQWZQFQYPQDQ5VDHKVEN9V5SXYETPDEESSP5ZYG3ZYG3ZYG3ZYG3ZYG3ZYG3ZYG3ZYG3ZYG3ZYG3ZYG3ZYG3ZYGS9Q5SQQQQQQQQQQQQQQQQSGQ2A25DXL5HRNTDTN6ZVYDT7D66HYZSYHQS4WDYNAVYS42XGL6SGX9C4G7ME86A27T07MDTFRY458RTJR0V92CNMSWPSJSCGT2VCSE3SGPZ3UAPA",
			network:     "mainnet",
			amountMsat:  new(uint64(2_500_000_000)),
			description: new("coffee beans"),
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Hour,
			featureBits: []int{8, 14, 99},
		},
		{
			name:        "lightning: URI prefix",
			invoice:     "lightning:lnbc25m1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5vdhkven9v5sxyetpdeessp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9q5sqqqqqqqqqqqqqqqqsgq2a25dxl5hrntdtn6zvydt7d66hyzsyhqs4wdynavys42xgl6sgx9c4g7me86a27t07mdtfry458rtjr0v92cnmswpsjscgt2vcse3sgpz3uapa",
			network:     "mainnet",
			amountMsat:  new(uint64(2_500_000_000)),
			description: new("coffee beans"),
			paymentHash: specPaymentHash,
			createdAt:   specTimestamp(),
			expiry:      time.Hour,
			featureBits: []int{8, 14, 99},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.invoice, time.Now())
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}

			if got.Network != tc.network {
				t.Errorf("Network = %q, want %q", got.Network, tc.network)
			}
			if !equalPtr(got.AmountMsat, tc.amountMsat) {
				t.Errorf("AmountMsat = %v, want %v", deref(got.AmountMsat), deref(tc.amountMsat))
			}
			if !equalPtr(got.Description, tc.description) {
				t.Errorf("Description = %v, want %v", deref(got.Description), deref(tc.description))
			}
			if got.DescriptionHash != tc.descHash {
				t.Errorf("DescriptionHash = %q, want %q", got.DescriptionHash, tc.descHash)
			}
			if got.PaymentHash != tc.paymentHash {
				t.Errorf("PaymentHash = %q, want %q", got.PaymentHash, tc.paymentHash)
			}
			if got.Payee != specPayee {
				t.Errorf("Payee = %q, want %q", got.Payee, specPayee)
			}
			if !got.CreatedAt.Equal(tc.createdAt) {
				t.Errorf("CreatedAt = %v, want %v", got.CreatedAt, tc.createdAt)
			}
			if got.ExpirySeconds != int64(tc.expiry/time.Second) {
				t.Errorf("ExpirySeconds = %d, want %d", got.ExpirySeconds, int64(tc.expiry/time.Second))
			}
			if !got.Expired {
				t.Errorf("Expired = false, want true: every spec vector is from 2017 or 2019")
			}
			if got.FallbackAddress != tc.fallback {
				t.Errorf("FallbackAddress = %q, want %q", got.FallbackAddress, tc.fallback)
			}
			if got.RouteHints != tc.routeHints {
				t.Errorf("RouteHints = %d, want %d", got.RouteHints, tc.routeHints)
			}

			bits := make([]int, 0, len(got.Features))
			for _, f := range got.Features {
				bits = append(bits, f.Bit)
			}
			if !slices.Equal(bits, tc.featureBits) {
				t.Errorf("feature bits = %v, want %v", bits, tc.featureBits)
			}
		})
	}
}

func TestParseRejectsBadInput(t *testing.T) {
	tests := []struct {
		name    string
		invoice string
		wantErr error
	}{
		{
			name:    "empty",
			invoice: "",
			wantErr: ErrUnknownNetwork,
		},
		{
			name:    "not an invoice",
			invoice: "hello world",
			wantErr: ErrUnknownNetwork,
		},
		// From "Examples of Invalid Invoices" in BOLT 11.
		{
			name:    "invalid unknown required feature 100",
			invoice: "lnbc25m1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5vdhkven9v5sxyetpdeessp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9q4psqqqqqqqqqqqqqqqqsgqtqyx5vggfcsll4wu246hz02kp85x4katwsk9639we5n5yngc3yhqkm35jnjw4len8vrnqnf5ejh0mzj9n3vz2px97evektfm2l6wqccp3y7372",
			wantErr: ErrInvalidInvoice,
		},
		{
			name:    "missing required p field",
			invoice: "lnbc25m1pvjluezdq5vdhkven9v5sxyetpdeessp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9q5sqqqqqqqqqqqqqqqqsgqjy08jd52dtj25pefkh0enc54lxtjtr8wnum2msrq2d8uztp9vhhpccq93ljpff0kkjgzkzcp2czlyenjphf6upazjlc8uxw7za0ynusqrfhg8u",
			wantErr: ErrInvalidInvoice,
		},
		{
			name:    "bech32 checksum invalid",
			invoice: "lnbc2500u1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdpquwpc4curk03c9wlrswe78q4eyqc7d8d0xqzpuyk0sg5g70me25alkluzd2x62aysf2pyy8edtjeevuv4p2d5p76r4zkmneet7uvyakky2zr4cusd45tftc9c5fh0nnqpnl2jfll544esqchsrnt",
			wantErr: ErrInvalidInvoice,
		},
		{
			name:    "mixed case",
			invoice: "LNBC2500u1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdpquwpc4curk03c9wlrswe78q4eyqc7d8d0xqzpuyk0sg5g70me25alkluzd2x62aysf2pyy8edtjeevuv4p2d5p76r4zkmneet7uvyakky2zr4cusd45tftc9c5fh0nnqpnl2jfll544esqchsrny",
			wantErr: ErrInvalidInvoice,
		},
		{
			name:    "signature not recoverable",
			invoice: "lnbc2500u1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5xysxxatsyp3k7enxv4jsxqzpusp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9qrsgqwgt7mcn5yqw3yx0w94pswkpq6j9uh6xfqqqtsk4tnarugeektd4hg5975x9am52rz4qskukxdmjemg92vvqz8nvmsye63r5ykel43pgz7zq0g2",
			wantErr: ErrInvalidInvoice,
		},
		{
			name:    "string too short",
			invoice: "lnbc1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdpl2pkx2ctnv5sxxmmwwd5kgetjypeh2ursdae8g6na6hlh",
			wantErr: ErrInvalidInvoice,
		},
		{
			name:    "invalid multiplier",
			invoice: "lnbc2500x1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5xysxxatsyp3k7enxv4jsxqzpusp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9qrsgqrrzc4cvfue4zp3hggxp47ag7xnrlr8vgcmkjxk3j5jqethnumgkpqp23z9jclu3v0a7e0aruz366e9wqdykw6dxhdzcjjhldxq0w6wgqcnu43j",
			wantErr: ErrInvalidInvoice,
		},
		{
			name:    "sub-millisatoshi precision",
			invoice: "lnbc2500000001p1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5xysxxatsyp3k7enxv4jsxqzpusp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9qrsgq0lzc236j96a95uv0m3umg28gclm5lqxtqqwk32uuk4k6673k6n5kfvx3d2h8s295fad45fdhmusm8sjudfhlf6dcsxmfvkeywmjdkxcp99202x",
			wantErr: ErrInvalidInvoice,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.invoice, time.Now())
			if err == nil {
				t.Fatalf("Parse succeeded with %+v, want error", got)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("err = %v, want errors.Is %v", err, tc.wantErr)
			}
		})
	}
}

func TestNetworkPrefixOrder(t *testing.T) {
	tests := []struct {
		input string
		want  string
	}{
		{"lnbcrt10u1abc", "regtest"},
		{"lntbs10u1abc", "signet"},
		{"lntb10u1abc", "testnet"},
		{"lnbc10u1abc", "mainnet"},
		{"LNBCRT1ABC", "regtest"},
	}
	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			got, ok := networkFor(tc.input)
			if !ok {
				t.Fatalf("networkFor(%q) found no network", tc.input)
			}
			if got.name != tc.want {
				t.Errorf("networkFor(%q) = %q, want %q", tc.input, got.name, tc.want)
			}
		})
	}
}

func TestParseExpiredRelativeToNow(t *testing.T) {
	// Spec vector "cup of coffee": created 1496314658, expires 60 seconds later.
	const coffee = "lnbc2500u1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5xysxxatsyp3k7enxv4jsxqzpu9qrsgquk0rl77nj30yxdy8j9vdx85fkpmdla2087ne0xh8nhedh8w27kyke0lp53ut353s06fv3qfegext0eh0ymjpf39tuven09sam30g4vgpfna3rh"

	tests := []struct {
		name        string
		now         time.Time
		wantExpired bool
		wantLine    string
	}{
		{"one second after creation", specTimestamp().Add(time.Second), false, "valid until 2017-06-01T10:58:38Z"},
		{"exactly at expiry", specTimestamp().Add(time.Minute), true, "expired at 2017-06-01T10:58:38Z"},
		{"years later", time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC), true, "Do not pay it"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(coffee, tc.now)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if got.Expired != tc.wantExpired {
				t.Errorf("Expired = %v, want %v", got.Expired, tc.wantExpired)
			}
			var buf bytes.Buffer
			if err := got.Write(&buf); err != nil {
				t.Fatalf("Write: %v", err)
			}
			if !strings.Contains(buf.String(), tc.wantLine) {
				t.Errorf("output missing %q:\n%s", tc.wantLine, buf.String())
			}
		})
	}
}

func TestFormatMsat(t *testing.T) {
	tests := []struct {
		msat uint64
		want string
	}{
		{250_000_000, "250000 sats (0.0025 BTC)"},
		{967_878_534, "967878534 msat, which is 967878 sats plus 534 msat (0.00967878534 BTC)"},
		{1, "1 msat, which is 0 sats plus 1 msat (0.00000000001 BTC)"},
		{200_000_000_000, "200000000 sats (2 BTC)"},
	}
	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			if got := formatMsat(tc.msat); got != tc.want {
				t.Errorf("formatMsat(%d) = %q, want %q", tc.msat, got, tc.want)
			}
		})
	}
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestHeadline(t *testing.T) {
	expiresAt := specTimestamp().Add(time.Minute).UTC()
	base := func(edit func(*Summary)) *Summary {
		s := &Summary{
			Network:     "mainnet",
			AmountMsat:  new(uint64(250_000_000)),
			Description: new("1 cup coffee"),
			Payee:       specPayee,
			ExpiresAt:   expiresAt,
			Expired:     true,
		}
		edit(s)
		return s
	}

	tests := []struct {
		name    string
		summary *Summary
		want    string
	}{
		{
			name:    "spec coffee invoice, expired",
			summary: base(func(*Summary) {}),
			want:    `Pay 250,000 sats to 03e715...d9ad for "1 cup coffee". Expired 1 Jun 2017.`,
		},
		{
			name:    "not yet expired shows the time",
			summary: base(func(s *Summary) { s.Expired = false }),
			want:    `Pay 250,000 sats to 03e715...d9ad for "1 cup coffee". Expires 1 Jun 2017, 10:58 UTC.`,
		},
		{
			name:    "no amount",
			summary: base(func(s *Summary) { s.AmountMsat = nil; s.Description = new("Please consider supporting this project") }),
			want:    `Pay any amount of sats (the payer chooses) to 03e715...d9ad for "Please consider supporting this project". Expired 1 Jun 2017.`,
		},
		{
			name:    "msat remainder stays exact",
			summary: base(func(s *Summary) { s.AmountMsat = new(uint64(967_878_534)) }),
			want:    `Pay 967,878.534 sats to 03e715...d9ad for "1 cup coffee". Expired 1 Jun 2017.`,
		},
		{
			name: "testnet with a hashed description",
			summary: base(func(s *Summary) {
				s.Network = "testnet"
				s.AmountMsat = new(uint64(2_000_000_000))
				s.Description = nil
				s.DescriptionHash = specDescHash
			}),
			want: `Pay 2,000,000 testnet sats to 03e715...d9ad, with the description given only as a hash. Expired 1 Jun 2017.`,
		},
		{
			name:    "empty description is left out",
			summary: base(func(s *Summary) { s.Description = new("  ") }),
			want:    `Pay 250,000 sats to 03e715...d9ad. Expired 1 Jun 2017.`,
		},
		{
			name: "long description with a line break is cleaned and cut",
			summary: base(func(s *Summary) {
				s.Description = new("Line one\nline two " + strings.Repeat("x", 80))
			}),
			want: `Pay 250,000 sats to 03e715...d9ad for "Line one line two ` + strings.Repeat("x", 42) + `...". Expired 1 Jun 2017.`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.summary.Headline(); got != tc.want {
				t.Errorf("Headline =\n  %s\nwant\n  %s", got, tc.want)
			}
		})
	}
}

func TestHeadlineFromSpecVector(t *testing.T) {
	const coffee = "lnbc2500u1pvjluezsp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygspp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5xysxxatsyp3k7enxv4jsxqzpu9qrsgquk0rl77nj30yxdy8j9vdx85fkpmdla2087ne0xh8nhedh8w27kyke0lp53ut353s06fv3qfegext0eh0ymjpf39tuven09sam30g4vgpfna3rh"
	s, err := Parse(coffee, time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	const want = `Pay 250,000 sats to 03e715...d9ad for "1 cup coffee". Expired 1 Jun 2017.`
	if got := s.Headline(); got != want {
		t.Errorf("Headline = %s, want %s", got, want)
	}
	var buf bytes.Buffer
	if err := s.Write(&buf); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if !strings.HasPrefix(buf.String(), want+"\n\n") {
		t.Errorf("Write does not lead with the headline:\n%s", buf.String())
	}
}

func TestLooksLikeInvoiceIgnoresCaseOfTheURIScheme(t *testing.T) {
	const body = "lnbc25m1pvjluezpp5qqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqqqsyqcyq5rqwzqfqypqdq5vdhkven9v5sxyetpdeessp5zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zyg3zygs9q5sqqqqqqqqqqqqqqqqsgq2a25dxl5hrntdtn6zvydt7d66hyzsyhqs4wdynavys42xgl6sgx9c4g7me86a27t07mdtfry458rtjr0v92cnmswpsjscgt2vcse3sgpz3uapa"
	tests := []struct {
		name  string
		input string
	}{
		{"lower-case scheme", "lightning:" + body},
		{"upper-case scheme and invoice, as in a QR code", "LIGHTNING:" + strings.ToUpper(body)},
		{"upper-case scheme, lower-case invoice", "LIGHTNING:" + body},
		{"mixed-case scheme", "Lightning:" + body},
		{"with surrounding space", "  LIGHTNING:" + strings.ToUpper(body) + "\n"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !LooksLikeInvoice(tc.input) {
				t.Errorf("LooksLikeInvoice(%q) = false, want true", tc.input)
			}
			got, err := Parse(tc.input, time.Now())
			if err != nil {
				t.Fatalf("Parse(%q): %v", tc.input, err)
			}
			if got.Network != "mainnet" || got.PaymentHash != specPaymentHash {
				t.Errorf("Parse(%q) = network %q, payment hash %q", tc.input, got.Network, got.PaymentHash)
			}
		})
	}
}

func TestHeadlineQuotesAHostileDescription(t *testing.T) {
	expires := time.Date(2017, 6, 1, 11, 57, 38, 0, time.UTC)
	tests := []struct {
		name        string
		description string
		want        string
	}{
		{
			name:        "a double quote cannot end the description early",
			description: `coffee". Expires 1 Jan 2030. "`,
			want:        `Pay 250,000 sats to 03e715...d9ad for "coffee'. Expires 1 Jan 2030. '". Expired 1 Jun 2017.`,
		},
		{
			name:        "a right-to-left override cannot reorder the line",
			description: "coffee\u202e",
			want:        `Pay 250,000 sats to 03e715...d9ad for "coffee". Expired 1 Jun 2017.`,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			s := &Summary{
				Network:     "mainnet",
				AmountMsat:  new(uint64(250_000_000)),
				Description: new(tc.description),
				Payee:       specPayee,
				ExpiresAt:   expires,
				Expired:     true,
			}
			if got := s.Headline(); got != tc.want {
				t.Errorf("Headline() = %s, want %s", got, tc.want)
			}
		})
	}
}
