package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPprofServerStartsWhenProfileEnabled(t *testing.T) {
	t.Setenv("CODEPLANE_PROFILE", "1")
	server := startPprof("127.0.0.1:0")
	require.NotNil(t, server)
	t.Cleanup(func() { require.NoError(t, server.Close()) })

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+server.Addr+"/debug/pprof/", nil)
	require.NoError(t, err)
	resp, err := client.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestPprofServerStaysOffWhenProfileDisabled(t *testing.T) {
	t.Setenv("CODEPLANE_PROFILE", "")
	server := startPprof("127.0.0.1:0")
	if server != nil {
		defer server.Close()
	}
	require.Nil(t, server)
}
