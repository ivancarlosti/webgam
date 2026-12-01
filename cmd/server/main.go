// Command webgam serves the web GUI for GAM.
package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/handlers"
	"github.com/ivancarlosti/webgam/internal/services"
	"github.com/ivancarlosti/webgam/internal/version"
	"github.com/ivancarlosti/webgam/web"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "webgam:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	slog.SetDefault(log)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.Database, log)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		return err
	}

	settings := services.NewSettings(database.NewSettings(db), cfg)
	if err := settings.Load(ctx); err != nil {
		return err
	}

	paths, err := gam.NewPaths(cfg.GAM.ConfigDir, cfg.GAM.Bin)
	if err != nil {
		return err
	}
	if err := paths.EnsureBase(); err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return fmt.Errorf("%w\nhint: %s is not writable by uid %d; the image entrypoint or the compose "+
				"data-init service hands the volume to 10001 — see docs/setup.md#troubleshooting",
				err, cfg.GAM.ConfigDir, os.Getuid())
		}
		return err
	}
	bootstrap(ctx, paths, log)

	releases := gam.NewReleaseClient(cfg.GAM.UpdateRepo, cfg.GAM.GitHubToken)
	updater := gam.NewUpdater(paths, releases, cfg.GAM.AllowUnverifiedUpdate, log)

	audit := services.NewAudit(db, log)
	tokens := services.NewTokens(db, log)
	projects := services.NewProjects(db, paths, audit, log, paths.ResolveBin)
	runs := services.NewRuns(db, paths, settings, audit, log, paths.ResolveBin)
	jobs := services.NewJobs(db, projects, runs, settings, audit, log)
	gamService := services.NewGam(paths, releases, updater, db, settings, audit, log)
	stats := services.NewStats(db)

	runs.OnFinish(jobs.OnRunFinished)
	runs.SetBaseContext(ctx)
	stopScheduler := jobs.StartScheduler(ctx, 30*time.Second)
	defer stopScheduler()

	go detectGAM(ctx, gamService, log)
	go maintenance(ctx, runs, audit, settings, log)

	webFS, err := web.FS()
	if err != nil {
		log.Warn("the web interface is not embedded; only the API is served", "error", err)
	}

	server := handlers.New(&handlers.Server{
		Cfg: cfg, Log: log, DB: db, Auth: services.NewAuth(cfg),
		Settings: settings, Audit: audit, Tokens: tokens, Projects: projects,
		Runs: runs, Jobs: jobs, Gam: gamService, Stats: stats,
		Web: webFS, Info: version.Current(), Started: time.Now().UTC(),
	})

	httpServer := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.AppPort),
		Handler:           server,
		ReadHeaderTimeout: 15 * time.Second,
		ReadTimeout:       60 * time.Second,
		// SSE streams and large uploads need an unbounded write deadline.
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("webgam listening", "addr", httpServer.Addr, "auth", string(cfg.AuthMethod), "url", cfg.AppURL, "version", version.Version)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Warn("graceful shutdown failed", "error", err)
	}
	return nil
}
