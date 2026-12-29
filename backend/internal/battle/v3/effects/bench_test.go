package effects

import (
	"fmt"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/battle/v3/damage"
)

// A synthetic full virtual timeline with two five-actor teams and active
// effects; not a full playable v3 simulation or a device performance SLA.
func BenchmarkVirtualTimeline(b *testing.B) {
	r := map[string]School{"hero": Kiln}
	ward := Definition{ID: "aura", Op: Modify, Selector: Selector{Which: AllAllies}, Group: "ward", FactorBPS: 5000, Ticks: 1801, SourceDeath: Remove}
	response := Definition{ID: "response", Op: Shield, Selector: Selector{Which: Self}, Mode: damage.StrongestSingleHit, Points: 1, Ticks: 4, SourceDeath: Persist}
	c, err := compile([]damage.Group{{ID: "ward", Stage: damage.Incoming, Policy: damage.Replace, MaxStacks: 1}}, []Definition{ward, response}, []Binding{
		{ID: "aura-start", Owner: "hero", When: BattleStart, Effect: ward.ID},
		{ID: "response-on-loss", Owner: "hero", When: HPLoss, ListenTo: "basic", Effect: response.ID}}, r)
	if err != nil {
		b.Fatal(err)
	}
	var actors []Actor
	for side := damage.Attacker; side <= damage.Defender; side++ {
		for slot := uint8(1); slot <= 5; slot++ {
			actors = append(actors, cActor(c, fmt.Sprintf("s%d-%d", side, slot), "hero", side, slot, 1000000, 10))
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := NewState(c, actors)
		if err != nil {
			b.Fatal(err)
		}
		for !s.Terminal() {
			f, err := s.BeginTick()
			if err != nil {
				b.Fatal(err)
			}
			input := Declarations{}
			if f.Tick()%4 == 0 {
				for j, a := range actors {
					input.Direct = append(input.Direct, basic(a.ID, actors[(j+5)%10].ID, f.Tick()/4+1))
				}
			}
			s, _, err = f.Resolve(input)
			if err != nil {
				b.Fatal(err)
			}
		}
		if s.NextTick() != damage.MaxTick+1 {
			b.Fatal("premature terminal")
		}
	}
}
