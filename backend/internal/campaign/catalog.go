// Package campaign resolves authoritative campaign battles and projects durable progress.
package campaign

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"

	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

const Version = "campaign.v1"

type Chapter struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
type Archetype struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Tell string `json:"tell"`
}
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}
type Node struct {
	ID, ChapterID, Name, ArchetypeID, Seed string
	RequiresAll                            []string
	Defenders                              [trial.TeamSize]trial.Pick
	FirstClearCoins, CoinsPerHour          int64
	Map                                    Point
}
type Economy struct{ BaseCoinsPerHour, CapSeconds int64 }
type Catalog struct {
	CampaignVersion, RosterVersion, RulesVersion string
	Economy                                      Economy
	Chapters                                     []Chapter
	Archetypes                                   []Archetype
	Nodes                                        []Node
}

func Load(r io.Reader) (Catalog, error) {
	const digest = "2df5f54789b12203f069222b1e8435ffc2aa49276396aba0dedb17e42730511f"
	raw, err := io.ReadAll(io.LimitReader(r, 512<<10))
	if err != nil {
		return Catalog{}, err
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != digest {
		return Catalog{}, errors.New("unexpected campaign.v1 content digest")
	}
	var c Catalog
	err = json.Unmarshal(raw, &c)
	return c, err
}
func (c Catalog) node(id string) (Node, bool) {
	for _, n := range c.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return Node{}, false
}
