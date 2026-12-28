package log

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHTTPRoundTripLogger(t *testing.T) {
	// Create a test server that returns a 500 error
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Custom-Header", "test-value")
		w.WriteHeader(http.StatusInternalServerError)
		w.Write([]byte(`{"error": "Internal server error", "code": 500}`))
	}))
	defer server.Close()

	// Create HTTP client with logging
	client := NewHTTPClient()

	// Make a request
	req, err := http.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		server.URL,
		strings.NewReader(`{"test": "data"}`),
	)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer secret-token")

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	// Verify response
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("Expected status code 500, got %d", resp.StatusCode)
	}
}

type trackedBody struct {
	*strings.Reader
	closed bool
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}

func TestHTTPDebugLogsMetadataWithoutTouchingBodies(t *testing.T) {
	var logs bytes.Buffer
	setupFileLogger(t, filepath.Join(t.TempDir(), "debug.log"), true, &logs)

	const prompt = `{"prompt":"canary-prompt"}`
	const answer = `{"content":"canary-answer"}`
	requestBody := &trackedBody{Reader: strings.NewReader(prompt)}
	responseBody := &trackedBody{Reader: strings.NewReader(answer)}
	req, err := http.NewRequestWithContext(t.Context(), "canary-method",
		"https://canary-user:canary-password@canary-host.test/canary-path?q=canary-query", requestBody)
	require.NoError(t, err)
	req.Header.Set("X-Extra", "canary-header")
	req.Header.Set("Content-Type", "application/json")

	client := NewHTTPClientWithTransport("fetch_tool", roundTripFunc(func(r *http.Request) (*http.Response, error) {
		require.Same(t, requestBody, r.Body)
		require.False(t, requestBody.closed)
		require.Equal(t, len(prompt), requestBody.Len())
		require.Equal(t, "canary-method", r.Method)
		require.Equal(t, req.URL, r.URL)
		require.Equal(t, "canary-header", r.Header.Get("X-Extra"))
		require.NotEmpty(t, r.Header.Get("X-Request-ID"))
		require.NoError(t, r.Body.Close())
		return &http.Response{
			StatusCode: http.StatusBadGateway,
			Status:     "502 canary-status",
			Header:     http.Header{"X-Extra": {"canary-response"}},
			Body:       responseBody,
		}, nil
	}), 0)
	resp, err := client.Do(req)
	require.NoError(t, err)
	require.Empty(t, req.Header.Get("X-Request-ID"))
	require.Same(t, responseBody, resp.Body)
	require.False(t, responseBody.closed)
	require.Equal(t, len(answer), responseBody.Len())
	require.NoError(t, resp.Body.Close())
	require.True(t, responseBody.closed)
	require.Contains(t, logs.String(), "HTTP request")
	require.Contains(t, logs.String(), "HTTP response")
	require.Contains(t, logs.String(), `"status_code":502`)
	require.Contains(t, logs.String(), `"method":"other"`)
	require.NotContains(t, logs.String(), "canary")
}

func TestHTTPTransportErrorOmittedFromLogs(t *testing.T) {
	var logs bytes.Buffer
	setupFileLogger(t, filepath.Join(t.TempDir(), "debug.log"), true, &logs)
	transportErr := errors.New("canary-error")
	client := NewHTTPClientWithTransport("canary-component", roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, transportErr
	}), 0)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/canary", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	require.ErrorIs(t, err, transportErr)
	require.Nil(t, resp)
	require.Contains(t, logs.String(), "HTTP request failed")
	require.NotContains(t, logs.String(), "canary")
}

func TestNewHTTPClientWithTransportDoesNotDrainSSEBody(t *testing.T) {
	setupFileLogger(t, filepath.Join(t.TempDir(), "debug.log"), true)

	release := make(chan struct{})
	released := false
	releaseStream := func() {
		if !released {
			close(release)
			released = true
		}
	}
	defer releaseStream()

	client := NewHTTPClientWithTransport("test_stream", roundTripFunc(func(req *http.Request) (*http.Response, error) {
		pr, pw := io.Pipe()
		go func() {
			_, _ = io.WriteString(pw, "data: first\n\n")
			<-release
			_ = pw.Close()
		}()
		return &http.Response{
			StatusCode: http.StatusOK,
			Header: http.Header{
				"Content-Type": []string{"text/event-stream"},
			},
			Body: pr,
		}, nil
	}), 0)

	done := make(chan error, 1)
	go func() {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.com/events", nil)
		if err != nil {
			done <- err
			return
		}
		req.Header.Set("Accept", "text/event-stream")

		resp, err := client.Do(req)
		if err != nil {
			done <- err
			return
		}
		defer resp.Body.Close()

		line, err := bufio.NewReader(resp.Body).ReadString('\n')
		if err != nil {
			done <- err
			return
		}
		if !strings.Contains(line, "data: first") {
			done <- io.ErrUnexpectedEOF
			return
		}
		done <- nil
	}()

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(500 * time.Millisecond):
		releaseStream()
		t.Fatal("HTTP client blocked on SSE body before returning the response")
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return fn(req)
}
