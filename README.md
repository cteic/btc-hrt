# btc-hrt

Human-readable Bitcoin and Lightning. btc-hrt decodes a BOLT 11 Lightning invoice or a raw Bitcoin transaction into a one-line plain-English headline plus structured data.

```console
$ btc-hrt lnbc2500u1pvjluez...
Pay 250,000 sats to 03e715...d9ad for "1 cup coffee". Expired 1 Jun 2017.
```

| Part                | Where                         | What it is                                                               |
| ------------------- | ----------------------------- | ------------------------------------------------------------------------ |
| Core                | `explain/`, `invoice/`, `tx/` | Pure Go: no I/O, no clock, so it compiles to WebAssembly                 |
| CLI                 | `cmd/btc-hrt`                 | `btc-hrt [-network NAME] [-json] <invoice-or-tx-hex>`                    |
| WebAssembly entry   | `cmd/btc-hrt-wasm`            | `GOOS=js GOARCH=wasm`, on the `@cteic/go-wasm` loader contract           |
| JavaScript boundary | `internal/wasmcall`           | Options, error codes and the result envelope, tested natively            |
| npm package         | `npm/`                        | `@cteic/btc-hrt`: the built module plus a typed API. See `npm/README.md` |

## Go

```sh
make all    # gofmt, vet, golangci-lint (foundry baseline), race tests, build
make wasm   # the browser build, with its raw, gzip and brotli sizes
go install github.com/cteic/btc-hrt/cmd/btc-hrt@latest
```

`internal/wasmcall/testdata/contract.json` records the result shape, the error codes and real envelopes. The npm package's tests read it, so the TypeScript types cannot drift from the Go structs. Regenerate it after changing a result struct:

```sh
UPDATE_CONTRACT=1 go test ./internal/wasmcall -run TestContract
```

## Releasing

`docs/publishing.md` lists the one-time owner steps and the release flow.

## Licence

MIT. See `LICENSE`.
