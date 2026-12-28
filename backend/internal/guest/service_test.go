package guest

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"testing"
	"time"
)

type ownedStore struct {
	created        int
	digest         [32]byte
	current        Profile
	inventoryOwner string
}

func (s *ownedStore) Create(_ context.Context, hash [32]byte, ttl time.Duration) (Profile, error) {
	if ttl != Lifetime {
		panic("unexpected lifetime")
	}
	s.created++
	s.digest = hash
	return s.current, nil
}
func (s *ownedStore) Resolve(_ context.Context, hash [32]byte) (Profile, error) {
	if hash != s.digest {
		return Profile{}, ErrUnauthenticated
	}
	return s.current, nil
}
func (s *ownedStore) Inventory(_ context.Context, owner string) ([]Item, error) {
	s.inventoryOwner = owner
	return []Item{{ID: "ribbon", Key: "dusk"}}, nil
}
func TestBearerOwnershipLifecycle(t *testing.T) {
	store := &ownedStore{current: Profile{ID: "owner-a"}}
	service := Service{Store: store}
	first, token, err := service.Enter(t.Context(), "")
	if err != nil || first != store.current {
		t.Fatalf("new guest: %v", err)
	}
	decoded, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(decoded) != 32 || sha256.Sum256(decoded) != store.digest {
		t.Fatal("invalid token storage boundary")
	}
	again, replacement, err := service.Enter(t.Context(), token)
	if err != nil || again != first || replacement != "" || store.created != 1 {
		t.Fatalf("repeat created a second identity: %v", err)
	}
	items, err := service.Inventory(t.Context(), token)
	if err != nil || len(items) != 1 || store.inventoryOwner != first.ID {
		t.Fatalf("incorrect inventory owner: %v", err)
	}
	for _, bad := range []string{"", "bad", base64.RawURLEncoding.EncodeToString(make([]byte, 32))} {
		_, err := service.Authenticate(t.Context(), bad)
		if !errors.Is(err, ErrUnauthenticated) {
			t.Fatal("invalid bearer accepted")
		}
		if bad != "" {
			_, newToken, err := service.Enter(t.Context(), bad)
			if !errors.Is(err, ErrUnauthenticated) || newToken != "" || store.created != 1 {
				t.Fatal("invalid bearer was exchanged for a new identity")
			}
		}
	}
}
