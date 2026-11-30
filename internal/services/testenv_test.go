package services

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

const defaultFakeGam = `case "$1" in
version) echo "GAM 7.53.01"; echo "Section: ${GAMCFGSECTION:-default}"; exit 0 ;;
fail) echo "boom" >&2; exit 3 ;;
slow) sleep 30 ;;
env) echo "SECTION=$GAMCFGSECTION"; echo "CONFIGDIR=$GAMUSERCONFIGDIR" ;;
*) echo "ran $*" ;;
esac`

type testEnv struct {
	Cfg      *config.Config
	DB       *database.DB
	Paths    *gam.Paths
	Settings *Settings
	Audit    *Audit
	Projects *Projects
	Runs     *Runs
	Jobs     *Jobs
	Bin      string
	Log      *slog.Logger
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, &slog.HandlerOptions{Level: slog.LevelError}))
}

func newTestEnv(t *testing.T, gamBody string) *testEnv {
	t.Helper()
	root := filepath.Join(t.TempDir(), "data")
	cfg := &config.Config{
		AppURL:        "http://localhost:3000",
		AppPort:       3000,
		LogLevel:      "error",
		EncryptionKey: []byte("0123456789abcdef0123456789abcdef"),
		AuthMethod:    models.AuthNone,
		SessionTTL:    time.Hour,
		DefaultLocale: "en-US",
		DefaultTheme:  "system",
		GAM: config.GAM{
			ConfigDir:                 root,
			Bin:                       "/bin/true",
			RunTimeoutMinutes:         5,
			InteractiveTimeoutMinutes: 5,
			MaxConcurrentRuns:         2,
			MaxOutputKB:               256,
			RetentionDays:             30,
			AllowRawCommands:          true,
		},
	}

	dsn := fmt.Sprintf("file:test-%d?mode=memory&cache=shared", time.Now().UnixNano())
	gdb, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{
		NowFunc: func() time.Time { return time.Now().UTC() },
		Logger:  gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	// SQLite with a shared in-memory database locks when several pooled
	// connections write at once; the tests serialise through one connection.
	if sqlDB, err := gdb.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
	}
	if err := gdb.AutoMigrate(
		&models.Setting{}, &models.Project{}, &models.Run{}, &models.Job{},
		&models.APIToken{}, &models.AuditLog{}, &models.GamInstall{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db := &database.DB{DB: gdb}

	paths, err := gam.NewPaths(root, cfg.GAM.Bin)
	if err != nil {
		t.Fatalf("paths: %v", err)
	}
	if err := paths.EnsureBase(); err != nil {
		t.Fatalf("ensure: %v", err)
	}

	bin := filepath.Join(t.TempDir(), "fake-gam")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"+gamBody+"\n"), 0o755); err != nil {
		t.Fatalf("fake gam: %v", err)
	}

	log := testLogger()
	settings := NewSettings(database.NewSettings(db), cfg)
	if err := settings.Load(context.Background()); err != nil {
		t.Fatalf("settings: %v", err)
	}
	audit := NewAudit(db, log)
	resolve := func() (string, error) { return bin, nil }
	projects := NewProjects(db, paths, audit, log, resolve)
	runs := NewRuns(db, paths, settings, audit, log, resolve)
	jobs := NewJobs(db, projects, runs, settings, audit, log)
	runs.OnFinish(jobs.OnRunFinished)

	return &testEnv{
		Cfg: cfg, DB: db, Paths: paths, Settings: settings, Audit: audit,
		Projects: projects, Runs: runs, Jobs: jobs, Bin: bin, Log: log,
	}
}

func (e *testEnv) createProject(t *testing.T, slug string) models.Project {
	t.Helper()
	view, err := e.Projects.Create(context.Background(), ProjectInput{
		Slug:       slug,
		Name:       slug + " corp",
		Domain:     slug + ".example.com",
		AdminEmail: "admin@" + slug + ".example.com",
		AuthMode:   string(models.ProjectOAuth),
	}, "tester", "127.0.0.1")
	if err != nil {
		t.Fatalf("create project %q: %v", slug, err)
	}
	return view.Project
}

func (e *testEnv) waitRun(t *testing.T, id uint) models.Run {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		run, err := e.Runs.Get(context.Background(), id)
		if err != nil {
			t.Fatalf("get run %d: %v", id, err)
		}
		if models.RunStatus(run.Status).Terminal() {
			return run
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("run %d did not finish", id)
	return models.Run{}
}
