package log

import (
	"net/http"
	"strings"
	"time"

	"github.com/charmbracelet/crush/internal/observability"
)

// NewHTTPClient creates an HTTP client with debug logging enabled when debug mode is on.
func NewHTTPClient() *http.Client {
	return NewHTTPClientWithComponent("http")
}

// NewHTTPClientWithComponent creates an HTTP client with observability labels.
func NewHTTPClientWithComponent(component string) *http.Client {
	return NewHTTPClientWithTransport(component, http.DefaultTransport, 0)
}

// NewHTTPClientWithTransport creates an HTTP client using the provided
// transport, observability component label, and timeout.
func NewHTTPClientWithTransport(component string, transport http.RoundTripper, timeout time.Duration) *http.Client {
	if transport == nil {
		transport = http.DefaultTransport
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &HTTPRoundTripLogger{
			Transport: transport,
			Component: component,
		},
	}
}

// HTTPRoundTripLogger is an http.RoundTripper that logs requests and responses.
type HTTPRoundTripLogger struct {
	Transport http.RoundTripper
	Component string
}

// RoundTrip logs metadata without reading or replacing either body.
func (h *HTTPRoundTripLogger) RoundTrip(req *http.Request) (*http.Response, error) {
	component := h.Component
	if strings.TrimSpace(component) == "" {
		component = "http"
	}
	return (&observability.InstrumentedRoundTripper{
		Transport:   h.Transport,
		Component:   component,
		LogRequests: true,
	}).RoundTrip(req)
}
