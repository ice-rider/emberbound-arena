package trialcatalog

import (
	"bytes"
	"os"
	"testing"
)

func TestLoadReviewedRosterAndOpposingTeam(t *testing.T) {
	b, err := os.ReadFile("../../../content/catalog/v1/roster.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Load(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	h, ok := c.Hero("orra")
	if !ok || h.BaseStats.HP != 1500 || h.BaseStats.IntervalTicks != 32 || h.Signature.ID != "kiln-brace" || h.Signature.AttackBps != 22000 {
		t.Fatalf("bad hero: %+v", h)
	}
	team, ok := c.Defenders("sluice-echo")
	if !ok || team[0].HeroID != "brannoc" || team[4].HeroID != "tovrin" {
		t.Fatal(team)
	}
	if _, err := Load(bytes.NewReader(bytes.Replace(b, []byte("1500"), []byte("9999"), 1))); err == nil {
		t.Fatal("accepted a mutated roster under the original immutable version")
	}
}
