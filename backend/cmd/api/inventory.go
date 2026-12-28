package main

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/inventory"
	"github.com/ice-rider/emberbound-arena/backend/internal/inventorypg"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
)

func inventoryRoutes(db *sql.DB, auth ledger.Auth, catalog trialcatalog.Catalog, rosterPath string) (func(*http.ServeMux), error) {
	path := os.Getenv("EQUIPMENT_CATALOG_PATH")
	if path == "" {
		path = filepath.Join(filepath.Dir(rosterPath), "../../equipment/v1/equipment.json")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer func() { _ = f.Close() }()
	rules, e := inventory.Parse(f)
	if e != nil {
		return nil, e
	}
	role := func(id string) string {
		if h, ok := catalog.Hero(id); ok {
			return h.Role
		}
		return ""
	}
	s := inventory.Service{Auth: auth, Rules: rules, Role: role, Reader: inventorypg.Reader{DB: db}, Commands: ledger.Service[inventory.Work]{Auth: auth, Store: ledgerpg.New(db, inventorypg.Bind)}}
	return api.InventoryRoutes(s), nil
}
