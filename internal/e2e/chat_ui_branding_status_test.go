package e2e_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestChatUIBrandingStatus_TUI(t *testing.T) {
	skipUnlessCrushTUIE2E(t)

	tui := launchSmithersTUI(t)
	defer tui.Terminate()

	require.NoError(t, tui.WaitForAnyText([]string{"CRUSH", "SMITHERS"}, 15*time.Second))
	require.NoError(t, tui.WaitForNoText("Charm™", 5*time.Second))

	tui.SendKeys("\x03") // ctrl+c
}
