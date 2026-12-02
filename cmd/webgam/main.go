// webgam is the GAM gateway: a small authenticated web console and JSON API in
// front of the GAM binary, one GAM configuration folder per project.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/httpapi"
	"github.com/ivancarlosti/webgam/internal/services"
	"github.com/ivancarlosti/webgam/internal/version"
	webui "github.com/ivancarlosti/webgam/web"
)

// pruneEvery is how often the retention policy is applied.
const pruneEvery = time.Hour

// shutdownGrace bounds the drain of in-flight requests.
const shutdownGrace = 30 * time.Second

func main() {
	// `webgam healthcheck` is what the container healthcheck runs: it probes the
	// local /healthz endpoint and exits non-zero when the server is not ready.
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			if err := healthcheck(); err != nil {
				fmt.Fprintln(os.Stderr, "unhealthy:", err)
				os.Exit(1)
			}
			return
		case "version":
			fmt.Printf("webgam %s (%s, %s)\n", version.Version, version.Commit, os.Args[0])
			return
		}
	}
	if err := run(); err != nil {
		slog.Error("webgam stopped", "error", err)
		os.Exit(1)
	}
}

// healthcheck probes the loopback address of the running server.
func healthcheck() error {
	port := os.Getenv("APP_PORT")
	if port == "" {
		port = "3000"
	}
	client := &http.Client{Timeout: 5 * time.Second}
	response, err := client.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("/healthz answered %s", response.Status)
	}
	return nil
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := newLogger(cfg.LogLevel)
	slog.SetDefault(log)
	log.Info("starting webgam",
		"version", version.Version,
		"commit", version.Commit,
		"addr", cfg.ListeningAddr(),
		"auth", cfg.AuthMethod,
		"config_dir", cfg.GAM.ConfigDir,
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	paths, err := gam.NewPaths(cfg.GAM.ConfigDir, cfg.GAM.Bin)
	if err != nil {
		return err
	}
	if err := paths.EnsureBase(); err != nil {
		return fmt.Errorf("cannot prepare the configuration folder: %w", err)
	}

	db, err := database.Open(ctx, cfg.Database, log)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		return err
	}

	settings := services.NewSettings(database.NewSettingsStore(db), cfg)
	if err := settings.Load(ctx); err != nil {
		return err
	}

	audit := services.NewAudit(db, log)
	auth := services.NewAuth(cfg)
	projects := services.NewProjects(db, paths, settings, audit, log)
	runs := services.NewRuns(ctx, db, paths, projects, settings, audit, log)
	// Delete needs to know whether a run is in flight; the runner already knows
	// about projects, so the dependency is wired here instead of in the service.
	projects.SetBusyChecker(runs.Busy)
	batches := services.NewBatches(ctx, db, runs, projects, settings, audit, log)
	tokens := services.NewTokens(db, log, audit)
	gamService := services.NewGAM(paths, projects, settings, audit, log)
	actions := services.NewActions(projects, runs, settings, gamService)
	stats := services.NewStats(db, runs, gamService, tokens, auth)

	// A batch whose workers died with the previous process cannot be resumed:
	// its items are failed so an operator sees what did not run.
	if err := batches.Recover(ctx); err != nil {
		log.Warn("cannot recover the batches of the previous process", "error", err)
	}
	log.Info("run budgets",
		"timeout_seconds", int(settings.Timeout()/time.Second),
		"timeout_max_seconds", int(settings.RunTimeoutMax()/time.Second),
		"output_buffer_bytes", settings.MaxOutputBytes(),
		"artifact_bytes", settings.RunOutputMaxBytes(),
		"runs_per_project", settings.ProjectMaxConcurrentRuns(),
		"batch_max_items", settings.BatchMaxItems(),
	)

	if found, err := projects.List(ctx); err != nil {
		log.Warn("cannot scan the projects folder", "error", err)
	} else {
		log.Info("projects scanned", "count", len(found))
	}
	if info := gamService.Info(ctx, false); !info.Available || info.Error != "" {
		log.Warn("the GAM binary is not ready", "error", info.Error)
	}

	go retentionLoop(ctx, log, settings, runs, audit)

	ui, err := webui.FS()
	if err != nil {
		log.Warn("this binary has no embedded web UI", "error", err)
		ui = nil
	}

	handler := httpapi.New(httpapi.Deps{
		Config:   cfg,
		Log:      log,
		Auth:     auth,
		Projects: projects,
		Runs:     runs,
		Batches:  batches,
		Tokens:   tokens,
		Settings: settings,
		Audit:    audit,
		GAM:      gamService,
		Actions:  actions,
		Stats:    stats,
		UI:       ui,
	}).Handler()

	server := &http.Server{
		Addr:              cfg.ListeningAddr(),
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// WriteTimeout is deliberately unset: run streaming keeps the response
		// open for as long as GAM produces output.
	}

	failures := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			failures <- err
		}
	}()

	select {
	case err := <-failures:
		return err
	case <-ctx.Done():
		log.Info("shutting down")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Warn("the shutdown did not finish cleanly", "error", err)
		return nil
	}
	log.Info("stopped")
	return nil
}

// retentionLoop trims old runs and audit rows once an hour, reading the live
// setting every time so a change needs no restart.
func retentionLoop(ctx context.Context, log *slog.Logger, settings *services.Settings,
	runs *services.Runs, audit *services.Audit) {
	ticker := time.NewTicker(pruneEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			days := settings.RetentionDays()
			if days <= 0 {
				continue
			}
			cutoff := time.Now().UTC().AddDate(0, 0, -days)
			if removed, err := runs.Prune(ctx, cutoff); err != nil {
				log.Warn("cannot prune the run history", "error", err)
			} else if removed > 0 {
				log.Info("run history pruned", "rows", removed, "before", cutoff)
			}
			if removed, err := audit.Prune(ctx, cutoff); err != nil {
				log.Warn("cannot prune the audit trail", "error", err)
			} else if removed > 0 {
				log.Info("audit trail pruned", "rows", removed, "before", cutoff)
			}
		}
	}
}

// newLogger builds the JSON logger used everywhere.
func newLogger(level string) *slog.Logger {
	var parsed slog.Level
	switch strings.ToLower(level) {
	case "debug":
		parsed = slog.LevelDebug
	case "warn":
		parsed = slog.LevelWarn
	case "error":
		parsed = slog.LevelError
	default:
		parsed = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: parsed}))
}
