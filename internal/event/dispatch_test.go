package event

import (
	"testing"
	"time"

	"github.com/posthog/posthog-go"
	"github.com/stretchr/testify/require"
)

func TestTelemetryDisabled(t *testing.T) {
	c := recordEvents(t)
	client = nil
	Alias("sensitive-user")
	PromptSent("invalid-pair")
	Flush()
	require.Empty(t, c.logs.String())
}

func TestCaptureSettingsAreAuthoritativeAndScopedToEachEvent(t *testing.T) {
	c := recordEvents(t)
	require.Equal(t, "sensitive-device", GetID())
	SetNonInteractive(true)
	SetContinueBySessionID(true)
	SetContinueLastSession(false)
	PromptSent("model", "example", "NonInteractive", false)
	SetNonInteractive(false)
	SetContinueBySessionID(false)
	SetContinueLastSession(true)
	SessionShown(true)

	require.Equal(t, []posthog.Message{
		posthog.Capture{
			DistinctId: "sensitive-device", Event: "prompt sent",
			Properties: posthog.Properties{
				"model": "example", "NonInteractive": true,
				"ContinueSessionByID": true, "ContinueLastSession": false,
			},
		},
		posthog.Capture{
			DistinctId: "sensitive-device", Event: "session shown",
			Properties: posthog.Properties{
				"json": true, "NonInteractive": false,
				"ContinueSessionByID": false, "ContinueLastSession": true,
			},
		},
	}, c.messages)
	require.Empty(t, c.logs.String())
}

func TestAppLifecycle(t *testing.T) {
	c := recordEvents(t)
	AppInitialized()
	require.NotZero(t, appStartTime)
	require.Zero(t, c.closes)
	appStartTime = time.Now().Add(-3 * time.Second)
	AppExited()
	require.Len(t, c.messages, 2)
	require.Equal(t, "app initialized", c.messages[0].(posthog.Capture).Event)
	exit := c.messages[1].(posthog.Capture)
	require.Equal(t, "app exited", exit.Event)
	duration := exit.Properties["app duration in seconds"].(int64)
	require.GreaterOrEqual(t, duration, int64(3))
	require.Equal(t, (time.Duration(duration) * time.Second).String(), exit.Properties["app duration pretty"])
	require.Equal(t, 1, c.closes)
	require.Empty(t, c.logs.String())
}

func TestEventNamesAndProperties(t *testing.T) {
	c := recordEvents(t)
	check := func(name string, props posthog.Properties) {
		t.Helper()
		require.Equal(t, []posthog.Message{
			posthog.Capture{DistinctId: "sensitive-device", Event: name, Properties: props},
		}, c.messages)
		c.messages = nil
	}

	for name, emit := range map[string]func(){
		"session created":   SessionCreated,
		"session deleted":   SessionDeleted,
		"session switched":  SessionSwitched,
		"filepicker opened": FilePickerOpened,
		"stats viewed":      StatsViewed,
	} {
		emit()
		check(name, posthog.Properties{})
	}
	for name, emit := range map[string]func(bool){
		"session listed":     SessionListed,
		"session shown":      SessionShown,
		"session last shown": SessionLastShown,
		"session deleted":    SessionDeletedCommand,
		"session renamed":    SessionRenamed,
	} {
		for _, asJSON := range []bool{true, false} {
			emit(asJSON)
			check(name, posthog.Properties{"json": asJSON})
		}
	}
	for name, emit := range map[string]func(...any){
		"chat target picker opened":     ChatTargetPickerOpened,
		"chat target selected":          ChatTargetSelected,
		"chat target handoff completed": ChatTargetHandoffCompleted,
		"chat target handoff failed":    ChatTargetHandoffFailed,
		"prompt sent":                   PromptSent,
		"prompt responded":              PromptResponded,
		"tokens used":                   TokensUsed,
	} {
		emit("source", "example", "count", 1)
		check(name, posthog.Properties{"source": "example", "count": 1})
	}
	require.Empty(t, c.logs.String())
}
