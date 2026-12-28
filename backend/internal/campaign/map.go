package campaign

import (
	"context"
	"sort"

	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
)

type Hero struct {
	HeroID string `json:"heroId"`
	Level  int    `json:"level"`
}
type NodeView struct {
	ID              string                     `json:"id"`
	ChapterID       string                     `json:"chapterId"`
	Name            string                     `json:"name"`
	ArchetypeID     string                     `json:"archetypeId"`
	RequiresAll     []string                   `json:"requiresAll"`
	Map             Point                      `json:"map"`
	FirstClearCoins int64                      `json:"firstClearCoins"`
	CoinsPerHour    int64                      `json:"coinsPerHour"`
	Status          string                     `json:"status"`
	Defenders       [trial.TeamSize]trial.Pick `json:"defenders"`
}
type MapView struct {
	CampaignVersion string      `json:"campaignVersion"`
	Chapters        []Chapter   `json:"chapters"`
	Archetypes      []Archetype `json:"archetypes"`
	Nodes           []NodeView  `json:"nodes"`
	Heroes          []Hero      `json:"heroes"`
}

func status(n Node, s State) string {
	if s.Clears[n.ID] {
		return "cleared"
	}
	for _, p := range n.RequiresAll {
		if !s.Clears[p] {
			return "locked"
		}
	}
	return "available"
}

func (s Service) Map(ctx context.Context, token string) (MapView, error) {
	p, err := s.Ledger.Auth.Authenticate(ctx, token)
	if err != nil {
		return MapView{}, err
	}
	state, err := s.Reader.State(ctx, p.ID, s.Catalog.CampaignVersion)
	if err != nil {
		return MapView{}, err
	}
	c := s.Catalog
	view := MapView{CampaignVersion: c.CampaignVersion, Chapters: c.Chapters, Archetypes: c.Archetypes, Heroes: []Hero{}, Nodes: []NodeView{}}
	for _, n := range c.Nodes {
		view.Nodes = append(view.Nodes, NodeView{ID: n.ID, ChapterID: n.ChapterID, Name: n.Name, ArchetypeID: n.ArchetypeID, RequiresAll: n.RequiresAll, Map: n.Map, FirstClearCoins: n.FirstClearCoins, CoinsPerHour: n.CoinsPerHour, Status: status(n, state), Defenders: n.Defenders})
	}
	for id, l := range state.Levels {
		view.Heroes = append(view.Heroes, Hero{id, l})
	}
	sort.Slice(view.Heroes, func(i, j int) bool { return view.Heroes[i].HeroID < view.Heroes[j].HeroID })
	return view, nil
}
