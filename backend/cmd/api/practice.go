package main

import (
	"database/sql"
	"net/http"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/equipment"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/practice"
	"github.com/ice-rider/emberbound-arena/backend/internal/practicepg"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
)

func practiceRoutes(db *sql.DB, auth ledger.Auth, catalog trialcatalog.Catalog, rules equipment.Rules) func(*http.ServeMux) {
	return api.PracticeRoutes(practice.Service{Auth: auth, Reader: practicepg.Store{DB: db}, Commands: ledger.Service[practice.Write]{Auth: auth, Store: ledgerpg.New(db, practicepg.Bind)}, Catalog: catalog, Engine: trialengine.Engine{Catalog: catalog, Equipment: rules},
		Project: func(id string, owned campaign.Owned) (battle.Stats, error) {
			hero, ok := catalog.Hero(id)
			if !ok {
				return battle.Stats{}, trial.ErrHero
			}
			return rules.Project(battle.Stats(hero.BaseStats), hero.Role, owned.Level, owned.Loadout)
		}})
}
