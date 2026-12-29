package kits

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/effects"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/roster"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/world"
)

const repoRoot = "../../../../../"
const contentDir = repoRoot + "content/catalog/enhanced/v1/"

func read(t *testing.T, path string) []byte {
	t.Helper()
	d, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func canonical(t *testing.T) (*roster.Roster, *Catalog, []byte, []byte) {
	t.Helper()
	r, err := roster.Load(bytes.NewReader(read(t, repoRoot+"content/catalog/v1/roster.json")), bytes.NewReader(read(t, repoRoot+"content/acquisition/v1/pool.json")), bytes.NewReader(read(t, repoRoot+"content/catalog/wave2/v1/extension.json")))
	if err != nil {
		t.Fatal(err)
	}
	e, m := read(t, contentDir+"effects.json"), read(t, contentDir+"kits.json")
	c, err := Load(bytes.NewReader(e), bytes.NewReader(m), r)
	if err != nil {
		t.Fatal(err)
	}
	return r, c, e, m
}
func TestCanonicalPinnedKitCatalog(t *testing.T) {
	r, c, raw, manifest := canonical(t)
	if c.Version() != KitVersion {
		t.Fatal("wrong version")
	}
	es, ms := c.Digests()
	if es != EffectsSHA256 || ms != ManifestSHA256 {
		t.Fatal("wrong digests")
	}
	var source struct{ Heroes []struct{ HeroID string } }
	if err := json.Unmarshal(read(t, repoRoot+"content/catalog/v1/roster.json"), &source); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, h := range source.Heroes {
		want = append(want, h.HeroID)
	}
	slices.Sort(want)
	if !slices.Equal(c.AllowedIDs(), want) {
		t.Fatal("slice does not match original ten")
	}
	for _, id := range r.IDs() {
		if c.HasHero(id) != slices.Contains(want, id) {
			t.Fatalf("wrong v3 slice entitlement %s", id)
		}
	}
	if len(c.Secondaries()) != 4 {
		t.Fatal("wrong number of secondaries")
	}
	m, sec, ids := c.Manifest(), c.Secondaries(), c.AllowedIDs()
	m.Kits[0].Secondary.BindingIDs[0] = "corrupt"
	m.Kits[0].Passive.BindingIDs[0] = "corrupt"
	m.AllowedHeroIDs[0] = "corrupt"
	m.BaselineAuthored[0].BindingID = "corrupt"
	delete(sec, "orra")
	ids[0] = "corrupt"
	exposed := c.Effects()
	*exposed = effects.Catalog{}
	if !c.Effects().HasDefinition("orra-canopy") {
		t.Fatal("exposed catalogue aliases pinned handle")
	}
	if reflect.DeepEqual(m, c.Manifest()) || len(c.Secondaries()) != 4 || !slices.Equal(c.AllowedIDs(), want) {
		t.Fatal("metadata copy aliases server content")
	}
	for _, caseData := range []struct {
		name        string
		effect, kit []byte
	}{
		{"changed effect bytes", append(slices.Clone(raw), ' '), manifest},
		{"changed manifest bytes", raw, append(slices.Clone(manifest), ' ')},
		{"absent effect", nil, manifest},
		{"absent manifest", raw, nil},
	} {
		t.Run(caseData.name, func(t *testing.T) {
			if _, err := Load(bytes.NewReader(caseData.effect), bytes.NewReader(caseData.kit), r); err == nil {
				t.Fatal("unreviewed bytes accepted")
			}
		})
	}
}
func TestManifestSemanticDefenses(t *testing.T) {
	r, c, raw, _ := canonical(t)
	for _, tc := range []struct {
		name   string
		mutate func(*Manifest)
	}{
		{"wrong signature", func(m *Manifest) { m.Kits[0].SignatureID = "invented" }},
		{"secondary references passive", func(m *Manifest) { m.Kits[0].Secondary.BindingIDs = m.Kits[0].Passive.BindingIDs }},
		{"duplicate enhanced hero", func(m *Manifest) { m.Kits[1].HeroID = m.Kits[0].HeroID }},
		{"missing passive component", func(m *Manifest) { m.Kits[0].Passive.BindingIDs = nil }},
		{"cooldown overlaps windup/recovery", func(m *Manifest) { m.Kits[0].Secondary.CooldownTicks = 1 }},
		{"false authored baseline identity", func(m *Manifest) { m.BaselineAuthored[0].HeroID = "orra" }},
		{"extra allowed duplicate", func(m *Manifest) { m.AllowedHeroIDs[0] = m.AllowedHeroIDs[1] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := c.Manifest()
			tc.mutate(&m)
			if _, err := validateManifest(m, raw, r, c.Effects()); err == nil {
				t.Fatal("bad authored relationship accepted")
			}
		})
	}
}

type abVariant struct {
	ID                                                        string
	DisableEffects, Groups                                    []string
	Unshielded, Absorbed, HPIntent, ActualLoss, Normalized100 int64
}
type abLineup struct {
	ID                   string
	Attackers, Defenders []string
	OpeningSlot          uint8
	OpeningTick          uint32
}
type abFixtures struct {
	Seed        string
	Lineups     []abLineup
	Variants    []abVariant
	Diagnostics []abLineup
}

// Only the acceptance test can construct omitted-effect A/B catalogues. No
// transport or production loader exposes this option.
func scenarioCatalog(t *testing.T, raw []byte, v abVariant, r *roster.Roster, c *Catalog) *effects.Catalog {
	t.Helper()
	if len(v.DisableEffects) == 0 {
		return c.Effects()
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(raw, &top); err != nil {
		t.Fatal(err)
	}
	disabled := map[string]bool{}
	for _, id := range v.DisableEffects {
		disabled[id] = true
	}
	for _, field := range []string{"effects", "bindings"} {
		var records []map[string]json.RawMessage
		if err := json.Unmarshal(top[field], &records); err != nil {
			t.Fatal(err)
		}
		var kept []map[string]json.RawMessage
		for _, record := range records {
			var id string
			key := "id"
			if field == "bindings" {
				key = "effect"
			}
			if err := json.Unmarshal(record[key], &id); err != nil {
				t.Fatal(err)
			}
			if !disabled[id] {
				kept = append(kept, record)
			}
		}
		data, err := json.Marshal(kept)
		if err != nil {
			t.Fatal(err)
		}
		top[field] = data
	}
	modified, err := json.Marshal(top)
	if err != nil {
		t.Fatal(err)
	}
	alternate, err := effects.LoadCatalog(modified, r.Schools())
	if err != nil {
		t.Fatal(err)
	}
	return alternate
}

type openingHit struct {
	Tick  uint32
	Hit   damage.DamageResolved
	Delta damage.TargetDelta
}

func firstOpening(t *testing.T, result world.Result) openingHit {
	t.Helper()
	for _, step := range result.Ticks {
		for _, h := range step.Effects.Damage.Hits {
			if h.SourceID != "d.kirsa" || h.TargetID != "a.iven" || h.SkillID != "basic" {
				continue
			}
			for _, d := range step.Effects.Damage.Targets {
				if d.TargetID == h.TargetID {
					return openingHit{step.Tick, h, d}
				}
			}
			t.Fatal("opening hit missing target delta")
		}
	}
	t.Fatal("no actual Kirsa→Iven basic in world")
	return openingHit{}
}

func incomingGroups(h damage.DamageResolved) []string {
	var ids []string
	for _, m := range h.Incoming.Copy() {
		ids = append(ids, m.GroupID)
	}
	slices.Sort(ids)
	return ids
}

type lifecycleEvidence struct {
	released                                                     map[string]int
	dot, temper, veyLoop, control, heal, dispel, counterOutgoing int
}

func gather(t *testing.T, result world.Result) lifecycleEvidence {
	t.Helper()
	out := lifecycleEvidence{released: map[string]int{}}
	type application struct{ start, end uint32 }
	periodic := map[damage.ActionKey]application{}
	admitted := map[string]effects.Reaction{}
	for _, step := range result.Ticks {
		for _, e := range step.Actions {
			if e.Kind == world.Release && len(e.Targets) > 0 {
				out.released[e.SkillID]++
			}
		}
		for _, event := range step.Effects.StatusEvents {
			s := event.Status
			if event.Kind != "applied" {
				continue
			}
			switch s.Definition.ID {
			case "neme-embers-dot":
				if s.Origin.SourceID != "a.neme" || s.End-s.Start != 37 || s.Definition.Period != 12 {
					t.Fatal("DoT application lacks expected provenance")
				}
				periodic[s.Origin.Key] = application{s.Start, s.End}
			case "orra-knell":
				if s.Origin.SourceID != "a.orra" || s.End-s.Start != 18 || s.Definition.Blocks != "signature-start" {
					t.Fatal("control not the authored declared status")
				}
				out.control++
			case "vey-loop":
				r, ok := admitted[s.Origin.ParentEventID]
				if !ok || r.BindingID != "vey-loop-on-loss" || r.OwnerID != "a.vey" ||
					r.LockedEnemyID != s.Origin.TargetID || r.Due != step.Tick || r.ActualLoss <= 0 || s.Definition.FactorBPS != 8000 {
					t.Fatalf("counter lacks actual positive basic-loss parent: %+v", s.Origin)
				}
				out.veyLoop++
			case "neme-tempered":
				r, ok := admitted[s.Origin.ParentEventID]
				if !ok || r.BindingID != "neme-temper-on-ko" || r.OwnerID != "a.neme" ||
					r.Due != step.Tick || s.Origin.TargetID != "a.neme" || s.Definition.FactorBPS != 11200 {
					t.Fatal("temper missing causal KO")
				}
				out.temper++
			}
		}
		for _, h := range step.Effects.Damage.Hits {
			for _, m := range h.Outgoing.Copy() {
				if m.GroupID != "return-loop-weaken" {
					continue
				}
				if m.SourceID != "a.vey" || m.TargetID != h.SourceID || m.FactorBPS != 8000 {
					t.Fatal("counter reduced the wrong source")
				}
				out.counterOutgoing++
			}
			if h.EffectID != "neme-embers-dot" {
				continue
			}
			if h.FrozenApplication == nil {
				t.Fatal("periodic hit missing exact freeze identity")
			}
			a, ok := periodic[*h.FrozenApplication]
			if !ok || step.Tick <= a.start || step.Tick >= a.end || (step.Tick-a.start)%12 != 0 ||
				h.CoefficientBPS != 3000 || h.Channel != damage.Arcane {
				t.Fatalf("invalid authored DoT timing/proof at %d", step.Tick)
			}
			out.dot++
		}
		for _, h := range step.Effects.Damage.Heals {
			if h.EffectID == "iven-bridge" {
				if h.SourceID != "a.iven" || h.Amount != 41 || h.CoefficientBPS != 4500 {
					t.Fatal("wrong bridge resolved heal")
				}
				out.heal++
			}
		}
		for _, e := range step.Effects.AppliedDispels {
			if e.Origin.EffectID == "vey-snip" {
				if e.Origin.SourceID != "a.vey" || e.Removes != effects.Shield || e.AppliesAt != step.Tick {
					t.Fatal("wrong shield dispel due boundary")
				}
				out.dispel++
			}
		}
		for _, r := range step.Effects.Admitted {
			if r.Due != step.Tick+1 {
				t.Fatal("reaction due in wrong tick")
			}
			if r.BindingID == "vey-loop-on-loss" || r.BindingID == "neme-temper-on-ko" {
				found := false
				for _, h := range step.Effects.Damage.Hits {
					if h.Key != r.ParentKey || effects.EventID(h.Key) != r.ParentEventID {
						continue
					}
					switch r.BindingID {
					case "vey-loop-on-loss":
						found = h.EffectID == "basic" && h.TargetID == "a.vey" && h.SourceID == r.LockedEnemyID && h.ActualLoss > 0
					case "neme-temper-on-ko":
						for _, d := range step.Effects.Damage.Targets {
							if d.Knockout && d.PrimaryLoss != nil && *d.PrimaryLoss == h.Key && h.EffectID == "neme-embers-dot" && h.SourceID == "a.neme" {
								found = true
							}
						}
					}
				}
				if !found {
					t.Fatal("reactive parent not present in actual damage ledger")
				}
				admitted[r.ParentEventID] = r
			}
		}
	}
	return out
}

func TestActualEnhancedFiveByFiveAB(t *testing.T) {
	r, c, raw, _ := canonical(t)
	var f abFixtures
	if err := json.Unmarshal(read(t, contentDir+"acceptance.json"), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Lineups) != 2 || len(f.Variants) != 5 {
		t.Fatal("missing A/B cases")
	}
	totalLoop, totalTemper := 0, 0
	for _, line := range f.Lineups {
		t.Run(line.ID, func(t *testing.T) {
			ids := append(slices.Clone(line.Attackers), line.Defenders...)
			slices.Sort(ids)
			if !slices.Equal(ids, c.AllowedIDs()) {
				t.Fatal("not ten distinct allowed real heroes")
			}
			loadouts, err := r.Resolve(picks(line.Attackers), picks(line.Defenders), c.Secondaries())
			if err != nil {
				t.Fatal(err)
			}
			var fullKey damage.ActionKey
			for _, variant := range f.Variants {
				t.Run(variant.ID, func(t *testing.T) {
					cat := scenarioCatalog(t, raw, variant, r, c)
					result, err := world.Simulate(context.Background(), cat, loadouts, f.Seed)
					if err != nil {
						t.Fatal(err)
					}
					if len(result.Initial) != 10 || len(result.Final) != 10 || result.EndTick > 1800 ||
						len(result.Ticks) == 0 || !result.Ticks[len(result.Ticks)-1].Effects.Terminal {
						t.Fatal("incomplete actual world")
					}
					o := firstOpening(t, result)
					h := o.Hit
					if o.Tick != line.OpeningTick || h.Key.Root.Owner.Side != damage.Defender || h.Key.Root.Owner.Number != line.OpeningSlot ||
						h.Key.Root.Ordinal != 1 || h.Attack != 86 || h.Mitigation != 32 || h.CoefficientBPS != 10000 ||
						h.Unshielded != variant.Unshielded || h.Absorbed != variant.Absorbed || h.HPIntent != variant.HPIntent ||
						h.ActualLoss != variant.ActualLoss || o.Delta.BeforeHP-o.Delta.AfterHP != variant.ActualLoss ||
						!slices.Equal(incomingGroups(h), variant.Groups) {
						t.Fatalf("wrong actual opening tick=%d hit=%+v HP=%+v", o.Tick, h, o.Delta)
					}
					for _, m := range h.Incoming.Copy() {
						if m.TargetID != "a.iven" || m.FactorBPS != 5000 ||
							(m.GroupID == "opening-team-ward" && m.SourceID != "a.orra") ||
							(m.GroupID == "opening-personal-ward" && m.SourceID != "a.iven") {
							t.Fatal("wrong source in damage evidence")
						}
					}
					if variant.Absorbed > 0 && (h.Shield == nil || h.Shield.SourceID != "a.iven" || h.Shield.EffectID != "iven-string-shield" || h.Shield.Points != 10) {
						t.Fatal("not Iven's actual one-use shield")
					}
					if variant.ID == "full" {
						fullKey = h.Key
					} else if h.Key != fullKey {
						t.Fatal("A/B changed compared action identity")
					}
					evidence := gather(t, result)
					totalLoop += evidence.veyLoop
					totalTemper += evidence.temper
					if variant.ID == "full" {
						verifyOpeningStatuses(t, result, line.ID)
						if line.ID == "opening-right" && evidence.counterOutgoing == 0 {
							t.Fatal("no actual countered attacker outgoing hit")
						}
						for _, k := range c.Manifest().Kits {
							if evidence.released[k.Secondary.SkillID] == 0 {
								t.Fatalf("real match never released %s", k.Secondary.SkillID)
							}
						}
						if evidence.dot == 0 || evidence.control == 0 || evidence.heal == 0 || evidence.dispel == 0 {
							t.Fatalf("missing real diverse effect ledger: %+v", evidence)
						}
						reversed := slices.Clone(loadouts)
						slices.Reverse(reversed)
						second, err := world.Simulate(context.Background(), cat, reversed, f.Seed)
						if err != nil || !reflect.DeepEqual(result, second) {
							t.Fatal("actual replay changes under input order")
						}
					}
					t.Logf("real tick %d Kirsa→Iven: unshielded=%d shield=%d intent=%d actualLoss=%d incoming=%v; endTick=%d outcome=%s; releases=%v dot=%d counter=%d temper=%d",
						o.Tick, h.Unshielded, h.Absorbed, h.HPIntent, h.ActualLoss, incomingGroups(h), result.EndTick, result.Outcome, evidence.released, evidence.dot, evidence.veyLoop, evidence.temper)
				})
			}
		})
	}
	if totalLoop == 0 || totalTemper == 0 {
		t.Fatalf("actual causal passives absent: Vey=%d Neme=%d", totalLoop, totalTemper)
	}
}

func verifyOpeningStatuses(t *testing.T, result world.Result, lineupID string) {
	t.Helper()
	wantAllies := map[string]bool{}
	for _, f := range result.Initial {
		if f.Actor.Slot.Side == damage.Attacker {
			wantAllies[f.Actor.ID] = true
		}
	}
	team := map[string]bool{}
	personal, shield, consumed := false, false, false
	expiredTeam := map[string]bool{}
	expiredPersonal := false
	allyOnlyHit := false
	for _, step := range result.Ticks {
		for _, ev := range step.Effects.StatusEvents {
			s := ev.Status
			if ev.Kind == "ended" && ev.Reason == "expired" {
				if s.Definition.ID == "orra-canopy" && ev.Tick == 32 {
					expiredTeam[s.Origin.TargetID] = true
				}
				if s.Definition.ID == "iven-string" && ev.Tick == 24 {
					expiredPersonal = true
				}
			}
			if ev.Tick != 0 || ev.Kind != "applied" {
				continue
			}
			switch s.Definition.ID {
			case "orra-canopy":
				if s.Origin.SourceID != "a.orra" || !wantAllies[s.Origin.TargetID] || s.Start != 0 || s.End != 32 || s.Definition.FactorBPS != 5000 {
					t.Fatal("team aura scope/lifetime wrong")
				}
				team[s.Origin.TargetID] = true
			case "iven-string":
				personal = s.Origin.SourceID == "a.iven" && s.Origin.TargetID == "a.iven" && s.End == 24 && s.Definition.FactorBPS == 5000
			case "iven-string-shield":
				shield = s.Origin.SourceID == "a.iven" && s.Origin.TargetID == "a.iven" && s.End == 24 && s.Definition.Points == 10
			}
		}
		for _, s := range step.Effects.Damage.ConsumedShields {
			if s.EffectID == "iven-string-shield" {
				if consumed {
					t.Fatal("one-use shield consumed twice")
				}
				consumed = true
			}
		}
		for _, h := range step.Effects.Damage.Hits {
			groups := incomingGroups(h)
			if wantAllies[h.TargetID] && h.TargetID != "a.iven" && step.Tick < 32 && slices.Equal(groups, []string{"opening-team-ward"}) {
				allyOnlyHit = true
			}
			if !wantAllies[h.TargetID] && slices.Contains(groups, "opening-team-ward") {
				t.Fatal("aura leaked to opponent")
			}
		}
	}
	if !reflect.DeepEqual(team, wantAllies) || !reflect.DeepEqual(expiredTeam, wantAllies) || !personal || !expiredPersonal || !shield || !consumed {
		t.Fatalf("incomplete actual startup: team=%v personal=%v shield=%v consumed=%v", team, personal, shield, consumed)
	}
	// Right lineup puts Vey and Iven on front; a real other ally takes
	// a team-only hit without Iven's personal protection in the initial window.
	if lineupID == "opening-right" && !allyOnlyHit {
		t.Fatal("no actual team-only ally hit in diagnostic right opening")
	}
}

func TestCanonicalPassiveAndDispelDiagnostics(t *testing.T) {
	r, c, _, _ := canonical(t)
	var f abFixtures
	if err := json.Unmarshal(read(t, contentDir+"acceptance.json"), &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Diagnostics) != 2 {
		t.Fatal("missing two canonical diagnostic formations")
	}
	for _, line := range f.Diagnostics {
		t.Run(line.ID, func(t *testing.T) {
			ids := append(slices.Clone(line.Attackers), line.Defenders...)
			slices.Sort(ids)
			if !slices.Equal(ids, c.AllowedIDs()) {
				t.Fatal("diagnostic uses other than ten original starters")
			}
			loadouts, err := r.Resolve(picks(line.Attackers), picks(line.Defenders), c.Secondaries())
			if err != nil {
				t.Fatal(err)
			}
			result, err := world.Simulate(context.Background(), c.Effects(), loadouts, f.Seed)
			if err != nil {
				t.Fatal(err)
			}
			switch line.ID {
			case "temper-canonical":
				evidence := gather(t, result)
				empoweredHits := 0
				for _, step := range result.Ticks {
					for _, h := range step.Effects.Damage.Hits {
						for _, m := range h.Outgoing.Copy() {
							if m.GroupID == "tempered-frame-power" && m.SourceID == "a.neme" && h.SourceID == "a.neme" && m.FactorBPS == 11200 {
								empoweredHits++
							}
						}
					}
				}
				if evidence.temper == 0 || empoweredHits == 0 {
					t.Fatalf("canonical Neme DoT KO passive lacks actual followup proof: %+v hits=%d", evidence, empoweredHits)
				}
				t.Logf("full canonical match actual DoT KO temper=%d subsequent empowered hits=%d endTick=%d", evidence.temper, empoweredHits, result.EndTick)
			case "snip-canonical":
				removal := 0
				for _, step := range result.Ticks {
					targets := map[string]bool{}
					for _, d := range step.Effects.AppliedDispels {
						if d.Origin.EffectID == "vey-snip" && d.Origin.SourceID == "d.vey" && d.Removes == effects.Shield && d.AppliesAt == step.Tick {
							targets[d.Origin.TargetID] = true
						}
					}
					for _, e := range step.Effects.StatusEvents {
						if e.Reason == "dispelled" && e.Status.Definition.Op == effects.Shield && targets[e.Status.Origin.TargetID] {
							if e.Status.Start >= step.Tick || !e.Status.Definition.Dispellable {
								t.Fatal("dispel removed wrong shield")
							}
							removal++
						}
					}
				}
				if removal == 0 {
					t.Fatal("no actual old enemy shield dispelled by Vey in full canonical world")
				}
				t.Logf("full canonical match shields removed by Vey=%d endTick=%d", removal, result.EndTick)
			default:
				t.Fatal("unknown diagnostic")
			}
		})
	}
}
