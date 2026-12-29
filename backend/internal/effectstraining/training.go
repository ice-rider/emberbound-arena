// Package effectstraining assembles the reviewed stateless Classic v3 slice.
// It owns no account, persistence, inventory or reward infrastructure.
package effectstraining

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/kits"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/replay"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/roster"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/world"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

const MaxContentBytes = 1 << 20

// Sources are ordered as the three original roster files, enhanced effects,
// and enhanced kit manifest. All are server-selected reviewed bytes.
type Sources [5]io.Reader
type Paths [5]string

func LoadPaths(paths Paths) (*Engine, error) {
	var readers Sources
	for i, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer func() { _ = f.Close() }()
		readers[i] = f
	}
	return Load(readers)
}

func raw(r io.Reader) ([]byte, error) {
	if r == nil {
		return nil, fmt.Errorf("missing training content")
	}
	b, err := io.ReadAll(io.LimitReader(r, MaxContentBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxContentBytes {
		return nil, fmt.Errorf("training content limit exceeded")
	}
	return b, nil
}
func sha(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// Engine references immutable loaded catalogues. Per-battle state is created
// by world.Simulate, never shared across accounts or API calls.
type Engine struct {
	roster   *roster.Roster
	kits     *kits.Catalog
	snapshot replay.CatalogSnapshot
}

func Load(s Sources) (*Engine, error) {
	var inputs [5][]byte
	for i, reader := range s {
		b, err := raw(reader)
		if err != nil {
			return nil, err
		}
		inputs[i] = b
	}
	r, err := roster.Load(bytes.NewReader(inputs[0]), bytes.NewReader(inputs[1]), bytes.NewReader(inputs[2]))
	if err != nil {
		return nil, err
	}
	k, err := kits.Load(bytes.NewReader(inputs[3]), bytes.NewReader(inputs[4]), r)
	if err != nil {
		return nil, err
	}
	effectSHA, manifestSHA := k.Digests()
	return &Engine{roster: r, kits: k, snapshot: replay.CatalogSnapshot{
		RosterSHA256: sha(inputs[0]), ShoalSHA256: sha(inputs[1]), Wave2SHA256: sha(inputs[2]),
		EffectsSHA256: effectSHA, AdapterVersion: world.AdapterVersion, WorldVersion: world.WorldVersion,
		ScheduleVersion: k.Version(), ScheduleSHA256: manifestSHA,
	}}, nil
}

func (e *Engine) HasHero(id string) bool { return e != nil && e.kits.HasHero(id) }

func (e *Engine) Simulate(ctx context.Context, in trial.Input) (replay.Result, error) {
	if in.EncounterID != trial.EffectsEncounter {
		return replay.Result{}, trial.ErrEncounter
	}
	if _, err := trial.CanonicalTeam(in.Attackers[:], e.HasHero); err != nil {
		return replay.Result{}, err
	}
	if _, err := trial.CanonicalTeam(in.Defenders[:], e.HasHero); err != nil {
		return replay.Result{}, err
	}
	loadouts, err := e.roster.Resolve(in.Attackers, in.Defenders, e.kits.Secondaries())
	if err != nil {
		return replay.Result{}, err
	}
	result, err := world.Simulate(ctx, e.kits.Effects(), loadouts, in.Seed)
	if err != nil {
		return replay.Result{}, err
	}
	if err = ctx.Err(); err != nil {
		return replay.Result{}, err
	}
	return replay.Build(in.BattleID, e.snapshot, result)
}

func (e *Engine) Routes(entropy io.Reader, capacity int) func(*http.ServeMux) {
	s := trial.EffectsTrainingService[replay.Result]{Catalog: e, Entropy: entropy, Engine: e}
	return api.EffectsTrainingRoutes[replay.Result](s, capacity)
}

// Handler is exactly the same route used by the normal API and Worker
// bridge. There is no alternate WASM simulator, decoder or serialization.
func (e *Engine) Handler(entropy io.Reader, capacity int) http.Handler {
	mux := http.NewServeMux()
	e.Routes(entropy, capacity)(mux)
	return mux
}
