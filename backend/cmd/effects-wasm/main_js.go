//go:build js && wasm

// This entrypoint exposes the same training handler used in native HTTP.
// The Worker supplies the five reviewed content files and forwards bounded
// request bytes. A browser cannot provide seed/stats/effects/gear through
// the request. This service is an isolated reward-free exhibition only.
package main

import (
	"bytes"
	"crypto/rand"
	"io"
	"net/http"
	"syscall/js"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/effectstraining"
)

type response struct {
	status  int
	headers http.Header
	body    bytes.Buffer
}

func (r *response) Header() http.Header { return r.headers }
func (r *response) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
}
func (r *response) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = 200
	}
	return r.body.Write(p)
}
func (r *response) jsValue() any {
	headers := map[string]any{}
	for _, name := range []string{"Content-Type", "Cache-Control", "X-Content-Type-Options", "Retry-After", "Allow"} {
		if value := r.headers.Get(name); value != "" {
			headers[name] = value
		}
	}
	return map[string]any{"status": r.status, "headers": headers, "body": r.body.String()}
}
func errorValue(status int, code string) any {
	return map[string]any{"status": status, "headers": map[string]any{"Content-Type": "application/json", "Cache-Control": "no-store", "X-Content-Type-Options": "nosniff"}, "body": `{"error":{"code":"` + code + `"}}`}
}
func typedBytes(v js.Value, limit int) ([]byte, bool) {
	if v.Type() != js.TypeObject || !v.InstanceOf(js.Global().Get("Uint8Array")) {
		return nil, false
	}
	length := v.Get("byteLength").Int()
	if length < 0 || length > limit {
		return nil, false
	}
	b := make([]byte, length)
	return b, js.CopyBytesToGo(b, v) == length
}
func main() {
	var handler http.Handler
	init := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if handler != nil || len(args) != 5 {
			return false
		}
		var readers effectstraining.Sources
		for i, v := range args {
			b, ok := typedBytes(v, effectstraining.MaxContentBytes)
			if !ok {
				return false
			}
			readers[i] = bytes.NewReader(b)
		}
		engine, err := effectstraining.Load(readers)
		if err != nil {
			return false
		}
		handler = engine.Handler(rand.Reader, 1)
		return true
	})
	handle := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if handler == nil {
			return errorValue(503, "simulation_unavailable")
		}
		if len(args) != 4 {
			return errorValue(400, "invalid_request")
		}
		for _, i := range []int{0, 1, 2} {
			if args[i].Type() != js.TypeString {
				return errorValue(400, "invalid_request")
			}
		}
		var body io.Reader
		v := args[3]
		if v.Type() != js.TypeObject || !v.InstanceOf(js.Global().Get("Uint8Array")) {
			return errorValue(400, "invalid_request")
		}
		if v.Get("byteLength").Int() > api.EffectsMaxRequestBytes {
			body = bytes.NewReader(make([]byte, api.EffectsMaxRequestBytes+1))
		} else {
			b, ok := typedBytes(v, api.EffectsMaxRequestBytes)
			if !ok {
				return errorValue(400, "invalid_request")
			}
			body = bytes.NewReader(b)
		}
		req, err := http.NewRequest(args[0].String(), args[1].String(), body)
		if err != nil {
			return errorValue(400, "invalid_request")
		}
		req.Header.Set("Content-Type", args[2].String())
		r := &response{headers: make(http.Header)}
		handler.ServeHTTP(r, req)
		return r.jsValue()
	})
	js.Global().Set("emberEffectsInit", init)
	js.Global().Set("emberEffectsHandle", handle)
	select {}
}
