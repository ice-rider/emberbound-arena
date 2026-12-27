// Package payment reconciles trusted provider observations with game entitlements.
// It does not expose an HTTP endpoint or perform a monetary transaction.
package payment

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"
)

type State string

const (
	Pending  State = "pending"
	Verified State = "verified"
	Granted  State = "granted"
	Revoked  State = "revoked"
)

type Fault string

func (e Fault) Error() string { return string(e) }

const (
	Invalid            Fault = "invalid_request"
	Unverified         Fault = "unverified"
	Collision          Fault = "purchase_conflict"
	UnknownSKU         Fault = "unknown_sku"
	Unavailable        Fault = "provider_unavailable"
	StorageUnavailable Fault = "storage_unavailable"
)

// Key is immutable. Provider identifies the platform in this deployment.
// Sandbox and production must have separate ledgers and verification configuration.
type Key struct{ Provider, PurchaseID string }
type Observation struct {
	Key                       Key
	Account, SKU, Environment string
	// Only pending, verified and revoked are valid provider observations.
	State State
}
type PaymentProvider interface {
	Verify(context.Context, Key) (Observation, error)
}

// Benefit is a stable server-catalog entitlement, never a browser-selected amount.
type Benefit struct {
	Code  string
	Units int64
}
type Catalog interface {
	Lookup(sku string) (Benefit, bool)
}
type Order struct {
	Key          Key
	Account, SKU string
	State        State
	Benefit      Benefit
}

// Entitlement acts within one transaction. Get locks the globally unique key or
// serializes absent-row insertion. Save, Grant and Reverse must all roll back
// on callback/commit failure, including wallet and immutable ledger entries.
// Grant and Reverse use distinct unique (purchase, operation, grant_line) keys.
type Entitlement interface {
	Get(Key) (Order, bool, error)
	Save(Order) error
	Grant(Order) error
	Reverse(Order) error
}
type UnitOfWork interface {
	Within(context.Context, Key, func(Entitlement) error) error
}

type Service struct {
	Provider                PaymentProvider
	ProviderID, Environment string
	Catalog                 Catalog
	UOW                     UnitOfWork
}

func validID(s string) bool {
	return s != "" && len([]rune(s)) <= 128 && utf8.ValidString(s) && strings.TrimSpace(s) == s && strings.IndexFunc(s, func(r rune) bool { return r < ' ' || r == 127 }) < 0
}

// Reconcile trusts account only from the authenticated server session. purchaseID
// is an untrusted lookup reference, not a credential or proof of ownership.
func (s Service) Reconcile(ctx context.Context, account, purchaseID string) (State, error) {
	if !validID(account) || !validID(purchaseID) {
		return "", Invalid
	}
	if s.Provider == nil || s.ProviderID == "" || s.Environment == "" {
		return "", Unavailable
	}
	if s.UOW == nil || s.Catalog == nil {
		return "", StorageUnavailable
	}
	key := Key{s.ProviderID, purchaseID}
	proof, err := s.Provider.Verify(ctx, key) // Never hold database locks across this call.
	if err != nil {
		if errors.Is(err, Unverified) {
			return "", Unverified
		}
		return "", Unavailable
	}
	if proof.Key != key || proof.Environment != s.Environment || !validID(proof.SKU) || proof.Account != account {
		return "", Unverified
	}
	switch proof.State {
	case Pending, Verified, Revoked:
	default:
		return "", Unverified
	}
	var result State
	err = s.UOW.Within(ctx, key, func(tx Entitlement) error {
		prior, exists, err := tx.Get(key)
		if err != nil {
			return StorageUnavailable
		}
		if exists && (prior.Key != key || prior.Account != proof.Account || prior.SKU != proof.SKU) {
			return Collision
		}
		order := prior
		if !exists {
			order = Order{Key: key, Account: account, SKU: proof.SKU, State: Pending}
			// A trusted revocation must survive deletion or future addition of a SKU.
			// An ungranted tombstone requires no catalog benefit and creates no ledger line.
			if proof.State != Revoked {
				benefit, ok := s.Catalog.Lookup(proof.SKU)
				if !ok || benefit.Units <= 0 || !validID(benefit.Code) {
					return UnknownSKU
				}
				order.Benefit = benefit
			}
		} else {
			switch order.State {
			case Pending, Verified, Granted, Revoked:
			default:
				return StorageUnavailable
			}
		}
		switch {
		case order.State == Revoked: // Terminal tombstone; a stale verify cannot resurrect it.
		case proof.State == Revoked:
			if order.State == Granted {
				if err := tx.Reverse(order); err != nil {
					return StorageUnavailable
				}
			}
			order.State = Revoked
		case order.State == Granted: // A delayed pending observation cannot demote a grant.
		case proof.State == Verified:
			order.State = Verified
			if err := tx.Save(order); err != nil {
				return StorageUnavailable
			}
			if err := tx.Grant(order); err != nil {
				return StorageUnavailable
			}
			order.State = Granted
		}
		result = order.State
		if exists && prior == order {
			return nil
		}
		if err := tx.Save(order); err != nil {
			return StorageUnavailable
		}
		return nil
	})
	if err != nil {
		switch {
		case errors.Is(err, Collision):
			return "", Collision
		case errors.Is(err, UnknownSKU):
			return "", UnknownSKU
		default:
			return "", StorageUnavailable
		}
	}
	return result, nil
}
