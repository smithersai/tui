package hyper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/require"

	"github.com/charmbracelet/crush/internal/agent/hyper"
)

func TestDeviceNameFromHostnameUsesCodeplaneBranding(t *testing.T) {
	t.Parallel()

	require.Equal(t, "Codeplane", deviceNameFromHostname(""))
	require.Equal(t, "Codeplane (my-host)", deviceNameFromHostname("my-host"))
}

func TestDefaultUserAgentUsesCodeplaneBranding(t *testing.T) {
	t.Parallel()

	require.Equal(t, "codeplane", defaultUserAgent)
}

type deviceTransport func(*http.Request) (*http.Response, error)

func (f deviceTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Body != nil {
		defer req.Body.Close()
	}
	return f(req)
}

// These tests run serially because the OAuth client uses the default transport.
func mockDeviceRequest(t *testing.T, transport deviceTransport) {
	t.Helper()
	baseURL, original := hyper.BaseURL, http.DefaultTransport
	t.Cleanup(func() { hyper.BaseURL, http.DefaultTransport = baseURL, original })
	hyper.BaseURL = func() string { return "https://hyper.invalid" }
	http.DefaultTransport = transport
}

func deviceResponse(status int, body string) deviceTransport {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func TestDeviceErrorsOmitProviderData(t *testing.T) {
	mockDeviceRequest(t, deviceResponse(http.StatusForbidden, `{"message":"private provider message"}`))
	ctx := t.Context()
	_, err := InitiateDeviceAuth(ctx)
	require.EqualError(t, err, "device auth failed: status 403")
	_, err = pollOnce(ctx, "private-device")
	require.EqualError(t, err, "token request failed: status 403")
	_, err = ExchangeToken(ctx, "private-refresh")
	require.EqualError(t, err, "token exchange failed: status 403")
	_, err = IntrospectToken(ctx, "private-access")
	require.EqualError(t, err, "token introspection failed: status 403")
}

func TestPollOnce(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		wantErr   string
		wantToken string
	}{
		{"malformed", 200, `{"refresh_token":"private"`, "token request: status 200: invalid response", ""},
		{"invalid type", 200, `{"user_id":123456789}`, "token request: status 200: invalid response", ""},
		{"not JSON", 502, "private body", "token request failed: status 502", ""},
		{"rejected", 200, `{"error":"private code","error_description":"private message"}`, "device authorization failed", ""},
		{"pending", 200, `{"error":"authorization_pending"}`, "", ""},
		{"authorized", 200, `{"refresh_token":"test-refresh"}`, "", "test-refresh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mockDeviceRequest(t, deviceResponse(tc.status, tc.body))
			result, err := pollOnce(t.Context(), "private-device")
			if tc.wantErr != "" {
				require.EqualError(t, err, tc.wantErr)
				require.Zero(t, result)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tc.wantToken, result.RefreshToken)
		})
	}
}

func TestPollOnceRequestErrors(t *testing.T) {
	mockDeviceRequest(t, func(req *http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("private failure at %s", req.URL)
	})
	_, err := pollOnce(t.Context(), "private-device%")
	require.EqualError(t, err, "token request: create request failed")
	_, err = pollOnce(t.Context(), "private-device")
	require.EqualError(t, err, "token request: execute request failed")

	mockDeviceRequest(t, func(*http.Request) (*http.Response, error) {
		body := iotest.ErrReader(errors.New("private read error"))
		return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
	})
	_, err = pollOnce(t.Context(), "private-device")
	require.EqualError(t, err, "token request: status 200: read response failed")

	for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
		mockDeviceRequest(t, func(req *http.Request) (*http.Response, error) {
			return nil, fmt.Errorf("private failure at %s: %w", req.URL, cause)
		})
		_, err = pollOnce(t.Context(), "private-device")
		require.ErrorIs(t, err, cause)
		require.EqualError(t, err, "token request: "+cause.Error())
	}
}
