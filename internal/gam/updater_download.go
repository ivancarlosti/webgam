package gam

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
)

func (u *Updater) download(ctx context.Context, asset Asset, target string, progress func(int64, int64)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.URL, nil)
	if err != nil {
		return "", fmt.Errorf("gam: cannot build the download request: %w", err)
	}
	req.Header.Set("User-Agent", "webgam")
	resp, err := u.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("gam: cannot download %s: %w", asset.Name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("gam: download of %s returned %d", asset.Name, resp.StatusCode)
	}
	total := resp.ContentLength
	if total <= 0 {
		total = asset.Size
	}
	file, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "", fmt.Errorf("gam: cannot create the download file: %w", err)
	}
	hasher := sha256.New()
	reader := &countingReader{reader: resp.Body, total: total, report: progress}
	// 512 MB is far above any GAM release; a runaway body is rejected.
	written, err := io.Copy(io.MultiWriter(file, hasher), io.LimitReader(reader, 512<<20))
	closeErr := file.Close()
	if err != nil {
		return "", fmt.Errorf("gam: cannot save the download: %w", err)
	}
	if closeErr != nil {
		return "", fmt.Errorf("gam: cannot close the download: %w", closeErr)
	}
	if written == 0 {
		return "", errors.New("gam: the download is empty")
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}
