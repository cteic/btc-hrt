//go:build js && wasm

// Command btc-hrt-wasm runs the btc-hrt explain core in a browser or Node,
// through GOOS=js GOARCH=wasm and syscall/js.
//
// It follows the @cteic/go-wasm contract. The host creates a namespace
// object with a ready(info) function and passes its global name as the first
// argument. The program adds explain(input, options) and shutdown() to the
// namespace, calls ready, and blocks until shutdown is called.
//
// explain returns {ok: true, value: Result} or {ok: false, error: {code,
// message}}. All logic lives in internal/wasmcall, which is tested natively.
// This file only moves values across syscall/js.
package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"sync"
	"syscall/js"

	"github.com/cteic/btc-hrt/internal/wasmcall"
)

func main() {
	if err := serve(os.Args); err != nil {
		fmt.Fprintln(os.Stderr, "btc-hrt-wasm:", err)
		os.Exit(1)
	}
}

func serve(args []string) error {
	if len(args) < 2 {
		return errors.New("want the namespace name as the first argument")
	}
	namespace := js.Global().Get(args[1])
	if namespace.Type() != js.TypeObject || namespace.Get("ready").Type() != js.TypeFunction {
		return fmt.Errorf("globalThis.%s must be an object with a ready function", args[1])
	}

	done := make(chan struct{})
	var once sync.Once
	explain := js.FuncOf(func(_ js.Value, args []js.Value) any {
		return js.ValueOf(wasmcall.Guard(func() map[string]any { return callExplain(args) }))
	})
	shutdown := js.FuncOf(func(js.Value, []js.Value) any {
		once.Do(func() { close(done) })
		return nil
	})
	namespace.Set("explain", explain)
	namespace.Set("shutdown", shutdown)
	if err := callReady(namespace); err != nil {
		explain.Release()
		shutdown.Release()
		return err
	}

	<-done
	namespace.Delete("explain")
	namespace.Delete("shutdown")
	explain.Release()
	shutdown.Release()
	return nil
}

// callReady signals the host. A JavaScript exception thrown by ready reaches
// Go as a panic carrying a js.Error, so it is recovered into an error here.
func callReady(namespace js.Value) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("ready threw: %v", recovered)
		}
	}()
	namespace.Call("ready", map[string]any{"goVersion": runtime.Version()})
	return nil
}

// callExplain checks the argument types, then hands the input and the JSON
// text of the options object to wasmcall. JSON.stringify keeps option
// parsing in plain, natively tested Go.
func callExplain(args []js.Value) map[string]any {
	if len(args) != 2 || args[0].Type() != js.TypeString || args[1].Type() != js.TypeObject {
		return wasmcall.Failure(fmt.Errorf("%w: explain takes (input: string, options: {nowUnix, network?})",
			wasmcall.ErrBadArgument))
	}
	// A string's length counts UTF-16 code units, never more than its UTF-8
	// bytes, so an input over the limit is refused before String copies it
	// into Go. syscall/js reads length from objects only, so Object wraps
	// the string first, which does not copy it.
	length := js.Global().Get("Object").Invoke(args[0]).Length()
	if err := wasmcall.CheckInputLength(length); err != nil {
		return wasmcall.Failure(err)
	}
	optionsJSON := js.Global().Get("JSON").Call("stringify", args[1]).String()
	return wasmcall.Explain(args[0].String(), optionsJSON)
}
