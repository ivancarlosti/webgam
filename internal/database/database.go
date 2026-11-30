// Package database opens the external MySQL/MariaDB connection, runs the
// migrations and hosts the settings repository.
package database

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/models"
)

// DB embeds *gorm.DB so services can use it directly.
type DB struct {
	*gorm.DB
}

// DSN builds the driver DSN. The password is handed to the driver as a field,
// never spliced into a string, so `@`, `/` and `:` inside it are safe.
func DSN(cfg config.Database) string {
	mc := mysqldriver.NewConfig()
	mc.User = cfg.Username
	mc.Passwd = cfg.Password
	mc.Net = "tcp"
	mc.Addr = net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	mc.DBName = cfg.Name
	mc.ParseTime = true
	mc.Loc = time.UTC
	mc.InterpolateParams = true
	mc.Params = map[string]string{"charset": "utf8mb4", "collation": "utf8mb4_unicode_ci"}
	if cfg.SSL {
		mc.TLSConfig = "skip-verify"
	}
	return mc.FormatDSN()
}

// slogWriter adapts slog to GORM's logger.Writer interface.
type slogWriter struct{ log *slog.Logger }

// Printf emits GORM's SQL log lines at warn level: the configured LogLevel
// already filters them, so only slow queries and errors reach this point.
func (w slogWriter) Printf(format string, args ...any) {
	w.log.Warn(fmt.Sprintf(format, args...))
}

// Open connects, pings (with retries: the database container may still be
// starting) and configures the pool.
func Open(ctx context.Context, cfg config.Database, log *slog.Logger) (*DB, error) {
	gormCfg := &gorm.Config{
		NowFunc: func() time.Time { return time.Now().UTC() },
		Logger: gormlogger.New(slogWriter{log: log}, gormlogger.Config{
			SlowThreshold:             2 * time.Second,
			LogLevel:                  gormlogger.Warn,
			IgnoreRecordNotFoundError: true,
			ParameterizedQueries:      true,
			Colorful:                  false,
		}),
	}

	var lastErr error
	for attempt := 1; attempt <= 15; attempt++ {
		db, err := gorm.Open(mysql.Open(DSN(cfg)), gormCfg)
		if err == nil {
			sqlDB, err := db.DB()
			if err != nil {
				return nil, fmt.Errorf("database: cannot access sql.DB: %w", err)
			}
			sqlDB.SetMaxOpenConns(25)
			sqlDB.SetMaxIdleConns(5)
			sqlDB.SetConnMaxLifetime(30 * time.Minute)
			sqlDB.SetConnMaxIdleTime(5 * time.Minute)

			pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			err = sqlDB.PingContext(pingCtx)
			cancel()
			if err == nil {
				log.Info("database connected", "host", cfg.Host, "port", cfg.Port, "database", cfg.Name, "ssl", cfg.SSL)
				return &DB{DB: db}, nil
			}
			lastErr = err
			_ = sqlDB.Close()
		} else {
			lastErr = err
		}
		if attempt == 15 {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("database: %w", ctx.Err())
		case <-time.After(2 * time.Second):
		}
		log.Warn("database not ready, retrying", "attempt", attempt, "error", lastErr)
	}
	return nil, fmt.Errorf("database: cannot connect after 15 attempts: %w", lastErr)
}

// Migrate creates or updates every table. AutoMigrate only adds columns and
// indexes; it never drops anything.
func (d *DB) Migrate(ctx context.Context) error {
	if err := d.WithContext(ctx).AutoMigrate(
		&models.Setting{},
		&models.Project{},
		&models.Run{},
		&models.Job{},
		&models.APIToken{},
		&models.AuditLog{},
		&models.GamInstall{},
	); err != nil {
		return fmt.Errorf("database: migration failed: %w", err)
	}
	return nil
}

// Ping reports whether the database is reachable right now.
func (d *DB) Ping(ctx context.Context) error {
	sqlDB, err := d.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// Close releases the connection pool.
func (d *DB) Close() error {
	if d == nil || d.DB == nil {
		return nil
	}
	sqlDB, err := d.DB.DB()
	if err != nil {
		return err
	}
	if err := sqlDB.Close(); err != nil && !errors.Is(err, gorm.ErrInvalidDB) {
		return err
	}
	return nil
}
