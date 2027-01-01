package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/windgatesh/windgate/internal/syncserver"
	"github.com/windgatesh/windgate/internal/syncserver/db"
)

const (
	databaseName = "windgate-sync.db"
	dataMode     = 0o700
	readTimeout  = 90 * time.Second
	headTimeout  = 10 * time.Second
	stopTimeout  = 10 * time.Second
	askTimeout   = 3 * time.Second

	usage = `windgate-sync keeps encrypted Windgate vaults.

  windgate-sync                       run the server
  windgate-sync user list             list the accounts
  windgate-sync user add <name>       add an account
  windgate-sync user password <name>  change a password and sign out its devices
  windgate-sync user remove <name>    delete an account and its vault
  windgate-sync health                check that the server answers`
)

var errUsage = errors.New(usage)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		stop()
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] != "user" && args[0] != "health" {
		return errUsage
	}

	config, err := syncserver.LoadConfig(os.Getenv)

	if err != nil {
		return err
	}

	if len(args) > 0 && args[0] == "health" {
		return health(ctx, config.Listen)
	}

	if err := os.MkdirAll(config.Data, dataMode); err != nil {
		return fmt.Errorf("data: %w", err)
	}

	pool, err := db.Open(ctx, filepath.Join(config.Data, databaseName))

	if err != nil {
		return err
	}

	defer pool.Close()

	if len(args) > 0 {
		return manageUsers(ctx, syncserver.NewAccounts(pool, config.URL), args[1:])
	}

	return serve(ctx, config, pool)
}

func serve(ctx context.Context, config syncserver.Config, pool *sql.DB) error {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	handler, err := syncserver.New(ctx, syncserver.Options{Config: config, Pool: pool, Log: log})

	if err != nil {
		return err
	}

	server := &http.Server{Addr: config.Listen, Handler: handler.Handler(), ReadHeaderTimeout: headTimeout, ReadTimeout: readTimeout, WriteTimeout: readTimeout}
	failed := make(chan error, 1)

	go func() { failed <- server.ListenAndServe() }()

	log.Info("windgate-sync: ready", slog.String("address", config.URL), slog.String("listen", config.Listen))

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}

	stopping, cancel := context.WithTimeout(context.Background(), stopTimeout)
	defer cancel()
	return server.Shutdown(stopping)
}

func health(ctx context.Context, listen string) error {
	_, port, err := net.SplitHostPort(listen)

	if err != nil {
		return fmt.Errorf("health: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://127.0.0.1:"+port+"/healthz", nil)

	if err != nil {
		return fmt.Errorf("health: %w", err)
	}

	response, err := http.DefaultClient.Do(request)

	if err != nil {
		return fmt.Errorf("health: %w", err)
	}

	defer response.Body.Close()

	if response.StatusCode != http.StatusNoContent {
		return fmt.Errorf("health: %s", response.Status)
	}

	return nil
}
