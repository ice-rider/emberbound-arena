package campaignpg_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaignpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/guestpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
	_ "github.com/lib/pq"
)

type rig struct {
	db   *sql.DB
	auth guest.Service
	svc  campaign.Service
	http http.Handler
}

func setup(t *testing.T, hook campaignpg.RateCheckpoint) rig {
	t.Helper()
	dsn := os.Getenv("CAMPAIGN_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL with 0001..0007")
	}
	db, e := sql.Open("postgres", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := os.Getenv("CAMPAIGN_TEST_CONTENT")
	if root == "" {
		root = "../../../content"
	}
	load := func(path string) *os.File {
		f, e := os.Open(filepath.Join(root, path))
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(func() { _ = f.Close() })
		return f
	}
	heroes, e := trialcatalog.Load(load("catalog/v1/roster.json"))
	if e != nil {
		t.Fatal(e)
	}
	nodes, e := campaign.Load(load("campaign/v1/campaign.json"))
	if e != nil {
		t.Fatal(e)
	}
	g := guest.Service{Store: guestpg.Store{DB: db}}
	rules, e := equipment.ReadRules(load("equipment/v1/equipment.json"))
	if e != nil {
		t.Fatal(e)
	}
	pg := campaignpg.New(db, hook)
	s := campaign.Service{Catalog: nodes, HasHero: heroes.HasHero, Reader: pg, Engine: trialengine.Engine{Catalog: heroes, Equipment: rules}, Ledger: ledger.Service[campaign.Tx]{Auth: g, Store: ledgerpg.New(db, pg.Bind)}}
	m := http.NewServeMux()
	api.CampaignRoutes(s)(m)
	return rig{db, g, s, m}
}
func (r rig) user(t *testing.T) (string, string) {
	t.Helper()
	p, token, e := r.auth.Enter(t.Context(), "")
	if e != nil {
		t.Fatal(e)
	}
	return p.ID, token
}
func (r rig) request(token, key, path, body string) (int, []byte) {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	q := httptest.NewRequest(method, path, strings.NewReader(body))
	q.Header.Set("Content-Type", "application/json")
	if token != "" {
		q.AddCookie(&http.Cookie{Name: "__Host-ember_guest", Value: token})
	}
	if key != "" {
		q.Header.Set("Idempotency-Key", key)
		if token != "" && method == "POST" {
			p, e := r.auth.Authenticate(context.Background(), token)
			if e == nil {
				q.Header.Set("X-Expected-Profile", p.ID)
			}
		}
	}
	w := httptest.NewRecorder()
	r.http.ServeHTTP(w, q)
	return w.Code, w.Body.Bytes()
}

const (
	path     = "/api/v1/campaign"
	commands = path + "/battles"
)

var winning = []string{"orra", "vey", "iven", "saeli", "kirsa"}
var losing = []string{"orra", "brannoc", "tovrin", "saeli", "drost"}

func intent(node string, names []string) campaign.Selection {
	q := campaign.Selection{NodeID: node}
	for i, h := range names {
		q.Formation = append(q.Formation, trial.Pick{Slot: i + 1, HeroID: h})
	}
	return q
}
func marshal(t *testing.T, v any) string {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func (r rig) call(t *testing.T, want int, token, key, path, body string) []byte {
	t.Helper()
	got, out := r.request(token, key, path, body)
	if got != want {
		t.Fatalf("%s %s: %d != %d: %.200s", path, key, got, want, out)
	}
	return out
}
func view(t *testing.T, r rig, token string) campaign.MapView {
	t.Helper()
	b := r.call(t, 200, token, "", path, "")
	if bytes.Contains(b, []byte(`"seed"`)) {
		t.Fatal("private inputs leaked")
	}
	var v campaign.MapView
	if e := json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	return v
}
func decode(t *testing.T, b []byte) campaign.Result {
	t.Helper()
	var o campaign.Result
	if e := json.Unmarshal(b, &o); e != nil {
		t.Fatal(e)
	}
	if len(o.Battle.InitialFighters) != 10 || len(o.Battle.Events) == 0 {
		t.Fatal("no real 5v5 replay")
	}
	return o
}
func balance(t *testing.T, r rig, token string) int64 {
	t.Helper()
	n, e := r.svc.Ledger.Coins(t.Context(), token)
	if e != nil {
		t.Fatal(e)
	}
	return n
}
func TestCampaignHTTPRealBattleAndRestart(t *testing.T) {
	r := setup(t, nil)
	id, a := r.user(t)
	_, b := r.user(t)
	va := view(t, r, a)
	if len(va.Nodes) != 12 || len(va.Heroes) != 10 || va.Nodes[0].Status != "available" || va.Nodes[1].Status != "locked" {
		t.Fatal(va)
	}
	for _, h := range va.Heroes {
		if h.Level != 1 {
			t.Fatal(h)
		}
	}
	win := intent("stage-1-1", winning)
	lose := intent("stage-1-1", losing)
	req := marshal(t, win)
	r.call(t, 401, "", "", path, "")
	r.call(t, 400, a, "", path+"?profileId="+id, "")
	for _, inject := range []string{"owner", "seed", "outcome", "reward", "defenders", "level", "nodeId"} {
		r.call(t, 400, a, "bad", commands, strings.TrimSuffix(req, "}")+fmt.Sprintf(",%q:0}", inject))
	}
	r.call(t, 400, a, "", commands, req)
	r.call(t, 409, a, "skip", commands, marshal(t, intent("stage-1-2", winning)))
	loss := decode(t, r.call(t, 200, a, "loss", commands, marshal(t, lose)))
	if loss.Battle.Outcome != "defender_win" || loss.FirstClear || loss.CoinsGranted != 0 || balance(t, r, a) != 0 {
		t.Fatal("loss granted rewards")
	}
	original := r.call(t, 200, a, "win", commands, req)
	victory := decode(t, original)
	if !victory.FirstClear || victory.CoinsGranted != 40 || victory.Battle.Outcome != "attacker_win" || balance(t, r, a) != 40 {
		t.Fatal("incorrect first clear")
	}
	again := decode(t, r.call(t, 200, a, "new-key", commands, req))
	if again.FirstClear || again.CoinsGranted != 0 || again.Battle.BattleID == victory.Battle.BattleID || balance(t, r, a) != 40 {
		t.Fatal("repeat clear duplicated rewards")
	}
	va = view(t, r, a)
	if va.Nodes[0].Status != "cleared" || va.Nodes[1].Status != "available" || va.Nodes[2].Status != "available" || va.Nodes[3].Status != "locked" {
		t.Fatal(va.Nodes)
	}
	if view(t, r, b).Nodes[0].Status != "available" || balance(t, r, b) != 0 {
		t.Fatal("cross owner progress")
	}
	// Reconnect all services to persistent state; retry even after the underlying hero level changes.
	_ = r.db.Close()
	r = setup(t, nil)
	if _, e := r.db.Exec("UPDATE guest_heroes SET level=10 WHERE profile_id=$1 AND hero_id='orra'", id); e != nil {
		t.Fatal(e)
	}
	slices.Reverse(win.Formation)
	replayed := r.call(t, 200, a, "win", commands, marshal(t, win))
	if !bytes.Equal(original, replayed) {
		t.Fatal("retry wasn't byte-identical across reconnect/change of level and wire order")
	}
	r.call(t, 409, a, "win", commands, marshal(t, lose))
	leveled := decode(t, r.call(t, 200, a, "lvl", commands, req))
	hp := func(result campaign.Result) int {
		for _, f := range result.Battle.InitialFighters {
			if f.FighterID == "a.orra" {
				return f.HP
			}
		}
		t.Fatal("missing Orra")
		return 0
	}
	base := hp(victory)
	if hp(leveled) != (base*18100+5000)/10000 {
		t.Fatal("battle ignored server-owned level")
	}
	if _, e := r.db.Exec("DELETE FROM guest_heroes WHERE profile_id=$1 AND hero_id='orra'", id); e != nil {
		t.Fatal(e)
	}
	r.call(t, 422, a, "missing", commands, req)
}
func TestConcurrentFirstClearsAndRollback(t *testing.T) {
	r := setup(t, func(context.Context, *sql.Tx, string, time.Time, int64) error {
		return errors.New("checkpoint failure")
	})
	id, a := r.user(t)
	q := intent("stage-1-1", winning)
	r.call(t, 503, a, "shared", commands, marshal(t, q))
	if balance(t, r, a) != 0 || view(t, r, a).Nodes[0].Status != "available" {
		t.Fatal("failed transaction leaked")
	}
	r = setup(t, nil)
	ctx := t.Context()
	type result struct {
		data json.RawMessage
		key  string
		err  error
	}
	out := make(chan result, 14)
	for i := 0; i < 14; i++ {
		go func(i int) {
			key := "shared"
			if i >= 8 {
				key = fmt.Sprint("distinct", i)
			}
			b, e := r.svc.Battle(ctx, a, key, q)
			out <- result{b, key, e}
		}(i)
	}
	results := map[string]json.RawMessage{}
	for range 14 {
		x := <-out
		if x.err != nil {
			t.Fatal(x.err)
		}
		if prev, ok := results[x.key]; ok && !bytes.Equal(x.data, prev) {
			t.Fatal("concurrent retry diverged")
		}
		results[x.key] = x.data
	}
	first := 0
	for _, raw := range results {
		if decode(t, raw).FirstClear {
			first++
		}
	}
	if first != 1 || balance(t, r, a) != 40 {
		t.Fatalf("first clear count %d", first)
	}
	for table, want := range map[string]int{"resource_lines": 1, "guest_campaign_clears": 1, "resource_commands": 7, "guest_campaign_battles": 7} {
		var n int
		e := r.db.QueryRow("SELECT count(*) FROM "+table+" WHERE profile_id=$1", id).Scan(&n)
		if e != nil || n != want {
			t.Fatalf("%s count %d want %d err %v", table, n, want, e)
		}
	}
}

// Play every authored encounter through the authenticated route, including both
// AND-junctions. Witness formations are from the independent design audit.
func TestFullCampaignThroughAPI(t *testing.T) {
	r := setup(t, nil)
	_, token := r.user(t)
	teams := [][]string{winning, {"brannoc", "orra", "tovrin", "neme", "elun"}, {"orra", "brannoc", "elun", "iven", "saeli"}}
	pick := []int{0, 0, 1, 1, 1, 1, 0, 2, 0, 2, 0, 1}
	for i, index := range pick {
		chapter, stage := i/6+1, i%6+1
		if stage == 3 {
			join := fmt.Sprintf("stage-%d-4", chapter)
			r.call(t, 409, token, "locked-"+join, commands, marshal(t, intent(join, teams[1])))
		}
		node := fmt.Sprintf("stage-%d-%d", chapter, stage)
		resolved := decode(t, r.call(t, 200, token, node, commands, marshal(t, intent(node, teams[index]))))
		if resolved.NodeID != node || !resolved.FirstClear || resolved.CoinsGranted <= 0 {
			t.Fatalf("node %s: first=%v grant=%d", node, resolved.FirstClear, resolved.CoinsGranted)
		}
	}
	if n := balance(t, r, token); n != 1004 {
		t.Fatalf("12 first clears credited %d, want 1004", n)
	}
	for _, node := range view(t, r, token).Nodes {
		if node.Status != "cleared" {
			t.Fatal(node.ID, node.Status)
		}
	}
}
