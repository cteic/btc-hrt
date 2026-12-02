# Tool versions are pinned. `go run pkg@version` fetches and caches the exact
# version, so no global install is needed.
STATICCHECK := honnef.co/go/tools/cmd/staticcheck@v0.8.2
GOVULNCHECK := golang.org/x/vuln/cmd/govulncheck@v1.10.0

# The pure core that must stay free of os, net and cgo for WebAssembly.
CORE := ./explain ./invoice ./tx

.PHONY: all fmt fmt-check vet lint test build vuln wasm-check clean

all: fmt-check vet lint test build

fmt:
	gofmt -w .

fmt-check:
	@out=$$(gofmt -l .); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi
	@echo "gofmt: clean"

vet:
	go vet ./...

lint:
	go run $(STATICCHECK) ./...

test:
	go test -race -count=1 ./...

build:
	go build -o bin/plain ./cmd/plain

vuln:
	go run $(GOVULNCHECK) ./...

# Builds the core for browser (js/wasm) and WASI targets and reports size.
wasm-check:
	@mkdir -p bin
	GOOS=js GOARCH=wasm go build -o bin/core-js.wasm ./explain
	GOOS=wasip1 GOARCH=wasm go build -o bin/core-wasip1.wasm ./explain
	@for f in bin/core-js.wasm bin/core-wasip1.wasm; do \
		raw=$$(wc -c < $$f | tr -d ' '); gz=$$(gzip -9 -c $$f | wc -c | tr -d ' '); \
		echo "$$f: $$raw bytes raw, $$gz bytes gzipped"; \
	done

clean:
	rm -rf bin
