// Package guest models durable, server-owned anonymous identities.
package guest

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"
)

const Lifetime = 30 * 24 * time.Hour

var ErrUnauthenticated = errors.New("guest credential missing or invalid")

type Profile struct {
	ID        string    `json:"id"`
	CreatedAt time.Time `json:"createdAt"`
}
type Item struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}
type Store interface {
	Create(context.Context, [32]byte, time.Duration) (Profile, error)
	Resolve(context.Context, [32]byte) (Profile, error)
	Inventory(context.Context, string) ([]Item, error)
}
type Service struct{ Store Store }

// Enter issues a new bearer only when there is no cookie. A rejected credential
// never silently overwrites a player's identity or creates another profile.
func (s Service) Enter(ctx context.Context, token string) (Profile, string, error) {
	if token != "" {
		p, err := s.Authenticate(ctx, token)
		return p, "", err
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Profile{}, "", err
	}
	p, err := s.Store.Create(ctx, sha256.Sum256(raw[:]), Lifetime)
	if err != nil {
		return Profile{}, "", err
	}
	return p, base64.RawURLEncoding.EncodeToString(raw[:]), nil
}
func (s Service) Authenticate(ctx context.Context, token string) (Profile, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return Profile{}, ErrUnauthenticated
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 {
		return Profile{}, ErrUnauthenticated
	}
	p, err := s.Store.Resolve(ctx, sha256.Sum256(raw))
	if err != nil {
		return Profile{}, err
	}
	if err = verifyExpectedProfile(ctx, p); err != nil {
		return Profile{}, err
	}
	return p, nil
}

// Only the authenticated identity, never an externally supplied ID, selects the owner.
func (s Service) Inventory(ctx context.Context, token string) ([]Item, error) {
	p, err := s.Authenticate(ctx, token)
	if err != nil {
		return nil, err
	}
	return s.Store.Inventory(ctx, p.ID)
}
