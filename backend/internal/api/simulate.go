// Package api exposes the guest battle use case through bounded JSON HTTP.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

const Path = "/api/v1/battles/simulate"
const maxRequestBytes = 4096

type Starter[R any] interface {
	Start(context.Context, trial.Selection) (R, error)
}

// Simulation serves same-origin clients: no permissive CORS policy or credentials.
// The concurrency gate bounds CPU even when the requesting client disconnects.
func Simulation[R any](svc Starter[R], maxConcurrent int) http.Handler {
	return simulation(svc.Start, DecodeSelection, maxConcurrent)
}
func simulation[Q, R any](start func(context.Context, Q) (R, error), decode func([]byte) (Q, error), maxConcurrent int) http.Handler {
	if maxConcurrent < 1 {
		panic("simulation capacity must be positive")
	}
	slots := make(chan struct{}, maxConcurrent)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", "POST")
			fail(w, 405, "method_not_allowed")
			return
		}
		media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || media != "application/json" {
			fail(w, 415, "unsupported_media_type")
			return
		}
		buf, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequestBytes))
		if err != nil {
			var large *http.MaxBytesError
			if errors.As(err, &large) {
				fail(w, 413, "request_too_large")
			} else {
				fail(w, 400, "invalid_request")
			}
			return
		}
		req, err := decode(buf)
		if err != nil {
			fail(w, 400, "invalid_request")
			return
		}
		select {
		case slots <- struct{}{}:
			defer func() { <-slots }()
		default:
			w.Header().Set("Retry-After", "1")
			fail(w, 503, "simulation_busy")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		replay, err := start(ctx, req)
		if err != nil {
			switch {
			case errors.Is(err, trial.ErrFormation):
				fail(w, 422, "invalid_formation")
			case errors.Is(err, trial.ErrHero):
				fail(w, 422, "unknown_hero")
			case errors.Is(err, trial.ErrEncounter):
				fail(w, 422, "unknown_encounter")
			case errors.Is(err, context.DeadlineExceeded), errors.Is(err, context.Canceled):
				fail(w, 503, "simulation_unavailable")
			default:
				fail(w, 500, "simulation_failed")
			}
			return
		}
		if ctx.Err() != nil {
			fail(w, 503, "simulation_unavailable")
			return
		}
		data, err := json.Marshal(replay)
		if err != nil {
			fail(w, 500, "simulation_failed")
			return
		}
		_, _ = w.Write(data)
	})
}

func fail(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]map[string]string{"error": {"code": code}})
}

var errJSON = errors.New("invalid request JSON")

// DecodeSelection accepts only the bounded guest intent. Token parsing rejects duplicate and case-insensitive keys, which ordinary
// Go struct decoding silently accepts. No arbitrary nested client objects.
func DecodeSelection(buf []byte) (trial.Selection, error) {
	return decodePicks(buf, "encounterId")
}
func decodePicks(buf []byte, idKey string) (trial.Selection, error) {
	var q trial.Selection
	if len(buf) > maxRequestBytes {
		return q, errJSON
	}
	d := json.NewDecoder(bytes.NewReader(buf))
	err := object(d, map[string]func() error{
		idKey: scalar(d, &q.EncounterID),
		"formation": func() error {
			if !delim(d, '[') {
				return errJSON
			}
			for d.More() {
				var p trial.Pick
				if err := object(d, map[string]func() error{"slot": scalar(d, &p.Slot), "heroId": scalar(d, &p.HeroID)}); err != nil {
					return err
				}
				q.Formation = append(q.Formation, p)
			}
			if !delim(d, ']') {
				return errJSON
			}
			return nil
		},
	})
	if err != nil {
		return q, err
	}
	if _, err = d.Token(); err != io.EOF {
		return q, errJSON
	}
	return q, nil
}

// A JSON null does not assign to a plain Go scalar. Reject it as malformed,
// rather than treating null as an empty ID or slot zero.
func scalar[T string | int](d *json.Decoder, dst *T) func() error {
	return func() error {
		var value *T
		if err := d.Decode(&value); err != nil {
			return err
		}
		if value == nil {
			return errJSON
		}
		*dst = *value
		return nil
	}
}

func object(d *json.Decoder, fields map[string]func() error) error {
	if !delim(d, '{') {
		return errJSON
	}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return err
		}
		name, ok := key.(string)
		if !ok {
			return errJSON
		}
		read, ok := fields[name]
		if !ok {
			return errJSON
		}
		if err := read(); err != nil {
			return err
		}
		delete(fields, name)
	}
	if len(fields) != 0 || !delim(d, '}') {
		return errJSON
	}
	return nil
}

func delim(d *json.Decoder, want json.Delim) bool {
	v, err := d.Token()
	return err == nil && v == want
}
