package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/windgatesh/windgate/internal/syncserver"
	"github.com/windgatesh/windgate/internal/syncserver/db"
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
	config := syncserver.Config{URL: syncURL, Accounts: true, TokenLifetime: tokenLifetime}
	server, err := syncserver.New(ctx, syncserver.Options{Config: config, Pool: pool, Log: slog.Default()})

	if err != nil {
		return err
	}

	accounts := syncserver.NewAccounts(pool, syncURL)

	for _, name := range []string{"light", "dark"} {
		if err := accounts.Add(ctx, name, "correct horse battery"); err != nil {
			return err
		}
	}

	return http.ListenAndServe(syncAddress, server.Handler())
}
