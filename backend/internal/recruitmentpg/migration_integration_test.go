package recruitmentpg_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// History fixture only: simulates a real Stage 02 installation BEFORE #93.
// No fixture write path is exposed by the product; the separate end-to-end
// test earns tickets exclusively through actual first victories.
func TestBackfillTwelveReentrant(t *testing.T) {
	raw := os.Getenv("RECRUITMENT_TEST_DSN")
	if raw == "" {
		t.Skip("requires disposable PG")
	}
	u, e := url.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	admin, e := sql.Open("postgres", raw)
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = admin.Close() }()
	schema := fmt.Sprintf("recruit_upgrade_%d", time.Now().UnixNano())
	if _, e = admin.Exec("CREATE SCHEMA " + schema); e != nil {
		t.Fatal(e)
	}
	defer func() {
		if _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, e := sql.Open("postgres", u.String())
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = db.Close() }()
	apply := func(path string) {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.ExecContext(context.Background(), string(b)); err != nil {
			t.Fatal(path, err)
		}
	}
	files, e := filepath.Glob("../../migrations/000[1-5]_*.sql")
	if e != nil || len(files) != 5 {
		t.Fatal(files, e)
	}
	for _, p := range files {
		apply(p)
	}
	var owner string
	if e = db.QueryRow("INSERT INTO guest_profiles DEFAULT VALUES RETURNING id").Scan(&owner); e != nil {
		t.Fatal(e)
	}
	if _, e = db.Exec(`INSERT INTO guest_campaign_clears SELECT $1,'campaign.v1','stage-'||c||'-'||n,now() FROM generate_series(1,2)c,generate_series(1,6)n`, owner); e != nil {
		t.Fatal(e)
	}
	for range 2 {
		apply("../../migrations/0006_recruitment.sql")
		var grants, heroes int
		if e = db.QueryRow("SELECT (SELECT count(*) FROM guest_ticket_grants),(SELECT count(*) FROM guest_heroes)").Scan(&grants, &heroes); e != nil || grants != 12 || heroes != 10 {
			t.Fatal(grants, heroes, e)
		}
	}
}
