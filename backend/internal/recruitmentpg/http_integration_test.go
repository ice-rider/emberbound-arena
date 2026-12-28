package recruitmentpg_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaignpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/guestpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/recruitment"
	"github.com/ice-rider/emberbound-arena/backend/internal/recruitmentpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
	_ "github.com/lib/pq"
)

type rig struct {
	db       *sql.DB
	auth     guest.Service
	camp     campaign.Service
	http     *http.ServeMux
	recruits recruitment.Service
}

func setup(t *testing.T, roll func() (int, error)) rig {
	t.Helper()
	dsn := os.Getenv("RECRUITMENT_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL with 0001..0007")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	open := func(p string) *os.File {
		f, e := os.Open("../../../content/" + p)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	base, e := trialcatalog.Load(open("catalog/v1/roster.json"))
	if e != nil {
		t.Fatal(e)
	}
	cat, rules, e := base.WithRecruits(open("acquisition/v1/pool.json"))
	if e != nil {
		t.Fatal(e)
	}
	if base.HasHero("avren") || !cat.HasHero("avren") {
		t.Fatal("starter catalog mutated")
	}
	nodes, e := campaign.Load(open("campaign/v1/campaign.json"))
	if e != nil {
		t.Fatal(e)
	}
	g := guest.Service{Store: guestpg.Store{DB: db}}
	equip, e := equipment.ReadRules(open("equipment/v1/equipment.json"))
	if e != nil {
		t.Fatal(e)
	}
	pg := campaignpg.New(db, nil)
	camp := campaign.Service{Catalog: nodes, HasHero: cat.HasHero, Reader: pg, Engine: trialengine.Engine{Catalog: cat, Equipment: equip}, Ledger: ledger.Service[campaign.Tx]{Auth: g, Store: ledgerpg.New(db, pg.Bind)}}
	m := http.NewServeMux()
	recruits := recruitment.Service{Rules: rules, Reader: recruitmentpg.Store{DB: db}, Commands: ledger.Service[recruitment.Port]{Auth: g, Store: ledgerpg.New(db, recruitmentpg.Bind)}, Roll: roll}
	api.RecruitmentRoutes(recruits)(m)
	return rig{db, g, camp, m, recruits}
}

type user struct{ id, token string }

func (r rig) user(t *testing.T) user {
	p, k, e := r.auth.Enter(t.Context(), "")
	if e != nil {
		t.Fatal(e)
	}
	return user{p.ID, k}
}
func (r rig) req(u user, key, quote, body string) (int, []byte) {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	q := httptest.NewRequest(method, api.RecruitmentPath, strings.NewReader(body))
	q.Header.Set("Content-Type", "application/json")
	if u.id != "" {
		q.Header.Set("X-Expected-Profile", u.id)
	}
	q.Header.Set("Idempotency-Key", key)
	q.Header.Set("X-Recruitment-Quote", quote)
	q.AddCookie(&http.Cookie{Name: "__Host-ember_guest", Value: u.token})
	w := httptest.NewRecorder()
	r.http.ServeHTTP(w, q)
	return w.Code, w.Body.Bytes()
}
func (r rig) offer(t *testing.T, u user) recruitment.Offer {
	t.Helper()
	code, b := r.req(u, "", "", "")
	var o recruitment.Offer
	if code != 200 || json.Unmarshal(b, &o) != nil {
		t.Fatalf("%d %s", code, b)
	}
	return o
}

const draw = `{"poolVersion":"shoal.v1","mode":"draw"}`

func choose(id string) string {
	return fmt.Sprintf(`{"poolVersion":"shoal.v1","mode":"choose","heroId":"%s"}`, id)
}
func (r rig) expect(t *testing.T, u user, key, q, b string, want int, code string) []byte {
	t.Helper()
	status, raw := r.req(u, key, q, b)
	if status != want || code != "" && !bytes.Contains(raw, []byte(`"code":"`+code+`"`)) {
		t.Fatalf("%s: %d != %d %s", key, status, want, raw)
	}
	return raw
}
func battle(t *testing.T, r rig, u user, key, node string, names []string) campaign.Result {
	t.Helper()
	q := campaign.Selection{NodeID: node}
	for i, h := range names {
		q.Formation = append(q.Formation, trial.Pick{Slot: i + 1, HeroID: h})
	}
	raw, e := r.camp.Battle(guest.WithExpectedProfile(context.Background(), u.id), u.token, key, q)
	if e != nil {
		t.Fatal(e)
	}
	var v campaign.Result
	if e = json.Unmarshal(raw, &v); e != nil {
		t.Fatal(e)
	}
	return v
}

var teams = [][]string{{"orra", "vey", "iven", "saeli", "kirsa"}, {"brannoc", "orra", "tovrin", "neme", "elun"}, {"orra", "brannoc", "tovrin", "saeli", "drost"}, {"brannoc", "vey", "neme", "kirsa", "elun"}, {"orra", "brannoc", "elun", "iven", "saeli"}, {"brannoc", "orra", "vey", "iven", "saeli"}}

func win(t *testing.T, r rig, u user, node string) {
	t.Helper()
	for n, ids := range teams {
		if battle(t, r, u, fmt.Sprintf("clear:%s:%d", node, n), node, ids).FirstClear {
			return
		}
	}
	t.Fatal("no winning squad for " + node)
}
func TestRealBattleLastTicketAndReplay(t *testing.T) {
	var rolls atomic.Int32
	r := setup(t, func() (int, error) { rolls.Add(1); return 0, nil })
	a, b := r.user(t), r.user(t)
	empty := r.offer(t, a)
	r.expect(t, a, "no-ticket", empty.Quote, draw, 409, "insufficient_earned")
	for _, inject := range []string{"owner", "roll", "tickets", "currency", "pity", "mode"} {
		bad := strings.TrimSuffix(draw, "}") + fmt.Sprintf(",%q:0}", inject)
		r.expect(t, a, "tamper", empty.Quote, bad, 400, "invalid_request")
	}
	if rolls.Load() != 0 {
		t.Fatal("attempt with no earned balance consumed entropy")
	}
	win(t, r, a, "stage-1-1")
	battle(t, r, a, "again", "stage-1-1", teams[0])
	o := r.offer(t, a)
	if o.Tickets != 1 || r.offer(t, b).Tickets != 0 {
		t.Fatal("incorrect first clear")
	}
	r.expect(t, user{a.id, b.token}, "stale-owner", o.Quote, draw, 409, "profile_changed")
	r.expect(t, user{"", a.token}, "no-owner", o.Quote, draw, 400, "invalid_request")
	type result struct {
		k string
		s int
		b []byte
	}
	var wg sync.WaitGroup
	results := make(chan result, 2)
	for _, key := range []string{"left", "right"} {
		wg.Add(1)
		go func() { defer wg.Done(); s, raw := r.req(a, key, o.Quote, draw); results <- result{key, s, raw} }()
	}
	wg.Wait()
	close(results)
	var winner result
	wins := 0
	for res := range results {
		if res.s == 200 {
			wins++
			winner = res
		} else if res.s != 409 || !bytes.Contains(res.b, []byte("insufficient_earned")) {
			t.Fatal(res)
		}
	}
	if wins != 1 || rolls.Load() != 1 {
		t.Fatal(wins, rolls.Load())
	}
	won := r.offer(t, a)
	if won.Tickets != 0 || !won.Entries[0].Owned || won.Misses != 0 {
		t.Fatal(won)
	}
	r.expect(t, a, winner.k, o.Quote, choose("liora"), 409, "idempotency_conflict")
	r.expect(t, user{a.id, b.token}, winner.k, o.Quote, draw, 409, "profile_changed")
	_ = r.db.Close()
	r = setup(t, func() (int, error) { return 0, fmt.Errorf("unexpected entropy on replay") })
	replay := r.expect(t, a, winner.k, o.Quote, draw, 200, "")
	if !bytes.Equal(winner.b, replay) {
		t.Fatal("replay bytes changed")
	}
	ids := slices.Clone(teams[0])
	ids[0] = "avren"
	fight := battle(t, r, a, "play-new", "stage-1-1", ids)
	if fight.Battle.CatalogVersion != trialcatalog.ExtendedVersion {
		t.Fatal(fight.Battle.CatalogVersion)
	}
	found := false
	for _, f := range fight.Battle.InitialFighters {
		if f.FighterID == "a.avren" && f.MaxHP == 1340 {
			found = true
		}
	}
	if !found {
		t.Fatal("new recruit not equipped with authoritative stats")
	}
}
func TestPityPersistsAndChoiceCosts(t *testing.T) {
	r := setup(t, func() (int, error) { return 0, nil })
	u := r.user(t)
	for n := 1; n <= 6; n++ {
		win(t, r, u, fmt.Sprintf("stage-1-%d", n))
	}
	first := r.offer(t, u)
	r.expect(t, u, "draw1", first.Quote, draw, 200, "")
	r.expect(t, u, "stale", first.Quote, choose("liora"), 412, "stale_quote")
	for n := 2; n <= 3; n++ {
		q := r.offer(t, u)
		r.expect(t, u, fmt.Sprintf("draw%d", n), q.Quote, draw, 200, "")
	}
	o := r.offer(t, u)
	if !o.ChoiceRequired || o.ChoiceCost != 1 || o.Entries[0].Copies != 2 || o.Tickets != 3 {
		t.Fatal(o)
	}
	_ = r.db.Close()
	r = setup(t, func() (int, error) { return 0, fmt.Errorf("explicit choice must not roll") })
	if r.offer(t, u).Quote != o.Quote {
		t.Fatal("pity lost")
	}
	r.expect(t, u, "need-choice", o.Quote, draw, 409, "choice_required")
	r.expect(t, u, "owned", o.Quote, choose("avren"), 409, "not_selectable")
	raw := r.expect(t, u, "select", o.Quote, choose("liora"), 200, "")
	var receipt recruitment.Receipt
	_ = json.Unmarshal(raw, &receipt)
	if receipt.TicketsSpent != 1 || receipt.MissesAfter != 0 || receipt.HeroID != "liora" {
		t.Fatal(receipt)
	}
	no := r.offer(t, u)
	r.expect(t, u, "cost3", no.Quote, choose("veskar"), 409, "insufficient_earned")
	win(t, r, u, "stage-2-1")
	q := r.offer(t, u)
	r.expect(t, u, "elective", q.Quote, choose("veskar"), 200, "")
	full := r.offer(t, u)
	if len(full.Selectable) != 0 || full.NewBP != 0 || full.Tickets != 0 || full.Entries[0].Copies != 2 {
		t.Fatal(full)
	}
}

type failAfterApply struct{ recruitment.Port }

func (f failAfterApply) Apply(ctx context.Context, r recruitment.Receipt) error {
	if err := f.Port.Apply(ctx, r); err != nil {
		return err
	}
	return fmt.Errorf("injected post-grant failure")
}
func TestRollbackAfterDebitAndGrant(t *testing.T) {
	r := setup(t, func() (int, error) { return 4000, nil })
	u := r.user(t)
	win(t, r, u, "stage-1-1")
	before := r.offer(t, u)
	failing := r.recruits
	failing.Commands.Store = ledgerpg.New(r.db, func(tx *sql.Tx, owner string) recruitment.Port { return failAfterApply{recruitmentpg.Bind(tx, owner)} })
	m := http.NewServeMux()
	api.RecruitmentRoutes(failing)(m)
	broken := r
	broken.http = m
	broken.expect(t, u, "apply-fault", before.Quote, draw, 503, "recruitment_unavailable")
	if after := r.offer(t, u); after.Quote != before.Quote {
		t.Fatal("failed command committed a mutation", after)
	}
	var commands int
	if err := r.db.QueryRow("SELECT count(*) FROM resource_commands WHERE profile_id=$1 AND command_key='apply-fault'", u.id).Scan(&commands); err != nil || commands != 0 {
		t.Fatal(commands, err)
	}
	raw := r.expect(t, u, "apply-fault", before.Quote, draw, 200, "")
	if !bytes.Contains(raw, []byte(`"heroId":"liora"`)) {
		t.Fatal(string(raw))
	}
}
