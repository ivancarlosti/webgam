package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/services"
)

func newLogger(level string) *slog.Logger {
	var parsed slog.Level
	switch level {
	case "debug":
		parsed = slog.LevelDebug
	case "warn":
		parsed = slog.LevelWarn
	case "error":
		parsed = slog.LevelError
	default:
		parsed = slog.LevelInfo
	}
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: parsed}))
}

// bootstrap prepares gam.cfg. A missing GAM binary is not fatal: the process
// still starts so the operator can install GAM from the UI.
func bootstrap(ctx context.Context, paths *gam.Paths, log *slog.Logger) {
	if _, err := os.Stat(paths.ConfigFile()); err != nil {
		if bin, resolveErr := paths.ResolveBin(); resolveErr == nil {
			runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
			proc, startErr := gam.Start(runCtx, gam.ExecOptions{
				Bin:  bin,
				Argv: []string{"select", "default", "verify"},
				Dir:  paths.Root,
				Env:  paths.GamEnv(gam.EnvOptions{}),
			})
			if startErr == nil {
				if code, _ := proc.Wait(); code != 0 {
					log.Warn("`gam select default verify` failed during bootstrap", "exit_code", code)
				}
			} else {
				log.Warn("cannot run the GAM bootstrap", "error", startErr)
			}
			cancel()
		} else {
			log.Warn("GAM binary not found; gam.cfg will be created by the first install", "error", resolveErr)
		}
	}

	cfg, err := gam.LoadCfg(paths.ConfigFile())
	if err != nil {
		log.Warn("cannot read gam.cfg", "error", err)
		return
	}
	// Headless container: never try to open a browser, never self-update (webgam
	// owns the binary), never shorten URLs through an external service, and keep
	// the cache and the download directory inside the volume.
	defaults := [][2]string{
		{"no_browser", "true"},
		{"no_update_check", "true"},
		{"no_short_urls", "true"},
		{"cache_dir", paths.CacheDir()},
		{"drive_dir", paths.DownloadsDir()},
	}
	for _, pair := range defaults {
		if err := cfg.Set("DEFAULT", pair[0], pair[1]); err != nil {
			log.Warn("cannot set a gam.cfg default", "key", pair[0], "error", err)
			return
		}
	}
	if err := cfg.Save(); err != nil {
		log.Warn("cannot save gam.cfg", "error", err)
	}
}

func detectGAM(ctx context.Context, service *services.Gam, log *slog.Logger) {
	detectCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	detected, err := service.Version(detectCtx)
	if err != nil {
		log.Warn("cannot detect the GAM version", "error", err)
		return
	}
	digest := os.Getenv("GAM_SHA256")
	if digest == "" {
		digest = imageDigest(service)
	}
	service.RegisterBundled(detectCtx, detected, digest)
	log.Info("GAM ready", "version", detected)
}

// imageDigest reads the sha256 the Dockerfile stored next to the baked install,
// so the GAM page can mark the image binary as verified.
func imageDigest(service *services.Gam) string {
	bin, err := service.Bin()
	if err != nil {
		return ""
	}
	payload, err := os.ReadFile(filepath.Join(filepath.Dir(bin), "..", "SHA256"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(payload))
}

func maintenance(ctx context.Context, runs *services.Runs, audit *services.Audit, settings *services.Settings, log *slog.Logger) {
	prune := func() {
		days := settings.Current().RetentionDays
		pruneCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		if removed, err := runs.Prune(pruneCtx, days); err != nil {
			log.Warn("cannot prune runs", "error", err)
		} else if removed > 0 {
			log.Info("pruned old runs", "count", removed, "retention_days", days)
		}
		if removed, err := audit.Prune(pruneCtx, days); err != nil {
			log.Warn("cannot prune the audit log", "error", err)
		} else if removed > 0 {
			log.Info("pruned old audit entries", "count", removed, "retention_days", days)
		}
	}
	prune()
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			prune()
		}
	}
}

// healthcheck is the container health probe; it never touches the database.
func healthcheck() int {
	port := 3000
	if raw := os.Getenv("APP_PORT"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil {
			port = parsed
		}
	}
	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Get(fmt.Sprintf("http://127.0.0.1:%d/api/health", port))
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck: status", resp.StatusCode)
		return 1
	}
	return 0
}
