// Package database opens the MariaDB/MySQL connection, runs the migrations and
// provides the small key/value store behind the settings service.
package database

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"

	"github.com/ivancarlosti/webgam/internal/config"
	"github.com/ivancarlosti/webgam/internal/models"
)

// DB wraps the GORM handle with the bits the server needs.
type DB struct {
	*gorm.DB
	log *slog.Logger
}

// Open connects to the database and verifies the connection before returning.
func Open(ctx context.Context, cfg config.Database, log *slog.Logger) (*DB, error) {
	handle, err := gorm.Open(mysql.Open(cfg.DSN()), &gorm.Config{
		Logger:                 gormlogger.Default.LogMode(gormlogger.Warn),
		SkipDefaultTransaction: true,
		NowFunc:                func() time.Time { return time.Now().UTC() },
	})
	if err != nil {
		return nil, fmt.Errorf("database: cannot open the handle: %w", err)
	}
	sqlDB, err := handle.DB()
	if err != nil {
		return nil, fmt.Errorf("database: cannot reach the connection pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(20)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)
	sqlDB.SetConnMaxIdleTime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := sqlDB.PingContext(pingCtx); err != nil {
		return nil, fmt.Errorf("database: cannot connect to %s:%d/%s: %w", cfg.Host, cfg.Port, cfg.Name, err)
	}
	log.Info("connected to the database", "host", cfg.Host, "port", cfg.Port, "name", cfg.Name)
	return &DB{DB: handle, log: log}, nil
}

// Migrate creates or updates every table.
func (db *DB) Migrate(ctx context.Context) error {
	modelsToMigrate := []any{
		&models.Setting{},
		&models.Project{},
		&models.Run{},
		&models.APIToken{},
		&models.AuditLog{},
	}
	if err := db.WithContext(ctx).AutoMigrate(modelsToMigrate...); err != nil {
		return fmt.Errorf("database: migration failed: %w", err)
	}
	db.log.Info("database schema is up to date")
	return nil
}

// Ping checks the connection, used by the health endpoint.
func (db *DB) Ping(ctx context.Context) error {
	sqlDB, err := db.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.PingContext(ctx)
}

// Close releases the pool.
func (db *DB) Close() error {
	sqlDB, err := db.DB.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}
