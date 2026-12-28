package event

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/posthog/posthog-go"
	"github.com/stretchr/testify/require"
)

type recordingClient struct {
	posthog.Client
	messages []posthog.Message
	closes   int
	err      error
	logs     bytes.Buffer
}

func (c *recordingClient) Enqueue(m posthog.Message) error {
	c.messages = append(c.messages, m)
	return c.err
}

func (c *recordingClient) Close() error {
	c.closes++
	return c.err
}

// Tests run serially because the event client and logger are process globals.
func recordEvents(t *testing.T) *recordingClient {
	t.Helper()
	oldClient, oldID, oldProps := client, distinctId, baseProps
	oldLogger, oldStart := slog.Default(), appStartTime
	t.Cleanup(func() {
		client, distinctId, baseProps = oldClient, oldID, oldProps
		appStartTime = oldStart
		slog.SetDefault(oldLogger)
	})

	c := &recordingClient{}
	client, distinctId, baseProps = c, "sensitive-device", posthog.NewProperties()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&c.logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	return c
}

func TestErrorReportsTypeWithoutPrivateMessages(t *testing.T) {
	c := recordEvents(t)
	Error(testError("sensitive-prompt"), "input", "sensitive-property")
	Error("sensitive-panic")

	require.Len(t, c.messages, 2)
	for i, typ := range []string{"event.testError", "string"} {
		exception := c.messages[i].(posthog.Exception)
		require.Equal(t, "sensitive-device", exception.DistinctId)
		require.Len(t, exception.ExceptionList, 1)
		item := exception.ExceptionList[0]
		require.Equal(t, typ, item.Type)
		require.Equal(t, "Application error", item.Value)
		require.NotNil(t, item.Stacktrace)
		var files []string
		for _, frame := range item.Stacktrace.Frames {
			require.NotContains(t, frame.Filename, "/")
			require.NotContains(t, frame.Filename, "\\")
			files = append(files, frame.Filename)
		}
		require.Contains(t, files, "privacy_test.go")
		exception.DistinctId = ""
		body, err := json.Marshal(exception)
		require.NoError(t, err)
		require.NotContains(t, string(body), "sensitive-")
	}
	require.Empty(t, c.logs.String())
}

func TestAliasRequiresBothIdentitiesAndKeepsThemOutOfLogs(t *testing.T) {
	c := recordEvents(t)
	Alias("")
	Error(nil)
	distinctId = ""
	Alias("sensitive-user")
	Error("sensitive-panic")
	distinctId = fallbackId
	Alias("sensitive-user")
	require.Empty(t, c.messages)
	require.Empty(t, c.logs.String())

	distinctId = "sensitive-device"
	Alias("sensitive-user")
	require.Equal(t, []posthog.Message{
		posthog.Alias{DistinctId: "sensitive-device", Alias: "sensitive-user"},
	}, c.messages)
	require.Contains(t, c.logs.String(), "Aliased in PostHog")
	require.NotContains(t, c.logs.String(), "sensitive-")
}

func TestDeliveryFailuresKeepOnlyDiagnosticMetadata(t *testing.T) {
	c := recordEvents(t)
	c.err = testError("sensitive-upstream")
	Alias("sensitive-user")
	PromptSent("model", "sensitive-model")
	Error("sensitive-panic", "input", "sensitive-prompt")
	Flush()

	require.Len(t, c.messages, 3)
	require.Equal(t, 1, c.closes)
	logs := c.logs.String()
	require.NotContains(t, logs, "sensitive-")
	require.NotContains(t, logs, "Aliased in PostHog")
	decoder := json.NewDecoder(&c.logs)
	for _, want := range []string{
		"Failed to enqueue PostHog alias event",
		"Failed to enqueue PostHog event",
		"Failed to enqueue PostHog error",
		"Failed to flush PostHog events",
	} {
		var entry map[string]any
		require.NoError(t, decoder.Decode(&entry))
		require.Equal(t, want, entry["msg"])
		require.Equal(t, "ERROR", entry["level"])
		require.Equal(t, "event.testError", entry["error_type"])
	}
	require.Contains(t, logs, `"event":"prompt sent"`)
}

func TestInvalidPropertyDiagnosticsOmitKeysAndValues(t *testing.T) {
	c := recordEvents(t)
	require.Empty(t, pairsToProps("sensitive-key", "sensitive-value", "unpaired"))
	require.Equal(t, posthog.Properties{"count": 3}, pairsToProps(
		"count", 3, testError("sensitive-invalid-key"), "sensitive-value",
	))
	logs := c.logs.String()
	require.Contains(t, logs, "key-value pairs")
	require.Contains(t, logs, "key must be a string")
	require.Contains(t, logs, `"index":2`)
	require.NotContains(t, logs, "sensitive-")
}

func TestSDKDiagnosticsRetainOnlySeverity(t *testing.T) {
	c := recordEvents(t)
	for _, tc := range []struct {
		log   func(string, ...any)
		level string
	}{
		{logger{}.Debugf, "DEBUG"},
		{logger{}.Logf, "INFO"},
		{logger{}.Warnf, "WARN"},
		{logger{}.Errorf, "ERROR"},
	} {
		c.logs.Reset()
		tc.log("sensitive-format %s", "sensitive-payload")
		require.Contains(t, c.logs.String(), `"level":"`+tc.level+`"`)
		require.NotContains(t, c.logs.String(), "sensitive-")
	}
}
