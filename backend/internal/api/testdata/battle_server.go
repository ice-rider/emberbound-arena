// The acceptance suite builds this file explicitly. Go excludes testdata from
// ordinary builds; no user-controlled seed or test mode enters the real server.
package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
)

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: battle-acceptance-server /path/to/roster.json")
	}
	catalogBytes, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	catalog, err := trialcatalog.Load(bytes.NewReader(catalogBytes))
	if err != nil {
		log.Fatal(err)
	}
	// A single request per isolated test server. Identical trusted entropy
	// across the two servers keeps IDs, random draws and tie-breaks comparable.
	identity, err := hex.DecodeString("000102030405060708090a0b0c0d0e0f0000000000000011")
	if err != nil {
		log.Fatal(err)
	}
	service := trial.Service[battle.ResultV2]{
		Catalog: catalog, Entropy: bytes.NewReader(identity),
		Engine: trialengine.Engine{Catalog: catalog},
	}
	server := httptest.NewServer(api.Routes(http.NotFoundHandler(), api.Simulation(service, 1), nil, nil))
	defer server.Close()
	if _, err := fmt.Println(server.URL); err != nil {
		log.Fatal(err)
	}
	// The driver keeps stdin open only while the test is alive. No listener
	// on public interfaces and no process left behind on a failing assertion.
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		log.Fatal(err)
	}
}
