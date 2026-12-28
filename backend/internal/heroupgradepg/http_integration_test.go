package heroupgradepg_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/guestpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/heroupgrade"
	"github.com/ice-rider/emberbound-arena/backend/internal/heroupgradepg"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	_ "github.com/lib/pq"
)

type fixture struct {
	db      *sql.DB
	auth    guest.Service
	svc     heroupgrade.Service
	handler http.Handler
}

func handler(s heroupgrade.Service) http.Handler {
	m := http.NewServeMux()
	api.HeroUpgradeRoutes(s)(m)
	return m
}
func setup(t *testing.T) fixture {
	t.Helper()
	dsn := os.Getenv("HERO_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable migrated PostgreSQL: HERO_TEST_DSN")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	auth := guest.Service{Store: guestpg.Store{DB: db}}
	file, err := os.Open("../../../content/catalog/v1/roster.json")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	catalog, err := trialcatalog.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	svc := heroupgrade.Service{Auth: auth, Commands: ledger.Service[heroupgrade.OwnedHero]{Auth: auth, Store: ledgerpg.New(db, heroupgradepg.Bind)}, View: heroupgradepg.Snapshot{DB: db}, Stats: heroupgrade.CatalogStats(catalog)}
	return fixture{db, auth, svc, handler(svc)}
}
func (f fixture) guest(t *testing.T, coins int64) (string, string) {
	t.Helper()
	p, tok, e := f.auth.Enter(t.Context(), "")
	if e != nil {
		t.Fatal(e)
	}
	if coins > 0 {
		cmd, e := ledger.NewCommand("fixture", "fixture.credit", 1, "seed")
		if e != nil {
			t.Fatal(e)
		}
		_, e = f.svc.Commands.Execute(t.Context(), tok, cmd, func(ctx context.Context, u ledger.Tx[heroupgrade.OwnedHero]) (json.RawMessage, error) {
			_, e := u.Post(ctx, ledger.Coins, coins, "fixture.credit")
			return json.RawMessage("{}"), e
		})
		if e != nil {
			t.Fatal(e)
		}
	}
	return p.ID, tok
}

type response struct {
	code int
	body string
}

func (f fixture) call(h http.Handler, token, hero, key, quote string) response {
	p, _ := f.auth.Authenticate(context.Background(), token)
	return callExpected(h, token, p.ID, hero, key, quote)
}
func callExpected(h http.Handler, token, expected, hero, key, quote string) response {
	method := http.MethodGet
	if key != "" {
		method = http.MethodPost
	}
	r := httptest.NewRequest(method, "/api/v1/profile/heroes/"+hero+"/upgrade", nil)
	if token != "" {
		r.AddCookie(&http.Cookie{Name: "__Host-ember_guest", Value: token})
	}
	if expected != "" {
		r.Header.Set("X-Expected-Profile", expected)
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-Upgrade-Quote", quote)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return response{w.Code, w.Body.String()}
}
func expect(t *testing.T, r response, code int) heroupgrade.Preview {
	t.Helper()
	if r.code != code {
		t.Fatalf("HTTP %d, want %d: %s", r.code, code, r.body)
	}
	var p heroupgrade.Preview
	if code == 200 {
		if e := json.Unmarshal([]byte(r.body), &p); e != nil {
			t.Fatal(e)
		}
	}
	return p
}

type state struct{ level, coins, rows, commands int }

func (f fixture) state(t *testing.T, id string) state {
	t.Helper()
	var x state
	e := f.db.QueryRowContext(t.Context(), `SELECT (SELECT level FROM guest_heroes WHERE profile_id=$1 AND hero_id='vey'),
 COALESCE((SELECT balance FROM resource_wallets WHERE profile_id=$1 AND currency='coins'),0),
 (SELECT count(*) FROM resource_lines WHERE profile_id=$1),
 (SELECT count(*) FROM resource_commands WHERE profile_id=$1)`, id).Scan(&x.level, &x.coins, &x.rows, &x.commands)
	if e != nil {
		t.Fatal(e)
	}
	return x
}
func (f fixture) race(h http.Handler, tok, q, k1, k2 string) (response, response) {
	start := make(chan struct{})
	end := make(chan response, 2)
	for _, key := range []string{k1, k2} {
		go func() { <-start; end <- f.call(h, tok, "vey", key, q) }()
	}
	close(start)
	return <-end, <-end
}
func TestPostgresUpgradeAtomicity(t *testing.T) {
	f := setup(t)
	t.Run("exact_funds_concurrent_duplicate_and_replay", func(t *testing.T) {
		id, tok := f.guest(t, 45)
		other, ot := f.guest(t, 0)
		first := expect(t, f.call(f.handler, tok, "vey", "", ""), 200)
		if first.Stats.HP != 890 || first.Next == nil || first.Next.Stats.HP != 970 || first.Next.Stats.Attack != 107 || first.Next.Cost != "45" || !first.CanAfford {
			t.Fatal(first)
		}
		a, b := f.race(f.handler, tok, first.Next.Quote, "same", "same")
		p := expect(t, a, 200)
		if a != b || p.Level != 2 || p.Coins != "0" || p.CanAfford || first.Next.Stats != p.Stats || p.Next.Cost != "60" {
			t.Fatal(a, b)
		}
		if got := f.state(t, id); got != (state{2, 0, 2, 2}) {
			t.Fatal(got)
		}
		if f.call(f.handler, tok, "vey", "same", first.Next.Quote) != a {
			t.Fatal("not exact replay")
		}
		expect(t, f.call(f.handler, tok, "orra", "same", first.Next.Quote), 409)
		expect(t, f.call(f.handler, ot, "vey", "same", first.Next.Quote), 409)
		if got := f.state(t, other); got != (state{1, 0, 0, 0}) {
			t.Fatal(got)
		}
	})
	t.Run("different_keys_same_offer_with_surplus_do_not_double_charge", func(t *testing.T) {
		id, tok := f.guest(t, 200)
		p := expect(t, f.call(f.handler, tok, "vey", "", ""), 200)
		a, b := f.race(f.handler, tok, p.Next.Quote, "one", "two")
		if a.code == 412 {
			a, b = b, a
		}
		expect(t, a, 200)
		expect(t, b, 412)
		if got := f.state(t, id); got != (state{2, 155, 2, 2}) {
			t.Fatal(got)
		}
	})
	t.Run("insufficient_and_failed_transaction_leave_zero_changes", func(t *testing.T) {
		id, tok := f.guest(t, 44)
		p := expect(t, f.call(f.handler, tok, "vey", "", ""), 200)
		before := f.state(t, id)
		if p.CanAfford {
			t.Fatal("one coin short")
		}
		expect(t, f.call(f.handler, tok, "vey", "short", p.Next.Quote), 409)
		if f.state(t, id) != before {
			t.Fatal("changed on insufficient")
		}
		rich, rt := f.guest(t, 45)
		before = f.state(t, rich)
		broken := f.svc
		broken.Stats = func(string, int) (battle.Stats, error) { return battle.Stats{}, errors.New("projection unavailable") }
		r := f.call(handler(broken), rt, "vey", "rollback", p.Next.Quote)
		expect(t, r, 503)
		if f.state(t, rich) != before {
			t.Fatal("debit and/or level survived rollback")
		}
		expect(t, f.call(f.handler, rt, "vey", "rollback", p.Next.Quote), 200)
	})
	t.Run("ownership_cap_and_untrusted_inputs", func(t *testing.T) {
		id, tok := f.guest(t, 200)
		_, e := f.db.ExecContext(t.Context(), "DELETE FROM guest_heroes WHERE profile_id=$1 AND hero_id='orra'", id)
		if e != nil {
			t.Fatal(e)
		}
		expect(t, f.call(f.handler, tok, "orra", "", ""), 404)
		expect(t, f.call(f.handler, tok, "orra", "foreign", strings.Repeat("0", 64)), 404)
		expect(t, f.call(f.handler, "", "vey", "", ""), 401)
		_, e = f.db.ExecContext(t.Context(), "UPDATE guest_heroes SET level=10 WHERE profile_id=$1 AND hero_id='vey'", id)
		if e != nil {
			t.Fatal(e)
		}
		p := expect(t, f.call(f.handler, tok, "vey", "", ""), 200)
		if p.Next != nil || p.CanAfford {
			t.Fatal(p)
		}
		expect(t, f.call(f.handler, tok, "vey", "cap", strings.Repeat("0", 64)), 409)
		if got := f.state(t, id); got != (state{10, 200, 1, 1}) {
			t.Fatal(got)
		}
		for _, tt := range []struct {
			path, body, origin string
			code               int
		}{{"?owner=other", "", "", 400}, {"", `{"price":0,"level":9}`, "", 400}, {"", "", "https://different.example", 403}, {"", "", "", 400}} {
			r := httptest.NewRequest("POST", "/api/v1/profile/heroes/vey/upgrade"+tt.path, strings.NewReader(tt.body))
			r.AddCookie(&http.Cookie{Name: "__Host-ember_guest", Value: tok})
			r.Header.Set("Origin", tt.origin)
			w := httptest.NewRecorder()
			f.handler.ServeHTTP(w, r)
			if w.Code != tt.code {
				t.Fatal(w.Code, tt)
			}
		}
	})
}

func TestExpectedProfileRejectsRotatedCookieBeforeDebitOrReplay(t *testing.T) {
	f := setup(t)
	a, at := f.guest(t, 45)
	b, bt := f.guest(t, 45)
	p := expect(t, callExpected(f.handler, at, a, "vey", "", ""), 200)
	beforeA, beforeB := f.state(t, a), f.state(t, b)
	const errBody = "{\"error\":{\"code\":\"profile_changed\"}}\n"
	check := func(r response) {
		t.Helper()
		if r.code != 409 || r.body != errBody {
			t.Fatal(r)
		}
	}
	check(callExpected(f.handler, bt, a, "vey", "", ""))
	check(callExpected(f.handler, bt, a, "vey", "rotate", p.Next.Quote))
	if got := f.state(t, b); got != beforeB {
		t.Fatal(got)
	}
	if got := f.state(t, a); got != beforeA {
		t.Fatal(got)
	}
	orig := callExpected(f.handler, at, a, "vey", "rotate", p.Next.Quote)
	expect(t, orig, 200)
	check(callExpected(f.handler, bt, a, "vey", "rotate", p.Next.Quote))
	if got := f.state(t, b); got != beforeB {
		t.Fatal(got)
	}
	if replay := callExpected(f.handler, at, a, "vey", "rotate", p.Next.Quote); replay != orig {
		t.Fatal(replay)
	}
	expect(t, callExpected(f.handler, bt, "", "vey", "missing", p.Next.Quote), 400)
	expect(t, callExpected(f.handler, bt, "wrong", "vey", "malformed", p.Next.Quote), 400)
	expect(t, callExpected(f.handler, "", a, "vey", "unauthenticated", p.Next.Quote), 401)
}
