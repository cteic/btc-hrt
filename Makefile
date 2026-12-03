# Tool versions are pinned. `go run pkg@version` fetches and caches the exact
# version, so no global install is needed.
GOLANGCI_LINT := github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.10.0

# The pure core that must stay free of os, net and cgo for WebAssembly.
CORE := ./explain ./invoice ./tx

# The js/wasm entry point builds only for GOOS=js, so the native vet and lint
# skip it. They run again for that target below.
WASM_CMD := ./cmd/btc-hrt-wasm
WASM_OUT := bin/btc-hrt.wasm

.PHONY: all fmt fmt-check vet lint test build vuln wasm wasm-check clean

all: fmt-check vet lint test build

fmt:
	gofmt -w .

fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	@echo "gofmt: clean"

vet:
	go vet ./...
	GOOS=js GOARCH=wasm go vet $(WASM_CMD)

# golangci-lint runs the foundry Go baseline in .golangci.yml, which includes
# staticcheck. It is installed for the host first, so GOOS=js changes only
# what it analyses, not what it is compiled for.
lint: bin/tools/golangci-lint
	bin/tools/golangci-lint run ./...
	GOOS=js GOARCH=wasm bin/tools/golangci-lint run $(WASM_CMD)
	bin/tools/golangci-lint fmt --diff ./...

bin/tools/golangci-lint:
	@mkdir -p bin/tools
	GOBIN=$(CURDIR)/bin/tools go install $(GOLANGCI_LINT)

test:
	go test -race -count=1 ./...

build:
	go build -o bin/btc-hrt ./cmd/btc-hrt

vuln:
	go run $(GOVULNCHECK) ./...

# The browser build the npm package ships. Prints raw, gzip and brotli sizes.
# brotli is skipped when the tool is not installed.
wasm:
	@mkdir -p bin
	GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o $(WASM_OUT) $(WASM_CMD)
	@raw=$$(wc -c < $(WASM_OUT) | tr -d ' '); gz=$$(gzip -9 -c $(WASM_OUT) | wc -c | tr -d ' '); \
	if command -v brotli >/dev/null 2>&1; then br=$$(brotli -q 11 -c $(WASM_OUT) | wc -c | tr -d ' '); \
	else br="n/a (brotli not installed)"; fi; \
	echo "$(WASM_OUT): $$raw bytes raw, $$gz bytes gzip -9, $$br bytes brotli -q 11"; \
	echo "built with $$(go env GOVERSION); serve with $$(go env GOROOT)/lib/wasm/wasm_exec.js"

# Compiles the core packages for browser (js/wasm) and WASI targets, then
# links the CLI for both so the binary size is real. A library package has no
# binary of its own, so the CLI stands in for "core plus a thin main".
wasm-check:
	@mkdir -p bin
	GOOS=js GOARCH=wasm go build $(CORE)
	GOOS=wasip1 GOARCH=wasm go build $(CORE)
	GOOS=js GOARCH=wasm go build -o bin/btc-hrt-js.wasm ./cmd/btc-hrt
	GOOS=wasip1 GOARCH=wasm go build -o bin/btc-hrt-wasip1.wasm ./cmd/btc-hrt
	@for f in bin/btc-hrt-js.wasm bin/btc-hrt-wasip1.wasm; do \
		raw=$$(wc -c < $$f | tr -d ' '); gz=$$(gzip -9 -c $$f | wc -c | tr -d ' '); \
		echo "$$f: $$raw bytes raw, $$gz bytes gzipped"; \
	done

clean:
	rm -rf bin
