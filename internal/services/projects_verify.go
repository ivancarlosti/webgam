package services

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/ivancarlosti/webgam/internal/gam"
	"github.com/ivancarlosti/webgam/internal/models"
)

// VerifyResult is the outcome of a project verification (`gam version` pinned to
// the section).
type VerifyResult struct {
	OK         bool      `json:"ok"`
	Status     string    `json:"status"`
	Output     string    `json:"output"`
	Version    string    `json:"version"`
	Section    string    `json:"section"`
	VerifiedAt time.Time `json:"verified_at"`
}

var sectionLine = regexp.MustCompile(`(?i)Section:\s*([A-Za-z0-9_-]+)`)

// Verify runs a harmless command with the project's section and credentials
// pinned, then records the result. A negative outcome is a normal result, not
// an error: the UI needs the output to explain what is wrong.
func (p *Projects) Verify(ctx context.Context, slug, operator, ip string) (VerifyResult, error) {
	row, err := p.BySlug(ctx, slug)
	if err != nil {
		return VerifyResult{}, err
	}
	result := VerifyResult{Status: "error", VerifiedAt: nowUTC()}

	bin, err := p.resolve()
	if err != nil {
		result.Output = err.Error()
		p.recordVerify(ctx, row, result)
		return result, nil
	}

	runCtx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()

	var mu sync.Mutex
	var output strings.Builder
	proc, err := gam.Start(runCtx, gam.ExecOptions{
		Bin:  bin,
		Argv: []string{"version"},
		Dir:  p.paths.ProjectWorkDir(row.Slug),
		Env:  p.paths.GamEnv(gam.EnvOptions{Section: row.Slug, ConfigDir: row.ConfigDir}),
		OnChunk: func(stream, chunk string) {
			mu.Lock()
			if output.Len() < 128<<10 {
				output.WriteString(chunk)
			}
			mu.Unlock()
		},
	})
	if err == nil {
		code, _ := proc.Wait()
		if code == 0 {
			result.OK = true
			result.Status = "ok"
		} else if runCtx.Err() == context.DeadlineExceeded {
			result.Status = "timeout"
		}
	} else {
		result.Output = err.Error()
	}
	mu.Lock()
	result.Output = strings.TrimSpace(result.Output + "\n" + output.String())
	mu.Unlock()
	if len(result.Output) > 128<<10 {
		result.Output = result.Output[:128<<10]
	}

	if match := sectionLine.FindStringSubmatch(result.Output); match != nil {
		result.Section = match[1]
		if row.Slug != "" && !strings.EqualFold(result.Section, row.Slug) {
			result.OK = false
			result.Status = "mismatch"
			result.Output += fmt.Sprintf("\nwebgam: GAM reported section %q instead of %q; nothing was executed for this project.\n", result.Section, row.Slug)
		}
	}
	result.Version = gam.ParseGAMVersion(result.Output)
	p.recordVerify(ctx, row, result)
	p.audit.Log(ctx, Entry{
		Operator: operator, ClientIP: ip, Action: ActionProjectVerify,
		Project: row.Slug, Target: row.Name,
		Detail: map[string]any{"status": result.Status, "version": result.Version, "section": result.Section},
	})
	return result, nil
}

func (p *Projects) recordVerify(ctx context.Context, row models.Project, result VerifyResult) {
	updates := map[string]any{"last_verify_status": result.Status}
	if result.OK {
		updates["last_verified_at"] = result.VerifiedAt
	}
	if err := p.db.WithContext(ctx).Model(&models.Project{}).Where("id = ?", row.ID).Updates(updates).Error; err != nil {
		p.log.Error("cannot record the verification", "error", err)
	}
}
