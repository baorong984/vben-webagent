package main

import (
	"log"
	"net/http"
	"time"

	"webagent-console/gateway/internal/app"
	"webagent-console/gateway/internal/config"
)

func main() {
	cfg := config.Load()
	if cfg.UsingDefaultSecret() {
		log.Printf("[warn] JWT_SECRET is not set; using the insecure development default. Set JWT_SECRET for any shared deployment.")
	}
	srv, err := app.New(cfg)
	if err != nil {
		log.Fatalf("init gateway: %v", err)
	}
	defer srv.Close()

	mode := "offline-demo"
	if cfg.LabBaseURL != "" {
		mode = "lab-relay"
	}
	log.Printf("webagent-gateway listening on %s (mode=%s, db=%s, control=%s)", cfg.GatewayAddr, mode, cfg.DBPath, cfg.ControlBaseURL)

	httpServer := &http.Server{
		Addr:              cfg.GatewayAddr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("gateway server: %v", err)
	}
}
