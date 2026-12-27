package e2e_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func writeFixtureConfig(t *testing.T, dir, body string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "smithers-tui.json"), []byte(body), 0o644))
}

func TestSmithersDomainSystemPrompt_TUI(t *testing.T) {
	skipUnlessCrushTUIE2E(t)

	tui := launchSmithersTUI(t)
	defer tui.Terminate()

	require.NoError(t, tui.WaitForAnyText([]string{"CRUSH", "SMITHERS"}, 15*time.Second))
	require.NoError(t, tui.WaitForText("Run Workflow", 10*time.Second))
	require.NoError(t, tui.WaitForNoText("Init Smithers", 5*time.Second))
	require.NoError(t, tui.WaitForNoText("Init Crush", 5*time.Second))

	// An empty workspace shows the workflow list after selecting Run Workflow.
	tui.SendKeys("\r")
	require.NoError(t, tui.WaitForText("Available Workflows", 10*time.Second))
}

func TestSmithersDomainSystemPrompt_CoderFallback_TUI(t *testing.T) {
	skipUnlessCrushTUIE2E(t)

	tui := launchFixtureTUI(t, newConfiguredFixture(t))
	defer tui.Terminate()

	require.NoError(t, tui.WaitForAnyText([]string{"CRUSH", "SMITHERS"}, 15*time.Second))
	require.NoError(t, tui.WaitForAnyText([]string{
		"Initialize Smithers",
		"Run Workflow",
		"New Chat",
	}, 10*time.Second))
	require.NoError(t, tui.WaitForNoText("Init Smithers", 5*time.Second))
	require.NoError(t, tui.WaitForNoText("Run Dashboard", 5*time.Second))
}
