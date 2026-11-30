package handlers

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/database"
	gampkg "github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
	"github.com/ivancarlosti/webgam/internal/services"
	"github.com/ivancarlosti/webgam/internal/version"
)

const fakeGam = `case "$1" in
version) echo "GAM 7.53.01"; echo "Section: ${GAMCFGSECTION:-default}"; exit 0 ;;
fail) echo "boom" >&2; exit 3 ;;
slow) sleep 30 ;;
env) echo "SECTION=$GAMCFGSECTION"; echo "CONFIGDIR=$GAMUSERCONFIGDIR" ;;
*) echo "ran $*" ;;
esac`

type apiEnv struct {
	Engine   *gin.Engine
	Projects *services.Projects
	Runs     *services.Runs
	DB       *database.DB
	Cfg      *config.Config
	Bin      string
}

func newAPIEnv(t *testing.T, mode models.AuthMode) *apiEnv {
	t.Helper()
	root := filepath.Join(t.TempDir(), "data")
	cfg := &config.Config{
		AppURL:          "http://localhost:3000",
		AppPort:         3000,
		LogLevel:        "error",
		EncryptionKey:   []byte("0123456789abcdef0123456789abcdef"),
		AuthMethod:      mode,
		AccountLogin:    "admin@example.com",
		AccountPassword: "this-is-a-long-password",
		SessionTTL:      time.Hour,
		DefaultLocale:   "en-US",
		DefaultTheme:    "system",
		GAM: config.GAM{
			ConfigDir: root, Bin: "/bin/true",
			RunTimeoutMinutes: 5, InteractiveTimeoutMinutes: 5,
			MaxConcurrentRuns: 2, MaxOutputKB: 256, RetentionDays: 30,
			AllowRawCommands: true,
		},
	}

	dsn := fmt.Sprintf("file:api-%d?mode=memory&cache=shared", time.Now().UnixNano())
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		NowFunc: func() time.Time { return time.Now().UTC() },
		Logger:  gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatalf("sqlite: %v", err)
	}
	if err := gdb.AutoMigrate(
		&models.Setting{}, &models.Project{}, &models.Run{}, &models.Job{},
		&models.APIToken{}, &models.AuditLog{}, &models.GamInstall{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db := &database.DB{DB: gdb}
	t.Cleanup(func() {
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	// A shared in-memory SQLite database locks with a pooled connection; the
	// API tests serialise their queries through one connection.
	if sqlDB, err := gdb.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}

	paths, err := gampkg.NewPaths(root, cfg.GAM.Bin)
	if err != nil {
		t.Fatalf("paths: %v", err)
	}
	if err := paths.EnsureBase(); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	bin := filepath.Join(t.TempDir(), "fake-gam")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+fakeGam+"\n"), 0o755); err != nil {
		t.Fatalf("fake gam: %v", err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
	settings := services.NewSettings(database.NewSettings(db), cfg)
	if err := settings.Load(context.Background()); err != nil {
		t.Fatalf("settings: %v", err)
	}
	audit := services.NewAudit(db, log)
	tokens := services.NewTokens(db, log)
	resolve := func() (string, error) { return bin, nil }
	projects := services.NewProjects(db, paths, audit, log, resolve)
	runs := services.NewRuns(db, paths, settings, audit, log, resolve)
	jobs := services.NewJobs(db, projects, runs, settings, audit, log)
	runs.OnFinish(jobs.OnRunFinished)
	releases := gampkg.NewReleaseClient("GAM-team/GAM", "")
	gamService := services.NewGam(paths, releases, gampkg.NewUpdater(paths, releases, false, log), db, settings, audit, log)

	engine := New(&Server{
		Cfg: cfg, Log: log, DB: db, Auth: services.NewAuth(cfg),
		Settings: settings, Audit: audit, Tokens: tokens, Projects: projects,
		Runs: runs, Jobs: jobs, Gam: gamService, Stats: services.NewStats(db),
		Info: version.Info{Version: "test", Commit: "test"}, Started: time.Now().UTC(),
	})
	return &apiEnv{Engine: engine, Projects: projects, Runs: runs, DB: db, Cfg: cfg, Bin: bin}
}
