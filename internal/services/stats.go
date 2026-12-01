package services

import (
	"context"
	"time"

	"github.com/ivancarlosti/webgam/internal/database"
	"github.com/ivancarlosti/webgam/internal/models"
)

// Dashboard is the summary the home page shows.
type Dashboard struct {
	Projects     int64  `json:"projects"`
	Enabled      int64  `json:"enabled_projects"`
	Running      int    `json:"running"`
	Runs24h      int64  `json:"runs_24h"`
	Failed24h    int64  `json:"failed_24h"`
	TokenActive  bool   `json:"token_active"`
	ActiveTokens int64  `json:"active_tokens"`
	AuthMode     string `json:"auth_mode"`
	GAMAvailable bool   `json:"gam_available"`
	GAMVersion   string `json:"gam_version"`
	DatabaseOK   bool   `json:"database_ok"`
}

// Stats assembles the dashboard counters.
type Stats struct {
	db     *database.DB
	runs   *Runs
	gam    *GAMService
	tokens *Tokens
	auth   *Auth
}

// NewStats returns the dashboard service.
func NewStats(db *database.DB, runs *Runs, gamService *GAMService, tokens *Tokens, auth *Auth) *Stats {
	return &Stats{db: db, runs: runs, gam: gamService, tokens: tokens, auth: auth}
}

// Dashboard collects the counters in a single round trip.
func (s *Stats) Dashboard(ctx context.Context) (Dashboard, error) {
	out := Dashboard{
		Running:  s.runs.Running(),
		AuthMode: string(s.auth.Mode()),
	}
	out.DatabaseOK = s.DatabaseStatus(ctx) == nil

	var total int64
	if err := s.db.WithContext(ctx).Model(&models.Project{}).
		Where("missing = ?", false).Count(&total).Error; err != nil {
		return Dashboard{}, As(err)
	}
	out.Projects = total

	if err := s.db.WithContext(ctx).Model(&models.Project{}).
		Where("missing = ? AND enabled = ?", false, true).Count(&out.Enabled).Error; err != nil {
		return Dashboard{}, As(err)
	}

	since := time.Now().UTC().Add(-24 * time.Hour)
	if err := s.db.WithContext(ctx).Model(&models.Run{}).
		Where("created_at >= ?", since).Count(&out.Runs24h).Error; err != nil {
		return Dashboard{}, As(err)
	}
	if err := s.db.WithContext(ctx).Model(&models.Run{}).
		Where("created_at >= ? AND status = ?", since, models.RunFailed).
		Count(&out.Failed24h).Error; err != nil {
		return Dashboard{}, As(err)
	}

	active, err := s.tokens.Count(ctx)
	if err != nil {
		return Dashboard{}, err
	}
	out.ActiveTokens = active
	out.TokenActive = active > 0

	info := s.gam.Info(ctx, false)
	out.GAMAvailable = info.Available
	out.GAMVersion = info.Version
	return out, nil
}

// DatabaseStatus pings the database for the health endpoints.
func (s *Stats) DatabaseStatus(ctx context.Context) error {
	return s.db.Ping(ctx)
}
