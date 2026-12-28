// Package hyper provides functions to handle Hyper device flow authentication.
package hyper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/crush/internal/agent/hyper"
	"github.com/charmbracelet/crush/internal/event"
	crushlog "github.com/charmbracelet/crush/internal/log"
	"github.com/charmbracelet/crush/internal/oauth"
)

// DeviceAuthResponse contains the response from the device authorization endpoint.
type DeviceAuthResponse struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresIn       int    `json:"expires_in"`
}

// TokenResponse contains the response from the polling endpoint.
type TokenResponse struct {
	RefreshToken     string `json:"refresh_token,omitempty"`
	UserID           string `json:"user_id"`
	OrganizationID   string `json:"organization_id"`
	OrganizationName string `json:"organization_name"`
	Error            string `json:"error,omitempty"`
	ErrorDescription string `json:"error_description,omitempty"`
}

const defaultUserAgent = "codeplane"

// InitiateDeviceAuth calls the /device/auth endpoint to start the device flow.
func InitiateDeviceAuth(ctx context.Context) (*DeviceAuthResponse, error) {
	var authResp DeviceAuthResponse
	body := strings.NewReader(fmt.Sprintf(`{"device_name":%q}`, deviceName()))
	if err := doRequest(ctx, "device auth", http.MethodPost, "/device/auth", body, &authResp); err != nil {
		return nil, err
	}
	return &authResp, nil
}

// Keep URLs, provider messages, and response data out of OAuth diagnostics.
func doRequest(ctx context.Context, operation, method, path string, body io.Reader, result any) error {
	req, err := http.NewRequestWithContext(ctx, method, hyper.BaseURL()+path, body)
	if err != nil {
		return fmt.Errorf("%s: create request failed", operation)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", defaultUserAgent)

	client := crushlog.NewHTTPClientWithComponent("hyper_oauth")
	client.Timeout = 30 * time.Second
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", operation, requestError("execute request", err))
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%s: status %d: %w", operation, resp.StatusCode, requestError("read response", err))
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s failed: status %d", operation, resp.StatusCode)
	}
	if err := json.Unmarshal(data, result); err != nil {
		return fmt.Errorf("%s: status %d: invalid response", operation, resp.StatusCode)
	}
	return nil
}

// Preserve cancellation without wrapping transport errors that contain URLs.
func requestError(stage string, err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	default:
		return fmt.Errorf("%s failed", stage)
	}
}

func deviceName() string {
	if hostname, err := os.Hostname(); err == nil && hostname != "" {
		return deviceNameFromHostname(hostname)
	}
	return deviceNameFromHostname("")
}

func deviceNameFromHostname(hostname string) string {
	if hostname == "" {
		return "Codeplane"
	}
	return "Codeplane (" + hostname + ")"
}

// PollForToken polls the /device/token endpoint until authorization is complete.
// It respects the polling interval and handles various error states.
func PollForToken(ctx context.Context, deviceCode string, expiresIn int) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(expiresIn)*time.Second)
	defer cancel()

	d := 5 * time.Second
	ticker := time.NewTicker(d)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-ticker.C:
			result, err := pollOnce(ctx, deviceCode)
			if err != nil {
				return "", err
			}
			if result.RefreshToken != "" {
				event.Alias(result.UserID)
				return result.RefreshToken, nil
			}
		}
	}
}

func pollOnce(ctx context.Context, deviceCode string) (TokenResponse, error) {
	var result TokenResponse
	if err := doRequest(ctx, "token request", http.MethodGet, "/device/auth/"+deviceCode, nil, &result); err != nil {
		return TokenResponse{}, err
	}
	if result.RefreshToken == "" && result.Error != "authorization_pending" {
		return TokenResponse{}, errors.New("device authorization failed")
	}
	return result, nil
}

// ExchangeToken exchanges a refresh token for an access token.
func ExchangeToken(ctx context.Context, refreshToken string) (*oauth.Token, error) {
	reqBody := map[string]string{
		"refresh_token": refreshToken,
	}

	data, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	var token oauth.Token
	if err := doRequest(ctx, "token exchange", http.MethodPost, "/token/exchange", bytes.NewReader(data), &token); err != nil {
		return nil, err
	}

	token.SetExpiresAt()
	return &token, nil
}

// IntrospectTokenResponse contains the response from the token introspection endpoint.
type IntrospectTokenResponse struct {
	Active bool   `json:"active"`
	Sub    string `json:"sub,omitempty"`
	OrgID  string `json:"org_id,omitempty"`
	Exp    int64  `json:"exp,omitempty"`
	Iat    int64  `json:"iat,omitempty"`
	Iss    string `json:"iss,omitempty"`
	Jti    string `json:"jti,omitempty"`
}

// IntrospectToken validates an access token using the introspection endpoint.
// Implements OAuth2 Token Introspection (RFC 7662).
func IntrospectToken(ctx context.Context, accessToken string) (*IntrospectTokenResponse, error) {
	reqBody := map[string]string{
		"token": accessToken,
	}

	data, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	var result IntrospectTokenResponse
	if err := doRequest(ctx, "token introspection", http.MethodPost, "/token/introspect", bytes.NewReader(data), &result); err != nil {
		return nil, err
	}
	return &result, nil
}
