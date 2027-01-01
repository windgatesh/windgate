package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/windgatesh/server/server"
	"github.com/windgatesh/server/server/db"
)

const (
	syncAddress   = "127.0.0.1:8090"
	syncURL       = "http://localhost:8090"
	tokenLifetime = 10 * time.Minute
)

func serveSync(ctx context.Context) error {
	folder, err := os.MkdirTemp("", "windgate-sync")

	if err != nil {
		return err
	}

	defer os.RemoveAll(folder)
	pool, err := db.Open(ctx, filepath.Join(folder, "sync.db"))

	if err != nil {
		return err
	}

	defer pool.Close()
	config := server.Config{Mode: server.Business, Organization: "Acme", URL: syncURL, Accounts: true, TokenLifetime: tokenLifetime}
	vaults, err := server.New(ctx, server.Options{Config: config, Pool: pool, Log: slog.Default()})

	if err != nil {
		return err
	}

	accounts := server.NewAccounts(pool, syncURL)

	for _, name := range []string{"light", "dark"} {
		if err := accounts.Add(ctx, name, "correct horse battery"); err != nil {
			return err
		}
	}

	return http.ListenAndServe(syncAddress, vaults.Handler())
}
