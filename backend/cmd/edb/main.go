// Command edb serves the energy dashboard: a REST and live-stream API over
// p1api, plus the embedded web frontend.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humaecho"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/wizardofos/edb/backend/frontend"
	"github.com/wizardofos/edb/backend/internal/api"
	"github.com/wizardofos/edb/backend/internal/config"
	"github.com/wizardofos/edb/backend/internal/live"
	"github.com/wizardofos/edb/backend/internal/p1"
)

var version = "dev"

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: logLevel()}))
	if err := run(log); err != nil {
		log.Error("edb stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client := p1.New(cfg.P1APIURL)
	hub := live.NewHub(client, cfg.PollInterval, cfg.GasPollInterval, log)
	go hub.Run(ctx)

	e := echo.New()
	e.Use(middleware.Recover())
	if err := frontend.Register(e); err != nil {
		return err
	}

	hcfg := huma.DefaultConfig("edb", version)
	hcfg.OpenAPIPath = "/api/openapi"
	hcfg.DocsPath = "/api/docs"
	hcfg.SchemasPath = "/api/schemas"
	hapi := humaecho.New(e, hcfg)
	api.Register(hapi, api.Deps{P1: client, Hub: hub, TZ: cfg.TZ})

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           e,
		ReadHeaderTimeout: 10 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("edb listening", "addr", cfg.Listen, "p1api", cfg.P1APIURL, "tz", cfg.TZ, "version", version)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Live streams never end on their own; Shutdown waits for them until the timeout.
	_ = srv.Shutdown(shutdown)
	return nil
}

func logLevel() slog.Level {
	var l slog.Level
	if err := l.UnmarshalText([]byte(os.Getenv("EDB_LOG_LEVEL"))); err != nil {
		return slog.LevelInfo
	}
	return l
}
