package inventory

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
)

type OwnedItem struct {
	InstanceID   string `json:"instanceId"`
	DefinitionID string `json:"definitionId"`
	Version      string `json:"definitionVersion"`
	Source       string `json:"sourceNode"`
	EquippedBy   string `json:"equippedBy,omitempty"`
}
type Offer struct {
	FromRank   int      `json:"fromRank"`
	ToRank     int      `json:"toRank"`
	MinLevel   int      `json:"minLevel"`
	Cost       int      `json:"copiesRequired"`
	Remaining  *int64   `json:"remainingCopies"`
	OpenSlots  []string `json:"openedSlots"`
	CanConfirm bool     `json:"canConfirm"`
	Quote      string   `json:"quote"`
}
type Hero struct {
	ID     string `json:"heroId"`
	Level  int    `json:"level"`
	Copies int64  `json:"copies"`
	equipment.Loadout
	Next *Offer `json:"next"`
}
type Choice struct {
	Available bool   `json:"available"`
	Chosen    string `json:"chosenHero,omitempty"`
}
type View struct {
	Version string      `json:"equipmentVersion"`
	Heroes  []Hero      `json:"heroes"`
	Items   []OwnedItem `json:"items"`
	Choice  Choice      `json:"starterCopyChoice"`
}
type Reader interface {
	Read(context.Context, string) (View, error)
}
type Work interface {
	Snapshot(context.Context) (View, error)
	Set(context.Context, string, string, string) error
	Ascend(context.Context, string, int, int) error
	Choose(context.Context, string) error
}
type Service struct {
	Auth     ledger.Auth
	Reader   Reader
	Commands ledger.Service[Work]
	Rules    Rules
	Role     func(string) string
}

func (s Service) offers(v *View) {
	v.Version = Version
	for i := range v.Heroes {
		h := &v.Heroes[i]
		h.Next = nil
		if h.Rank < 0 || h.Rank+1 >= len(s.Rules.Ranks) {
			continue
		}
		r := s.Rules.Ranks[h.Rank+1]
		o := Offer{FromRank: h.Rank, ToRank: r.Rank, MinLevel: r.MinLevel, Cost: r.Copies, OpenSlots: r.OpenedSlots}
		o.CanConfirm = h.Level >= r.MinLevel && h.Copies >= int64(r.Copies)
		if h.Copies >= int64(r.Copies) {
			left := h.Copies - int64(r.Copies)
			o.Remaining = &left
		}
		o.Quote = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s:%s:%d:%d:%d:%d:%d", Version, h.ID, h.Rank, h.Level, h.Copies, h.Revision, r.Copies))))
		h.Next = &o
	}
}
func (s Service) Read(ctx context.Context, token string) (View, error) {
	p, e := s.Auth.Authenticate(ctx, token)
	if e != nil {
		return View{}, e
	}
	v, e := s.Reader.Read(ctx, p.ID)
	if e == nil {
		s.offers(&v)
	}
	return v, e
}

// A nil instance explicitly unequips a slot. Revision zero is a valid precondition.
type Change struct {
	Hero     string  `json:"heroId"`
	Slot     string  `json:"slot"`
	Instance *string `json:"instanceId"`
	Revision int64   `json:"expectedRevision"`
}
type Promotion struct {
	Hero  string `json:"heroId"`
	Quote string `json:"quote"`
}
type Pick struct {
	Hero string `json:"heroId"`
}

func findHero(v View, id string) (Hero, error) {
	for _, h := range v.Heroes {
		if h.ID == id {
			return h, nil
		}
	}
	return Hero{}, ErrUnknown
}
func (s Service) execute(ctx context.Context, token, key, kind string, intent any, fn func(context.Context, Work, View) error) (json.RawMessage, error) {
	cmd, e := ledger.NewCommand(key, "inventory."+kind, 1, intent)
	if e != nil {
		return nil, e
	}
	return s.Commands.Execute(ctx, token, cmd, func(ctx context.Context, tx ledger.Tx[Work]) (json.RawMessage, error) {
		w := tx.Ports()
		before, e := w.Snapshot(ctx)
		if e != nil {
			return nil, e
		}
		s.offers(&before)
		if e = fn(ctx, w, before); e != nil {
			return nil, e
		}
		after, e := w.Snapshot(ctx)
		if e != nil {
			return nil, e
		}
		s.offers(&after)
		return json.Marshal(after)
	})
}
func (s Service) Equip(ctx context.Context, token, key string, q Change) (json.RawMessage, error) {
	return s.execute(ctx, token, key, "equip", q, func(ctx context.Context, w Work, v View) error {
		h, e := findHero(v, q.Hero)
		if e != nil {
			return e
		}
		if h.Revision != q.Revision {
			return ErrStale
		}
		if !slices.Contains(s.Rules.Slots, q.Slot) {
			return ErrSlot
		}
		current := ""
		for _, i := range h.Items {
			if i.Slot == q.Slot {
				current = i.InstanceID
			}
		}
		if q.Instance == nil {
			if current == "" {
				return nil
			}
			return w.Set(ctx, h.ID, q.Slot, "")
		}
		for _, i := range v.Items {
			if i.InstanceID != *q.Instance {
				continue
			}
			if i.Version != Version || !s.Rules.Compatible(i.DefinitionID, q.Slot, s.Role(h.ID), h.Rank) {
				return ErrSlot
			}
			if i.EquippedBy != "" && i.EquippedBy != h.ID {
				return ErrEquipped
			}
			if current == i.InstanceID {
				return nil
			}
			return w.Set(ctx, h.ID, q.Slot, i.InstanceID)
		}
		return ErrUnknown
	})
}
func (s Service) Promote(ctx context.Context, token, key string, q Promotion) (json.RawMessage, error) {
	return s.execute(ctx, token, key, "ascend", q, func(ctx context.Context, w Work, v View) error {
		h, e := findHero(v, q.Hero)
		if e != nil {
			return e
		}
		if h.Next == nil {
			return ErrRecipe
		}
		if h.Next.Quote != q.Quote {
			return ErrStale
		}
		if !h.Next.CanConfirm {
			return ErrRecipe
		}
		return w.Ascend(ctx, h.ID, h.Rank, h.Next.Cost)
	})
}
func (s Service) Choose(ctx context.Context, token, key string, q Pick) (json.RawMessage, error) {
	return s.execute(ctx, token, key, "choice", q, func(ctx context.Context, w Work, v View) error {
		if _, e := findHero(v, q.Hero); e != nil {
			return e
		}
		if !slices.Contains(s.Rules.StarterCopyChoice.EligibleHeroIDs, q.Hero) {
			return ErrChoice
		}
		if v.Choice.Chosen == q.Hero {
			return nil
		}
		if !v.Choice.Available {
			return ErrChoice
		}
		return w.Choose(ctx, q.Hero)
	})
}
