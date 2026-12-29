// Command balance-audit runs the real isolated wave2 Go adapter without an account or web API.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
	"os"
	"path/filepath"
	"slices"
)

type result struct {
	Outcome, Reason string
	Tick            uint32
	ReplaySHA256    string
}
type count struct{ Attacker, Defender, Draw int }

func (c *count) record(s string) {
	switch s {
	case "attacker_win":
		c.Attacker++
	case "defender_win":
		c.Defender++
	case "draw":
		c.Draw++
	default:
		panic("unknown outcome: " + s)
	}
}
func reflected(s string) string {
	if s == "attacker_win" {
		return "defender_win"
	}
	if s == "defender_win" {
		return "attacker_win"
	}
	return s
}

type row struct {
	fixture
	Original, Reflected, SwapA13 result
	FirstDivergence              *divergence `json:",omitempty"`
}
type mirror struct {
	ID, Seed        string
	Team            team
	Result          result
	FirstDivergence *divergence `json:",omitempty"`
}
type hero struct {
	Appearances, AttackAppearances                                        int
	Slots                                                                 [5]int
	Damage, Heal, ShieldAbsorbed, Signatures, AppearancesWithoutSignature int
}
type evidence struct {
	Case    string
	Initial []battle.InitialV2
	Events  []battle.EventV2
}
type report struct {
	Schema, Rules, Catalog                                       string
	TickMS                                                       int
	Original, Reflected, SwapA13, ExactMirror                    count
	Matrix                                                       map[string]count
	PairOutcomeMismatches, PairTimeMismatches, ChangedBySlotSwap int
	MedianTick                                                   float64
	P90Tick, MaxTick                                             uint32
	Heroes                                                       map[string]*hero
	Rows                                                         []row
	Mirrors                                                      []mirror
	Fastest                                                      evidence
}

func load(root string) (trialengine.Wave2Engine, error) {
	var zero trialengine.Wave2Engine
	files := [3]string{"catalog/v1/roster.json", "acquisition/v1/pool.json", "catalog/wave2/v1/extension.json"}
	var data [3][]byte
	for i, f := range files {
		b, e := os.ReadFile(filepath.Join(root, f))
		if e != nil {
			return zero, e
		}
		data[i] = b
	}
	c, e := trialcatalog.Load(bytes.NewReader(data[0]))
	if e != nil {
		return zero, e
	}
	c, _, e = c.WithRecruits(bytes.NewReader(data[1]))
	if e != nil {
		return zero, e
	}
	c, e = c.WithWave2(bytes.NewReader(data[2]))
	return trialengine.Wave2Engine{Catalog: c}, e
}

func simulate(engine trialengine.Wave2Engine, id, seed string, a, d team) (battle.ResultV2, result, error) {
	r, e := engine.Simulate(context.Background(), trial.Input{BattleID: id, Seed: seed, EncounterID: trial.Wave2Encounter, Attackers: a.picks(), Defenders: d.picks()})
	if e != nil {
		return r, result{}, e
	}
	b, e := json.Marshal(r)
	if e != nil {
		return r, result{}, e
	}
	return r, result{r.Outcome, r.Reason, r.EndTick, fmt.Sprintf("%x", sha256.Sum256(b))}, nil
}

func measure(r battle.ResultV2, totals map[string]*hero) {
	ids := map[string]string{}
	cast := map[string]bool{}
	for _, f := range r.InitialFighters {
		ids[f.FighterID] = f.HeroID
		if totals[f.HeroID] == nil {
			totals[f.HeroID] = new(hero)
		}
		t := totals[f.HeroID]
		t.Appearances++
		t.Slots[f.Slot-1]++
		if f.Side == "attacker" {
			t.AttackAppearances++
		}
	}
	for _, e := range r.Events {
		switch e.Kind {
		case "damage":
			totals[ids[e.Actor]].Damage += e.Amount
		case "heal":
			totals[ids[e.Actor]].Heal += e.Amount
		case "shield_absorb":
			totals[ids[e.Target]].ShieldAbsorbed += e.Amount
		case "cast":
			if e.Skill != "basic" {
				totals[ids[e.Actor]].Signatures++
				cast[e.Actor] = true
			}
		}
	}
	for fighter, id := range ids {
		if !cast[fighter] {
			totals[id].AppearancesWithoutSignature++
		}
	}
}

func audit(engine trialengine.Wave2Engine) (report, error) {
	rep := report{Schema: "gd06.balance.v1", Rules: battle.RulesVersionV2, Catalog: trialcatalog.ExtendedWave2Version, TickMS: battle.TickMS, Matrix: map[string]count{}, Heroes: map[string]*hero{}}
	var ticks []uint32
	fastest := uint32(^uint32(0))
	for n, f := range fixtures() {
		r, o, e := simulate(engine, f.ID, f.Seed, f.A, f.D)
		if e != nil {
			return rep, e
		}
		opposite, flip, e := simulate(engine, f.ID+"-r", f.Seed, f.D, f.A)
		if e != nil {
			return rep, e
		}
		p := f.A
		p[0], p[2] = p[2], p[0]
		_, pos, e := simulate(engine, f.ID+"-p", f.Seed, p, f.D)
		if e != nil {
			return rep, e
		}
		row := row{fixture: f, Original: o, Reflected: flip, SwapA13: pos}
		if reflected(o.Outcome) != flip.Outcome {
			row.FirstDivergence = firstDivergence(r, opposite)
		}
		rep.Rows = append(rep.Rows, row)
		rep.Original.record(o.Outcome)
		rep.Reflected.record(flip.Outcome)
		rep.SwapA13.record(pos.Outcome)
		if reflected(o.Outcome) != flip.Outcome {
			rep.PairOutcomeMismatches++
		}
		if o.Tick != flip.Tick {
			rep.PairTimeMismatches++
		}
		if pos.Outcome != o.Outcome {
			rep.ChangedBySlotSwap++
		}
		key := f.AStyle + " vs " + f.DStyle
		cell := rep.Matrix[key]
		cell.record(o.Outcome)
		rep.Matrix[key] = cell
		measure(r, rep.Heroes)
		ticks = append(ticks, r.EndTick)
		if o.Tick < fastest {
			fastest = o.Tick
			rep.Fastest = evidence{f.ID, r.InitialFighters, r.Events}
		}
		if n%100 < 25 {
			same, m, e := simulate(engine, f.ID+"-m", f.Seed, f.A, f.A)
			if e != nil {
				return rep, e
			}
			rep.Mirrors = append(rep.Mirrors, mirror{ID: f.ID + "-m", Seed: f.Seed, Team: f.A, Result: m, FirstDivergence: firstDivergence(same, same)})
			rep.ExactMirror.record(m.Outcome)
		}
	}
	slices.Sort(ticks)
	k := len(ticks)
	rep.MedianTick = float64(ticks[(k-1)/2]+ticks[k/2]) / 2
	rep.P90Tick = ticks[(9*k+9)/10-1]
	rep.MaxTick = ticks[k-1]
	return rep, nil
}

func run() error {
	root := flag.String("content", "../content", "root of the immutable content tree")
	id := flag.String("case", "", "emit one complete original (-r: reflected, -p: swap slots 1/3, -m: self mirror) replay by case ID")
	flag.Parse()
	engine, e := load(*root)
	if e != nil {
		return e
	}
	if *id != "" {
		for _, f := range fixtures() {
			a, d := f.A, f.D
			switch *id {
			case f.ID:
			case f.ID + "-r":
				a, d = d, a
			case f.ID + "-m":
				d = a
			case f.ID + "-p":
				a[0], a[2] = a[2], a[0]
			default:
				continue
			}
			replay, _, err := simulate(engine, *id, f.Seed, a, d)
			if err != nil {
				return err
			}
			return json.NewEncoder(os.Stdout).Encode(replay)
		}
		return fmt.Errorf("unknown case %q", *id)
	}
	rep, e := audit(engine)
	if e != nil {
		return e
	}
	return json.NewEncoder(os.Stdout).Encode(rep)
}
func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, e)
		os.Exit(1)
	}
}
