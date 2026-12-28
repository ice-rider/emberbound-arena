package ledgerpg_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/guestpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	_ "github.com/lib/pq"
)

// Only the feature adapter knows SQL and the authenticated owner. No API payload
// can select the owner passed to bind; ports share exactly the ledger transaction.
type inventory struct {
	db    *sql.Tx
	owner string
}

func (i inventory) add(ctx context.Context, key string) error {
	_, err := i.db.ExecContext(ctx, "INSERT INTO guest_inventory(profile_id,item_key) VALUES($1,$2)", i.owner, key)
	return err
}

type service = ledger.Service[inventory]

func fixture(t *testing.T) (*sql.DB, guest.Service, service) {
	t.Helper()
	dsn := os.Getenv("LEDGER_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL with migrations; set LEDGER_TEST_DSN")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	auth := guest.Service{Store: guestpg.Store{DB: db}}
	return db, auth, service{Auth: auth, Store: ledgerpg.New(db, func(tx *sql.Tx, owner string) inventory { return inventory{tx, owner} })}
}
func makeGuest(t *testing.T, s guest.Service) (string, string) {
	t.Helper()
	p, tok, err := s.Enter(t.Context(), "")
	if err != nil {
		t.Fatal(err)
	}
	return p.ID, tok
}
func command(t *testing.T, key, kind string, v int32, payload string) ledger.Command {
	t.Helper()
	c, e := ledger.NewCommand(key, kind, v, struct {
		Target string `json:"target"`
	}{payload})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func write(delta int64, calls *atomic.Int32) ledger.Work[inventory] {
	return func(ctx context.Context, u ledger.Tx[inventory]) (json.RawMessage, error) {
		calls.Add(1)
		bal, err := u.Post(ctx, ledger.Coins, delta, "fixture.intent")
		if err != nil {
			return nil, err
		}
		return json.Marshal(struct {
			Coins int64 `json:"coins"`
		}{bal})
	}
}

type snapshot struct{ balance, commands, lines, total, items int64 }

func state(t *testing.T, db *sql.DB, owner string, want snapshot) {
	t.Helper()
	var got snapshot
	err := db.QueryRowContext(t.Context(), `SELECT
 COALESCE((SELECT balance FROM resource_wallets WHERE profile_id=$1 AND currency='coins'),0),
 (SELECT count(*) FROM resource_commands WHERE profile_id=$1),
 (SELECT count(*) FROM resource_lines WHERE profile_id=$1),
 COALESCE((SELECT sum(delta) FROM resource_lines WHERE profile_id=$1),0),
 (SELECT count(*) FROM guest_inventory WHERE profile_id=$1)`, owner).Scan(&got.balance, &got.commands, &got.lines, &got.total, &got.items)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("database snapshot %+v, want %+v", got, want)
	}
}

func TestPostgresCommandLifecycle(t *testing.T) {
	db, guests, s := fixture(t)
	owner, token := makeGuest(t, guests)
	other, otherToken := makeGuest(t, guests)
	c := command(t, "key-1", "campaign.clear", 1, "gate")
	var calls atomic.Int32
	gate := make(chan struct{})
	done := make(chan error, 20)
	for range 20 {
		go func() {
			<-gate
			r, e := s.Execute(t.Context(), token, c, write(50, &calls))
			if e == nil && !bytes.Equal(r, []byte(`{"coins":50}`)) {
				e = fmt.Errorf("response mismatch: %s", r)
			}
			done <- e
		}()
	}
	close(gate)
	for range 20 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("20 concurrent calls executed %d mutations", calls.Load())
	}
	state(t, db, owner, snapshot{50, 1, 1, 50, 0})
	// A fresh OS process, no memory/cache from the writer, sees the exact stored response.
	run := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestLedgerReplayInNewProcess$")
	run.Env = append(os.Environ(), "LEDGER_FIXTURE_RESTART="+token)
	if out, err := run.CombinedOutput(); err != nil {
		t.Fatalf("fresh process: %v: %s", err, out)
	}
	for _, conflict := range []ledger.Command{command(t, c.Key, c.Kind, 1, "other-node"), command(t, c.Key, "hero.grow", 1, "gate"), command(t, c.Key, c.Kind, 2, "gate")} {
		if _, err := s.Execute(t.Context(), token, conflict, write(99, &calls)); !errors.Is(err, ledger.ErrConflict) {
			t.Fatalf("want conflict, got %v", err)
		}
	}
	if _, err := s.Execute(t.Context(), owner, c, write(99, &calls)); !errors.Is(err, guest.ErrUnauthenticated) {
		t.Fatalf("public profile UUID accepted as a credential: %v", err)
	}
	if got, err := s.Coins(t.Context(), otherToken); err != nil || got != 0 {
		t.Fatalf("other balance %d: %v", got, err)
	}
	if _, err := s.Execute(t.Context(), otherToken, c, write(3, &calls)); err != nil {
		t.Fatal(err)
	}
	state(t, db, other, snapshot{3, 1, 1, 3, 0})
	// Different keys race to spend the same coins. Only one can afford it.
	spending := make(chan error, 2)
	start := make(chan struct{})
	for _, key := range []string{"spend-A", "spend-B"} {
		op := command(t, key, "hero.grow", 1, "hero")
		go func() { <-start; _, err := s.Execute(t.Context(), token, op, write(-40, &calls)); spending <- err }()
	}
	close(start)
	a, b := <-spending, <-spending
	if !((a == nil && errors.Is(b, ledger.ErrInsufficient)) || (b == nil && errors.Is(a, ledger.ErrInsufficient))) {
		t.Fatalf("race: %v / %v", a, b)
	}
	state(t, db, owner, snapshot{10, 2, 2, 10, 0})
}

func TestLedgerReplayInNewProcess(t *testing.T) {
	token := os.Getenv("LEDGER_FIXTURE_RESTART")
	if token == "" {
		t.Skip("only run as the restart subprocess")
	}
	_, _, s := fixture(t)
	c := command(t, "key-1", "campaign.clear", 1, "gate")
	r, e := s.Execute(t.Context(), token, c, func(context.Context, ledger.Tx[inventory]) (json.RawMessage, error) {
		return nil, errors.New("replay invoked writer")
	})
	if e != nil || string(r) != `{"coins":50}` {
		t.Fatalf("replay returned %s, %v", r, e)
	}
}
func TestPostgresRollbackAndHistory(t *testing.T) {
	db, auth, s := fixture(t)
	owner, token := makeGuest(t, auth)
	c := command(t, "rollback", "idle.claim", 1, "chest")
	injected := errors.New("failure after both writes")
	_, err := s.Execute(t.Context(), token, c, func(ctx context.Context, u ledger.Tx[inventory]) (json.RawMessage, error) {
		if _, e := u.Post(ctx, ledger.Coins, 11, "fixture.claim"); e != nil {
			return nil, e
		}
		if e := u.Ports().add(ctx, "fixture-reward"); e != nil {
			return nil, e
		}
		return nil, injected
	})
	if !errors.Is(err, injected) {
		t.Fatalf("rollback: %v", err)
	}
	state(t, db, owner, snapshot{})
	var calls atomic.Int32
	if _, e := s.Execute(t.Context(), token, c, write(-1, &calls)); !errors.Is(e, ledger.ErrInsufficient) {
		t.Fatalf("spend with no starting funds: %v", e)
	}
	state(t, db, owner, snapshot{})
	if _, e := s.Execute(t.Context(), token, c, write(math.MaxInt64, &calls)); e != nil {
		t.Fatal(e)
	}
	c = command(t, "overflow", "idle.claim", 1, "chest")
	if _, e := s.Execute(t.Context(), token, c, write(1, &calls)); !errors.Is(e, ledger.ErrOverflow) {
		t.Fatalf("overflow: %v", e)
	}
	for _, stmt := range []string{
		"UPDATE resource_lines SET delta=1 WHERE profile_id=$1", "DELETE FROM resource_lines WHERE profile_id=$1",
		"UPDATE resource_commands SET result='{}' WHERE profile_id=$1", "DELETE FROM resource_commands WHERE profile_id=$1",
	} {
		if _, e := db.ExecContext(t.Context(), stmt, owner); e == nil {
			t.Fatalf("history changed: %s", stmt)
		}
	}
	state(t, db, owner, snapshot{math.MaxInt64, 1, 1, math.MaxInt64, 0})
}
