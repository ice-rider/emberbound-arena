package main

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"github.com/ice-rider/emberbound-arena/backend/internal/inventory"
	"github.com/ice-rider/emberbound-arena/backend/internal/inventorypg"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
)

func loadEquipment(rosterPath string) (equipment.Rules, error) {
	path := os.Getenv("EQUIPMENT_CATALOG_PATH")
	if path == "" {
		path = filepath.Join(filepath.Dir(rosterPath), "../../equipment/v1/equipment.json")
	}
	f, e := os.Open(path)
	if e != nil {
		return equipment.Rules{}, e
	}
	defer func() { _ = f.Close() }()
	return equipment.ReadRules(f)
}
func inventoryRoutes(db *sql.DB, auth ledger.Auth, catalog trialcatalog.Catalog, rules equipment.Rules) func(*http.ServeMux) {
	role := func(id string) string { h, _ := catalog.Hero(id); return h.Role }
	svc := inventory.Service{Auth: auth, Rules: rules, Role: role, Reader: inventorypg.Reader{DB: db}, Commands: ledger.Service[inventory.Work]{Auth: auth, Store: ledgerpg.New(db, inventorypg.Bind)}}
	return api.InventoryRoutes(svc)
}
