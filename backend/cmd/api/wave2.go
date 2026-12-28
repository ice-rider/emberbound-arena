package main

import (
	"crypto/rand"
	"net/http"
	"os"
	"path/filepath"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
)

func wave2TrainingRoutes(base trialcatalog.Catalog, rosterPath string) (func(*http.ServeMux), error) {
	path := os.Getenv("WAVE2_CATALOG_PATH")
	if path == "" {
		path = filepath.Join(filepath.Dir(rosterPath), "../wave2/v1/extension.json")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer func() { _ = f.Close() }()
	isolated, e := base.WithWave2(f)
	if e != nil {
		return nil, e
	}
	svc := trial.MatchService[battle.ResultV2]{Catalog: isolated, Entropy: rand.Reader, Engine: trialengine.Wave2Engine{Catalog: isolated}}
	return api.Wave2Routes[battle.ResultV2](svc, 4), nil
}
