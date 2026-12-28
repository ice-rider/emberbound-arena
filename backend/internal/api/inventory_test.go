package api

import (
	"context"
	"encoding/json"
	"github.com/ice-rider/emberbound-arena/backend/internal/inventory"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type inputProbe struct {
	Inventory
	accepted int
}

func (p *inputProbe) Equip(_ context.Context, _, _ string, _ inventory.Change) (json.RawMessage, error) {
	p.accepted++
	return json.RawMessage("{}"), nil
}
func TestEquipmentIntentRejectsAmbiguousWrites(t *testing.T) {
	p := &inputProbe{}
	m := http.NewServeMux()
	InventoryRoutes(p)(m)
	const owner = "29eb498d-250d-4fac-a6eb-543ab04d8ee8"
	const valid = `{"heroId":"vey","slot":"grip","instanceId":null,"expectedRevision":0}`
	for _, body := range []string{valid, strings.Replace(valid, `"slot":"grip",`, "", 1), strings.Replace(valid, `"slot":"grip"`, `"slot":"grip","slot":"mantle"`, 1), strings.Replace(valid, `"expectedRevision":0`, `"expectedRevision":null`, 1), strings.Replace(valid, `"instanceId":null`, `"instanceId":"not-uuid"`, 1), strings.Replace(valid, `"heroId"`, `"heroid"`, 1), valid + "{}", strings.Replace(valid, `"slot":"grip"`, `"slot":"grip","owner":"other"`, 1)} {
		r := httptest.NewRequest("POST", InventoryPath+"/equip", strings.NewReader(body))
		r.AddCookie(&http.Cookie{Name: cookieName, Value: "authenticated-by-test-port"})
		r.Header.Set("X-Expected-Profile", owner)
		r.Header.Set("Idempotency-Key", "intent")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		m.ServeHTTP(w, r)
		status := 400
		if body == valid {
			status = 200
		}
		if w.Code != status {
			t.Errorf("%s: %d != %d", body, w.Code, status)
		}
	}
	if p.accepted != 1 {
		t.Fatalf("%d commands accepted", p.accepted)
	}
}
