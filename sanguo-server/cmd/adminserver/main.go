package main

import (
	"log"
	"net/http"

	"sanguo-server/internal/admin"
	"sanguo-server/internal/pkg/config"
	"sanguo-server/internal/pkg/gamedata"
)

func main() {
	cfg := config.Load()
	store, err := gamedata.NewStore(cfg.ConfigDir)
	if err != nil {
		log.Fatalf("[adminserver] failed to load configs from %s: %v", cfg.ConfigDir, err)
	}

	srv := admin.NewServer(cfg, store)
	log.Printf("[adminserver] server_id=%d listening on %s (internal only)", cfg.ServerID, cfg.AdminAddr)
	if err := http.ListenAndServe(cfg.AdminAddr, srv.Routes()); err != nil {
		log.Fatalf("[adminserver] stopped: %v", err)
	}
}
