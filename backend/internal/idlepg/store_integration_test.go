package idlepg_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/guest"
	"github.com/ice-rider/emberbound-arena/backend/internal/guestpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/idle"
	"github.com/ice-rider/emberbound-arena/backend/internal/idlepg"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	_ "github.com/lib/pq"
)

func TestPostgresPreviewAcrossClearsAndConcurrentClaims(t *testing.T) {
	dsn := os.Getenv("LEDGER_TEST_DSN")
	if dsn == "" {
		t.Skip("requires disposable migrated PostgreSQL")
	}
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	auth := guest.Service{Store: guestpg.Store{DB: db}}
	p, tok, err := auth.Enter(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	start := p.CreatedAt.UTC().Truncate(time.Second)
	now := start.Add(900 * time.Second)
	store, err := idlepg.New(db, "campaign.v1", 120, 36000, map[string]int64{"stage-1-1": 132}, func(context.Context, *sql.Tx) (time.Time, error) { return now, nil })
	if err != nil {
		t.Fatal(err)
	}
	ledgerService := ledger.Service[idle.Account]{Auth: auth, Store: ledgerpg.New(db, store.Bind)}
	svc := idle.Service{Auth: auth, Reader: store, Commands: ledgerService}
	before, err := svc.Preview(ctx, tok)
	if err != nil || before.Coins != "30" {
		t.Fatal(before, err)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CheckpointRate(ctx, tx, p.ID, now, 132); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	before, err = svc.Preview(ctx, tok)
	if err != nil || before.CoinsPerHour != 120 {
		t.Fatal("checkpoint escaped rolled-back transaction", before, err)
	}
	// Hook shares transaction and owner lock with campaign clears in production.
	tx, err = db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.CheckpointRate(ctx, tx, p.ID, now, 132); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	now = start.Add(time.Hour)
	before, err = svc.Preview(ctx, tok)
	if err != nil || before.Coins != "129" || before.CoinsPerHour != 132 {
		t.Fatal(before, err)
	}
	type outcome struct {
		key, amount string
		raw         json.RawMessage
		err         error
	}
	gate := make(chan struct{})
	done := make(chan outcome, 2)
	for _, key := range []string{"claim-a", "claim-b"} {
		go func() {
			<-gate
			req := httptest.NewRequest(http.MethodPost, api.IdleClaimPath, nil)
			req.Header.Set("Idempotency-Key", key)
			req.AddCookie(&http.Cookie{Name: "__Host-ember_guest", Value: tok})
			w := httptest.NewRecorder()
			h := http.NewServeMux()
			api.IdleRoutes(svc)(h)
			h.ServeHTTP(w, req)
			var out idle.Receipt
			var e error
			r := json.RawMessage(w.Body.Bytes())
			if w.Code != http.StatusOK {
				e = fmt.Errorf("HTTP %d: %s", w.Code, r)
			} else {
				e = json.Unmarshal(r, &out)
			}
			done <- outcome{key, out.ClaimedCoins, r, e}
		}()
	}
	close(gate)
	var paid outcome
	var amounts []string
	for range 2 {
		v := <-done
		if v.err != nil {
			t.Fatal(v.err)
		}
		amounts = append(amounts, v.amount)
		if v.amount == "129" {
			paid = v
		}
	}
	sort.Strings(amounts)
	if fmt.Sprint(amounts) != "[0 129]" {
		t.Fatal(amounts)
	}
	now = now.Add(3600 * time.Second)
	retried, err := svc.Claim(ctx, tok, paid.key)
	if err != nil || !bytes.Equal(retried, bytes.TrimSpace(paid.raw)) {
		t.Fatal(string(retried), err)
	}
	after, err := svc.Preview(ctx, tok)
	if err != nil || after.Coins != "132" {
		t.Fatal(after, err)
	}
	if got, e := ledgerService.Coins(ctx, tok); e != nil || got != 129 {
		t.Fatal(got, e)
	}
	var lines int
	if e := db.QueryRowContext(ctx, "SELECT count(*) FROM resource_lines WHERE profile_id=$1", p.ID).Scan(&lines); e != nil || lines != 1 {
		t.Fatal(lines, e)
	}
	if _, e := svc.Claim(ctx, p.ID, "not-auth"); !errors.Is(e, guest.ErrUnauthenticated) {
		t.Fatal("public ID accepted")
	}
}
