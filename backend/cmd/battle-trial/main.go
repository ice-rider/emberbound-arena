package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"io"
	"log"
	"os"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		log.Fatal(err)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	o, err := parseOptions(args, os.Stderr)
	if err != nil {
		return err
	}
	entropy, err := o.entropy(rand.Reader)
	if err != nil {
		return err
	}
	file, err := os.Open(o.catalog)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	catalog, err := trialcatalog.Load(file)
	if err != nil {
		return err
	}
	reqBody := stdin
	if o.request != "-" {
		f, err := os.Open(o.request)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		reqBody = f
	}
	svc := trial.Service[battle.ResultV2]{Catalog: catalog, Entropy: entropy, Engine: trialengine.Engine{Catalog: catalog}}
	// Use the identical bounded parser and service for file/stdin and HTTP clients.
	body, err := io.ReadAll(io.LimitReader(reqBody, 4097))
	if err != nil {
		return err
	}
	selection, err := api.DecodeSelection(body)
	if err != nil {
		return err
	}
	replay, err := svc.Start(context.Background(), selection)
	if err != nil {
		return err
	}
	return json.NewEncoder(stdout).Encode(replay)
}
