package trial

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

type testCatalog struct{ picks [TeamSize]Pick }

func (c testCatalog) HasHero(id string) bool {
	for _, p := range c.picks {
		if p.HeroID == id {
			return true
		}
	}
	return false
}
func (c testCatalog) Defenders(id string) ([TeamSize]Pick, bool) { return c.picks, id == "sluice-echo" }

type recorder struct{ inputs []Input }

func (r *recorder) Simulate(_ context.Context, in Input) (Input, error) {
	r.inputs = append(r.inputs, in)
	return in, nil
}
func TestSelectionBecomesServerOwnedSnapshot(t *testing.T) {
	c := testCatalog{[TeamSize]Pick{{1, "orra"}, {2, "iven"}, {3, "vey"}, {4, "saeli"}, {5, "drost"}}}
	r := &recorder{}
	noise := make([]byte, 24)
	for i := range noise {
		noise[i] = byte(i)
	}
	s := Service[Input]{c, bytes.NewReader(noise), r}
	unordered := []Pick{c.picks[4], c.picks[1], c.picks[3], c.picks[0], c.picks[2]}
	result, err := s.Start(context.Background(), Selection{"sluice-echo", unordered})
	if err != nil {
		t.Fatal(err)
	}
	if result.Attackers != c.picks || result.Defenders != c.picks || result.Seed != "1011121314151617" || result.BattleID != "b-000102030405060708090a0b0c0d0e0f" {
		t.Fatalf("incorrect trusted setup: %+v", result)
	}
}
func TestIllegalTeamNeverStartsEngine(t *testing.T) {
	c := testCatalog{[TeamSize]Pick{{1, "orra"}, {2, "iven"}, {3, "vey"}, {4, "saeli"}, {5, "drost"}}}
	for _, tc := range []struct {
		name string
		edit func(*Selection)
		want error
	}{
		{"missing hero", func(q *Selection) { q.Formation[2].HeroID = "unknown" }, ErrHero},
		{"duplicate hero", func(q *Selection) { q.Formation[2].HeroID = "orra" }, ErrFormation},
		{"duplicate slot", func(q *Selection) { q.Formation[2].Slot = 1 }, ErrFormation},
		{"short formation", func(q *Selection) { q.Formation = q.Formation[:4] }, ErrFormation},
		{"untrusted encounter", func(q *Selection) { q.EncounterID = "custom" }, ErrEncounter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &recorder{}
			s := Service[Input]{Catalog: c, Engine: r}
			q := Selection{"sluice-echo", append([]Pick(nil), c.picks[:]...)}
			tc.edit(&q)
			_, err := s.Start(context.Background(), q)
			if !errors.Is(err, tc.want) || len(r.inputs) != 0 {
				t.Fatalf("result %v, %d simulations", err, len(r.inputs))
			}
		})
	}
}
