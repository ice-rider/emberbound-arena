package payment

import (
	"context"
	"errors"
	"sync"
	"testing"
)

// The provider never synthesizes success for an arbitrary browser reference.
type strictProvider struct {
	receipts map[Key]Observation
	failure  error
}

func (f *strictProvider) Verify(_ context.Context, k Key) (Observation, error) {
	if f.failure != nil {
		return Observation{}, f.failure
	}
	r, ok := f.receipts[k]
	if !ok {
		return Observation{}, Unverified
	}
	return r, nil
}

type catalog map[string]Benefit

func (c catalog) Lookup(k string) (Benefit, bool) { b, ok := c[k]; return b, ok }

type fakeDB struct {
	mu         sync.Mutex
	orders     map[Key]Order
	ledger     map[Key][]int64
	failCommit bool
}
type fakeTx struct {
	order  Order
	exists bool
	lines  []int64
}

func (t *fakeTx) Get(_ Key) (Order, bool, error) { return t.order, t.exists, nil }
func (t *fakeTx) Save(o Order) error             { t.order = o; t.exists = true; return nil }
func (t *fakeTx) Grant(o Order) error {
	if !t.exists || t.order.State != Verified || t.order != o || len(t.lines) != 0 {
		return errors.New("grant without unique verified purchase")
	}
	t.lines = append(t.lines, o.Benefit.Units)
	return nil
}
func (t *fakeTx) Reverse(o Order) error {
	if !t.exists || t.order != o || o.State != Granted || len(t.lines) != 1 {
		return errors.New("invalid reversal")
	}
	t.lines = append(t.lines, -o.Benefit.Units)
	return nil
}
func (f *fakeDB) Within(_ context.Context, k Key, fn func(Entitlement) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, ok := f.orders[k]
	tx := fakeTx{o, ok, append([]int64(nil), f.ledger[k]...)}
	if err := fn(&tx); err != nil {
		return err
	}
	if f.failCommit {
		return errors.New("failed commit")
	}
	if tx.exists {
		f.orders[k] = tx.order
	}
	if len(tx.lines) > 0 {
		f.ledger[k] = tx.lines
	}
	return nil
}

type fixture struct {
	s        Service
	provider *strictProvider
	db       *fakeDB
	key      Key
}

func setup() fixture {
	k := Key{YandexGames, "demo-order-1"}
	p := &strictProvider{receipts: map[Key]Observation{k: {k, "u1", "ticket-pack", "sandbox", Pending}}}
	d := &fakeDB{orders: map[Key]Order{}, ledger: map[Key][]int64{}}
	s := Service{YandexGamesDonatAdapter{p}, YandexGames, "sandbox", catalog{"ticket-pack": {"ticket", 3}}, d}
	return fixture{s, p, d, k}
}
func (f fixture) state(s State) {
	r := f.provider.receipts[f.key]
	r.State = s
	f.provider.receipts[f.key] = r
}
func (f fixture) check(t *testing.T, account string, want State, fault error) {
	t.Helper()
	got, err := f.s.Reconcile(context.Background(), account, f.key.PurchaseID)
	if got != want || !errors.Is(err, fault) {
		t.Fatalf("got (%q,%v), want (%q,%v)", got, err, want, fault)
	}
}
func TestLifecycleAndRestore(t *testing.T) {
	f := setup()
	f.check(t, "u1", Pending, nil)
	if len(f.db.ledger) != 0 {
		t.Fatal("pending entitlement")
	}
	f.state(Verified)
	f.check(t, "u1", Granted, nil)
	delete(f.s.Catalog.(catalog), "ticket-pack") // An old purchase keeps its immutable terms.
	f.check(t, "u1", Granted, nil)
	f.state(Pending)
	f.check(t, "u1", Granted, nil)
	f.state(Revoked)
	f.check(t, "u1", Revoked, nil)
	f.check(t, "u1", Revoked, nil)
	f.state(Verified)
	f.check(t, "u1", Revoked, nil)
	l := f.db.ledger[f.key]
	if len(l) != 2 || l[0] != 3 || l[1] != -3 {
		t.Fatalf("ledger %v", l)
	}
}
func TestRevocationBeforeGrant(t *testing.T) {
	f := setup()
	f.state(Revoked)
	f.check(t, "u1", Revoked, nil)
	f.state(Verified)
	f.check(t, "u1", Revoked, nil)
	if len(f.db.ledger) != 0 {
		t.Fatal("revocation created value")
	}
}
func TestRevocationOfMissingSKUIsTerminal(t *testing.T) {
	f := setup()
	c := f.s.Catalog.(catalog)
	delete(c, "ticket-pack")
	f.state(Revoked)
	f.check(t, "u1", Revoked, nil)
	want := Order{Key: f.key, Account: "u1", SKU: "ticket-pack", State: Revoked}
	if f.db.orders[f.key] != want {
		t.Fatalf("expected immutable revocation tombstone: %+v", f.db.orders[f.key])
	}
	// A delayed verified response cannot grant a purchase after catalog addition.
	c["ticket-pack"] = Benefit{"ticket", 3}
	f.state(Verified)
	f.check(t, "u1", Revoked, nil)
	if f.db.orders[f.key] != want || len(f.db.ledger) != 0 {
		t.Fatal("stale verified response resurrected an already revoked purchase")
	}
	r := f.provider.receipts[f.key]
	r.Account = "u2"
	f.provider.receipts[f.key] = r
	f.check(t, "u2", "", Collision)
	if f.db.orders[f.key] != want || len(f.db.ledger) != 0 {
		t.Fatal("tombstone ownership changed")
	}
}
func TestUntrustedClaims(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Observation)
		want error
	}{
		{"owner", func(r *Observation) { r.Account = "u2" }, Unverified},
		{"sku", func(r *Observation) { r.SKU = "arbitrary" }, UnknownSKU},
		{"environment", func(r *Observation) { r.Environment = "live" }, Unverified},
		{"provider", func(r *Observation) { r.Key.Provider = "other" }, Unverified},
		{"purchase", func(r *Observation) { r.Key.PurchaseID = "other" }, Unverified},
		{"browser success", func(r *Observation) { r.State = Granted }, Unverified},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := setup()
			r := f.provider.receipts[f.key]
			r.State = Verified
			tc.edit(&r)
			f.provider.receipts[f.key] = r
			f.check(t, "u1", "", tc.want)
			if len(f.db.orders) != 0 || len(f.db.ledger) != 0 {
				t.Fatal("untrusted write")
			}
		})
	}
	f := setup()
	delete(f.provider.receipts, f.key)
	f.check(t, "u1", "", Unverified)
	f.check(t, "", "", Invalid)
	f.key.PurchaseID = " "
	f.check(t, "u1", "", Invalid)
}
func TestProviderIdentityCollision(t *testing.T) {
	for _, field := range []string{"owner", "sku"} {
		t.Run(field, func(t *testing.T) {
			f := setup()
			f.state(Verified)
			f.check(t, "u1", Granted, nil)
			r := f.provider.receipts[f.key]
			if field == "owner" {
				r.Account = "u2"
			} else {
				r.SKU = "changed"
			}
			f.provider.receipts[f.key] = r
			f.check(t, r.Account, "", Collision)
			if len(f.db.ledger[f.key]) != 1 || f.db.orders[f.key].Account != "u1" {
				t.Fatal("stolen purchase")
			}
		})
	}
}
func TestErrorsAreRetryableWithoutPartialGrant(t *testing.T) {
	f := setup()
	f.check(t, "u1", Pending, nil)
	f.state(Verified)
	f.provider.failure = errors.New("provider timeout")
	f.check(t, "u1", "", Unavailable)
	f.provider.failure = nil
	f.db.failCommit = true
	f.check(t, "u1", "", StorageUnavailable)
	if f.db.orders[f.key].State != Pending || len(f.db.ledger) != 0 {
		t.Fatal("partial transaction")
	}
	f.db.failCommit = false
	f.check(t, "u1", Granted, nil)
}
func TestDisabledAdapter(t *testing.T) {
	f := setup()
	f.s.Provider = YandexGamesDonatAdapter{}
	f.check(t, "u1", "", Unavailable)
	if len(f.db.orders) != 0 || len(f.db.ledger) != 0 {
		t.Fatal("disabled provider wrote purchase")
	}
}
func TestConcurrentRestore(t *testing.T) {
	f := setup()
	f.state(Verified)
	const count = 24
	var w sync.WaitGroup
	w.Add(count)
	for range count {
		go func() {
			defer w.Done()
			got, err := f.s.Reconcile(context.Background(), "u1", f.key.PurchaseID)
			if got != Granted || err != nil {
				t.Errorf("%v %v", got, err)
			}
		}()
	}
	w.Wait()
	if len(f.db.orders) != 1 || len(f.db.ledger[f.key]) != 1 {
		t.Fatal("duplicate accounting")
	}
}
