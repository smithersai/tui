package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHelpbarShortcuts_TUI(t *testing.T) {
	skipUnlessCrushTUIE2E(t)

	tui := launchSmithersTUI(t)
	defer tui.Terminate()

	// Fit the full shortcut bar, including the trailing help binding.
	resizeTmuxPane(t, tui, 180, 40)

	require.NoError(t, tui.WaitForAnyText([]string{"CRUSH", "SMITHERS"}, 15*time.Second))
	require.NoError(t, tui.WaitForText("enter", 15*time.Second))
	require.NoError(t, tui.WaitForText("select", 15*time.Second))
	require.NoError(t, tui.WaitForText("c", 15*time.Second))
	require.NoError(t, tui.WaitForText("chat", 15*time.Second))
	require.NoError(t, tui.WaitForText("r", 15*time.Second))
	require.NoError(t, tui.WaitForText("refresh", 15*time.Second))
	require.NoError(t, tui.WaitForText("ctrl+g", 15*time.Second))
	require.NoError(t, tui.WaitForText("more", 15*time.Second))

	tui.SendKeys("\x12") // ctrl+r
	require.NoError(t, tui.WaitForAnyText([]string{
		"Runs [All]", "No runs found", "Loading runs", "toggle details",
	}, 10*time.Second))

	tuiApprovals := launchSmithersTUI(t)
	defer tuiApprovals.Terminate()

	require.NoError(t, tuiApprovals.WaitForAnyText([]string{"CRUSH", "SMITHERS"}, 15*time.Second))
	tuiApprovals.SendKeys("\x01") // ctrl+a
	require.NoError(t, tuiApprovals.WaitForAnyText([]string{
		"CRUSH › Approvals",
		"SMITHERS › Approvals",
		"SMITHERS › Pending Approvals",
		"CODEPLANE › Pending Approvals",
	}, 10*time.Second))
}
