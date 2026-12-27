package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
)

func TestTrialCLIMatchesFullHTTPReplay(t *testing.T) {
	const roster = "../../../content/catalog/v1/roster.json"
	const example = "../../../contracts/api/v1/examples/simulate-request.json"
	const id = "b-000102030405060708090a0b0c0d0e0f"
	const seed = "1011121314151617"
	raw, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	var cli bytes.Buffer
	if err := run([]string{"-catalog", roster, "-request", example, "-battle-id", id, "-seed", seed}, bytes.NewReader(nil), &cli); err != nil {
		t.Fatal(err)
	}
	catalogFile, err := os.Open(roster)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = catalogFile.Close() }()
	catalog, err := trialcatalog.Load(catalogFile)
	if err != nil {
		t.Fatal(err)
	}
	entropy, err := (options{battleID: id, seed: seed}).entropy(nil)
	if err != nil {
		t.Fatal(err)
	}
	service := trial.Service[battle.ResultV2]{Catalog: catalog, Entropy: entropy, Engine: trialengine.Engine{Catalog: catalog}}
	// Same production route transport, real immutable roster, pure v2 engine, no mocks.
	httpReq := httptest.NewRequest(http.MethodPost, api.Path, bytes.NewReader(raw))
	httpReq.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	api.Simulation[battle.ResultV2](service, 1).ServeHTTP(w, httpReq)
	if w.Code != 200 {
		t.Fatalf("HTTP %d: %s", w.Code, w.Body.String())
	}
	if !bytes.Equal(bytes.TrimSpace(cli.Bytes()), w.Body.Bytes()) {
		t.Fatal("HTTP replay differs from CLI")
	}
	var r battle.ResultV2
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if len(r.InitialFighters) != 10 || r.ContractVersion != "battle.v2" || r.Outcome != "attacker_win" || r.EndTick != 955 || len(r.Events) != 1129 {
		t.Fatalf("unexpected golden summary: %s tick=%d events=%d", r.Outcome, r.EndTick, len(r.Events))
	}
	digest := sha256.Sum256(w.Body.Bytes())
	// Full canonical event-by-event replay fingerprint; not just an expected winner.
	const golden = "6533fb924ef62a14e2a75dc5d074b04e4c934a4027d499d69c1ee8cbfcf591a7"
	if hex.EncodeToString(digest[:]) != golden {
		t.Fatalf("golden replay changed: %x", digest)
	}
	for _, private := range [][]byte{[]byte(`"seed"`), []byte(`"loadoutId"`), []byte(`"rewards"`), []byte(`"stats"`)} {
		if bytes.Contains(w.Body.Bytes(), private) {
			t.Fatalf("leaked private field %s", private)
		}
	}
}
