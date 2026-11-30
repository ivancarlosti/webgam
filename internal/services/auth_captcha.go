package services

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// captchaEndpoint is Google's verification endpoint (used by both v2 and v3).
const captchaEndpoint = "https://www.google.com/recaptcha/api/siteverify"

// verifyCaptcha checks a reCAPTCHA token when a site key is configured.
func (a *Auth) verifyCaptcha(ctx context.Context, token, ip string) error {
	_, enabled := a.Captcha()
	if !enabled {
		return nil
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return Invalid("captcha", "the reCAPTCHA token is missing")
	}
	form := url.Values{}
	form.Set("secret", a.cfg.CaptchaSecret)
	form.Set("response", token)
	if ip != "" {
		form.Set("remoteip", ip)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, captchaEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("auth: cannot build the captcha request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := a.http.Do(req)
	if err != nil {
		return fmt.Errorf("auth: cannot reach reCAPTCHA: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return fmt.Errorf("auth: cannot read the captcha response: %w", err)
	}
	var result struct {
		Success    bool     `json:"success"`
		Score      float64  `json:"score"`
		Action     string   `json:"action"`
		ErrorCodes []string `json:"error-codes"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return fmt.Errorf("auth: cannot decode the captcha response: %w", err)
	}
	if !result.Success {
		detail := strings.Join(result.ErrorCodes, ", ")
		if detail == "" {
			detail = "the token was rejected"
		}
		return Invalid("captcha", "%s", detail)
	}
	return nil
}
