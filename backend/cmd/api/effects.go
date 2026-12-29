package main

import (
	"crypto/rand"
	"net/http"
	"os"
	"path/filepath"

	"github.com/ice-rider/emberbound-arena/backend/internal/effectstraining"
)

func effectsTrainingRoutes(rosterPath, poolPath string) (func(*http.ServeMux), error) {
	wave2 := os.Getenv("WAVE2_CATALOG_PATH")
	if wave2 == "" {
		wave2 = filepath.Join(filepath.Dir(rosterPath), "../wave2/v1/extension.json")
	}
	effects := os.Getenv("ENHANCED_EFFECTS_PATH")
	if effects == "" {
		effects = filepath.Join(filepath.Dir(rosterPath), "../enhanced/v1/effects.json")
	}
	kits := os.Getenv("ENHANCED_KITS_PATH")
	if kits == "" {
		kits = filepath.Join(filepath.Dir(rosterPath), "../enhanced/v1/kits.json")
	}
	engine, err := effectstraining.LoadPaths(effectstraining.Paths{rosterPath, poolPath, wave2, effects, kits})
	if err != nil {
		return nil, err
	}
	return engine.Routes(rand.Reader, 4), nil
}
