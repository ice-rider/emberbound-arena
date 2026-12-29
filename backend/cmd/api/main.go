package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/ice-rider/emberbound-arena/backend/internal/api"
	"github.com/ice-rider/emberbound-arena/backend/internal/battle"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaign"
	"github.com/ice-rider/emberbound-arena/backend/internal/campaignpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/guest"

	"github.com/ice-rider/emberbound-arena/backend/internal/guestpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/health"
	"github.com/ice-rider/emberbound-arena/backend/internal/heroupgrade"
	"github.com/ice-rider/emberbound-arena/backend/internal/heroupgradepg"
	"github.com/ice-rider/emberbound-arena/backend/internal/idle"
	"github.com/ice-rider/emberbound-arena/backend/internal/idlepg"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledger"
	"github.com/ice-rider/emberbound-arena/backend/internal/ledgerpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/recruitment"
	"github.com/ice-rider/emberbound-arena/backend/internal/recruitmentpg"
	"github.com/ice-rider/emberbound-arena/backend/internal/trial"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialcatalog"
	"github.com/ice-rider/emberbound-arena/backend/internal/trialengine"
	_ "github.com/lib/pq"
)

func main() {
	if err := serve(); err != nil {
		log.Fatal(err)
	}
}

func serve() error {
	db, err := sql.Open("postgres", os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer func() {
		if err := db.Close(); err != nil {
			log.Printf("close database: %v", err)
		}
	}()
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	catalogPath := os.Getenv("BATTLE_CATALOG_PATH")
	if catalogPath == "" {
		catalogPath = "../content/catalog/v1/roster.json"
	}
	catalogFile, err := os.Open(catalogPath)
	if err != nil {
		return err
	}
	defer func() { _ = catalogFile.Close() }()
	catalog, err := trialcatalog.Load(catalogFile)
	if err != nil {
		return err
	}
	service := trial.Service[battle.ResultV2]{Catalog: catalog, Entropy: rand.Reader, Engine: trialengine.Engine{Catalog: catalog}}
	var dist fs.FS
	if dir := os.Getenv("FRONTEND_DIST"); dir != "" {
		dist = os.DirFS(dir)
		if _, err := fs.Stat(dist, "index.html"); err != nil {
			return err
		}
	}
	readiness := health.Handler(func(ctx context.Context) error { return health.Schema(ctx, db) })
	guests := guest.Service{Store: guestpg.Store{DB: db}}
	wallet := ledger.Service[struct{}]{Auth: guests, Store: ledgerpg.New(db, func(*sql.Tx, string) struct{} { return struct{}{} })}
	profiles := api.GuestRoutes(guests, wallet)
	campPath := os.Getenv("CAMPAIGN_CATALOG_PATH")
	if campPath == "" {
		campPath = filepath.Join(filepath.Dir(catalogPath), "../../campaign/v1/campaign.json")
	}
	campFile, err := os.Open(campPath)
	if err != nil {
		return err
	}
	routeCatalog, err := campaign.Load(campFile)
	_ = campFile.Close()
	if err != nil {
		return err
	}
	poolPath := os.Getenv("RECRUITMENT_CATALOG_PATH")
	if poolPath == "" {
		poolPath = filepath.Join(filepath.Dir(catalogPath), "../../acquisition/v1/pool.json")
	}
	poolFile, err := os.Open(poolPath)
	if err != nil {
		return err
	}
	extended, rules, err := catalog.WithRecruits(poolFile)
	_ = poolFile.Close()
	if err != nil {
		return err
	}
	wave2Routes, err := wave2TrainingRoutes(extended, catalogPath)
	if err != nil {
		return err
	}
	effectsRoutes, err := effectsTrainingRoutes(catalogPath, poolPath)
	if err != nil {
		return err
	}
	recruits := recruitment.Service{Rules: rules, Reader: recruitmentpg.Store{DB: db}, Commands: ledger.Service[recruitment.Port]{Auth: guests, Store: ledgerpg.New(db, recruitmentpg.Bind)}, Roll: recruitment.RandomRoll}
	rates := make(map[string]int64, len(routeCatalog.Nodes))
	for _, n := range routeCatalog.Nodes {
		rates[n.ID] = n.CoinsPerHour
	}
	chestStore, err := idlepg.New(db, routeCatalog.CampaignVersion, routeCatalog.Economy.BaseCoinsPerHour, routeCatalog.Economy.CapSeconds, rates, idlepg.ServerTime)
	if err != nil {
		return err
	}
	chest := idle.Service{Auth: guests, Reader: chestStore, Commands: ledger.Service[idle.Account]{Auth: guests, Store: ledgerpg.New(db, chestStore.Bind)}}
	gearRules, err := loadEquipment(catalogPath)
	if err != nil {
		return err
	}
	campStore := campaignpg.New(db, chestStore.CheckpointRate)
	campaignService := campaign.Service{Catalog: routeCatalog, HasHero: extended.HasHero, Engine: trialengine.Engine{Catalog: extended, Equipment: gearRules}, Reader: campStore, Ledger: ledger.Service[campaign.Tx]{Auth: guests, Store: ledgerpg.New(db, campStore.Bind)}}
	growth := heroupgrade.Service{Auth: guests, View: heroupgradepg.Snapshot{DB: db}, Stats: heroupgrade.CatalogStats(extended),
		Commands: ledger.Service[heroupgrade.OwnedHero]{Auth: guests, Store: ledgerpg.New(db, heroupgradepg.Bind)}}
	handler := api.Routes(readiness, api.Simulation[battle.ResultV2](service, 4), profiles, dist, api.CampaignRoutes(campaignService), api.HeroUpgradeRoutes(growth), api.IdleRoutes(chest), api.RecruitmentRoutes(recruits), inventoryRoutes(db, guests, extended, gearRules), practiceRoutes(db, guests, extended, gearRules), wave2Routes, effectsRoutes)
	srv := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil {
			return err
		}
		err := <-done
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
