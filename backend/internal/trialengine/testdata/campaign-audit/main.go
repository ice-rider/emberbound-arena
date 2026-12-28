// Command campaign-audit replays fixed, public formations through the shipped domain.
// Run from backend: go run ./internal/trialengine/testdata/campaign-audit
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"

	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
)

func main() {
	roster, err := os.Open("../content/catalog/v1/roster.json")
	if err != nil {
		log.Fatal(err)
	}
	defer roster.Close()
	catalog, err := trialcatalog.Load(roster)
	if err != nil {
		log.Fatal(err)
	}
	data, err := os.ReadFile("../content/campaign/v1/campaign.json")
	if err != nil {
		log.Fatal(err)
	}
	var campaign struct {
		Nodes []struct {
			ID, Seed  string
			Defenders [trial.TeamSize]trial.Pick
		}
	}
	if err = json.Unmarshal(data, &campaign); err != nil {
		log.Fatal(err)
	}
	teams := [][trial.TeamSize]string{
		{"orra", "vey", "iven", "saeli", "kirsa"},
		{"brannoc", "orra", "tovrin", "neme", "elun"},
		{"orra", "brannoc", "tovrin", "saeli", "drost"},
		{"brannoc", "vey", "neme", "kirsa", "elun"},
		{"orra", "brannoc", "elun", "iven", "saeli"},
		{"brannoc", "orra", "vey", "iven", "saeli"},
	}
	sim := trialengine.Engine{Catalog: catalog}
	fmt.Println("node,formation,winner,ticks,seed")
	for _, n := range campaign.Nodes {
		won := false
		for i, t := range teams {
			var picks [trial.TeamSize]trial.Pick
			for slot, h := range t {
				picks[slot] = trial.Pick{Slot: slot + 1, HeroID: h}
			}
			result, err := sim.Simulate(context.Background(), trial.Input{BattleID: "b-00000000000000000000000000000001", EncounterID: n.ID, Seed: n.Seed, Attackers: picks, Defenders: n.Defenders})
			if err != nil {
				log.Fatalf("%s team %d: %v", n.ID, i+1, err)
			}
			won = won || result.Outcome == "attacker_win"
			fmt.Printf("%s,%d,%s,%d,%s\n", n.ID, i+1, result.Outcome, result.EndTick, n.Seed)
		}
		if !won {
			log.Fatalf("%s has no demonstrated clear", n.ID)
		}
	}
}
