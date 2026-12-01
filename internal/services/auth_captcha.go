package services

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// recaptchaEndpoint is Google's verification endpoint (v2 and v3).
const recaptchaEndpoint = "https://www.google.com/recaptcha/api/siteverify"

// recaptchaMinimumScore is the v3 threshold below which the login is refused.
const recaptchaMinimumScore = 0.5

type recaptchaResponse struct {
	Success    bool     `json:"success"`
	Score      float64  `json:"score"`
	Action     string   `json:"action"`
	ErrorCodes []string `json:"error-codes"`
}

// VerifyCaptcha checks a reCAPTCHA token when the captcha is configured. With no
// keys configured it is a no-op, so the account mode works without Google.
func (a *Auth) VerifyCaptcha(ctx context.Context, token, remoteIP string) error {
	if !a.cfg.Recaptcha.Enabled() {
		return nil
	}
	if strings.TrimSpace(token) == "" {
		return BadRequest(CodeCaptchaFailed, "the captcha token is missing")
	}
	form := url.Values{}
	form.Set("secret", a.cfg.Recaptcha.SecretKey)
	form.Set("response", token)
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, recaptchaEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Internal("cannot build the captcha request: %v", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	client := &http.Client{Timeout: 10 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return Unavailable(CodeUnavailable, "cannot reach reCAPTCHA: %v", err)
	}
	defer response.Body.Close()

	var payload recaptchaResponse
	if err := json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&payload); err != nil {
		return Unavailable(CodeUnavailable, "cannot read the reCAPTCHA answer: %v", err)
	}
	if !payload.Success {
		return Forbidden(CodeCaptchaFailed, "the captcha verification failed")
	}
	// v2 responses carry no score; v3 responses do.
	if payload.Score > 0 && payload.Score < recaptchaMinimumScore {
		return Forbidden(CodeCaptchaFailed, "the captcha score is too low")
	}
	return nil
}
