package e2e_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestChatTargetPicker_TUI(t *testing.T) {
	skipUnlessCrushTUIE2E(t)

	t.Run("DASHBOARD_SHORTCUT_OPENS_EMBEDDED_CHAT_DIRECTLY", func(t *testing.T) {
		obsAddr := reserveObservabilityAddr(t)
		tui := launchFixtureTUIWithOptions(t, newConfiguredFixture(t), tuiLaunchOptions{
			env: chatTargetObservabilityEnv(obsAddr),
		})
		defer tui.Terminate()

		waitForDashboard(t, tui)
		waitForObservabilityReady(t, obsAddr, 10*time.Second)
		tui.SendKeys("c")
		waitForConfiguredLanding(t, tui)
		require.NoError(t, tui.WaitForNoText(chatPickerPrompt, 5*time.Second))
		waitForHTTP(t, "http://"+obsAddr+"/debug/traces?limit=200", 5*time.Second, func(resp *http.Response) error {
			require.Equal(t, http.StatusOK, resp.StatusCode)
			var spans []debugTraceSpan
			require.NoError(t, json.NewDecoder(resp.Body).Decode(&spans))
			for _, span := range spans {
				require.NotEqual(t, "chat_picker", span.Attributes["codeplane.ui.target"])
			}
			return nil
		})
	})

	t.Run("COMMAND_OPENS_PICKER_AND_ESCAPE_RETURNS_TO_DASHBOARD", func(t *testing.T) {
		fixture := newConfiguredFixture(t)
		obsAddr := reserveObservabilityAddr(t)

		tui := launchFixtureTUIWithOptions(t, fixture, tuiLaunchOptions{
			env: chatTargetObservabilityEnv(obsAddr),
		})
		defer tui.Terminate()

		waitForDashboard(t, tui)
		waitForObservabilityReady(t, obsAddr, 10*time.Second)

		openChatTargetPicker(t, tui)
		require.NoError(t, tui.WaitForText("Smithers", 5*time.Second))

		tui.SendKeys("\x1b")
		require.NoError(t, tui.WaitForNoText(chatPickerPrompt, 5*time.Second))
		require.NoError(t, tui.WaitForText("At a Glance", 10*time.Second))

		waitForTraceSpan(t, obsAddr, 10*time.Second, func(span debugTraceSpan) bool {
			return span.Name == "ui.navigation" && spanHasAttrs(span, map[string]string{
				"codeplane.ui.entrypoint": "command_palette",
				"codeplane.ui.target":     "chat_picker",
				"codeplane.ui.result":     "ok",
			})
		})
		waitForMetricAtLeast(t, obsAddr, "codeplane_ui_navigation_total", map[string]string{
			"entrypoint": "command_palette",
			"target":     "chat_picker",
			"result":     "ok",
		}, 1, 10*time.Second)
	})

	t.Run("SELECTING_SMITHERS_OPENS_EMBEDDED_CHAT_AND_RECORDS_SELECTION", func(t *testing.T) {
		fixture := newConfiguredFixture(t)
		obsAddr := reserveObservabilityAddr(t)

		tui := launchFixtureTUIWithOptions(t, fixture, tuiLaunchOptions{
			env: chatTargetObservabilityEnv(obsAddr),
		})
		defer tui.Terminate()

		waitForDashboard(t, tui)
		waitForObservabilityReady(t, obsAddr, 10*time.Second)

		openChatTargetPicker(t, tui)
		tui.SendKeys("\r")

		require.NoError(t, tui.WaitForAnyText([]string{
			"MCPs",
			"Ready for instructions",
			"Ready...",
			fixtureLargeModelName,
		}, 15*time.Second))

		waitForTraceSpan(t, obsAddr, 10*time.Second, func(span debugTraceSpan) bool {
			return span.Name == "ui.navigation" && spanHasAttrs(span, map[string]string{
				"codeplane.ui.entrypoint": "chat_picker",
				"codeplane.ui.target":     "chat_target_select",
				"codeplane.ui.result":     "ok",
				"crush.chat.target":       "smithers",
			})
		})
		waitForMetricAtLeast(t, obsAddr, "codeplane_ui_navigation_total", map[string]string{
			"entrypoint": "chat_picker",
			"target":     "chat_target_select",
			"result":     "ok",
		}, 1, 10*time.Second)
	})

	t.Run("EXTERNAL_AGENT_HANDOFF_RESUMES_AND_RECORDS_OBSERVABILITY", func(t *testing.T) {
		fixture := newConfiguredFixture(t)
		obsAddr := reserveObservabilityAddr(t)
		fakeDir := t.TempDir()
		markerPath := filepath.Join(t.TempDir(), "opencode.log")
		writeFakeChatAgent(t, fakeDir, "opencode", markerPath)

		// Only the fake agent should be discoverable, regardless of host tools.
		env := chatTargetObservabilityEnv(obsAddr)
		env["PATH"] = fakeDir
		tui := launchFixtureTUIWithOptions(t, fixture, tuiLaunchOptions{env: env})
		defer tui.Terminate()

		waitForDashboard(t, tui)
		waitForObservabilityReady(t, obsAddr, 10*time.Second)

		openChatTargetPicker(t, tui)
		require.NoError(t, tui.WaitForText("OpenCode", 10*time.Second))
		tui.SendKeys("j")
		require.NoError(t, tui.WaitForText("▸ OpenCode", 5*time.Second))
		tui.SendKeys("\r")

		require.NoError(t, waitForFileText(markerPath, "launched", 10*time.Second))
		require.NoError(t, tui.WaitForText(chatPickerPrompt, 10*time.Second))

		waitForTraceSpan(t, obsAddr, 10*time.Second, func(span debugTraceSpan) bool {
			return span.Name == "ui.navigation" && spanHasAttrs(span, map[string]string{
				"codeplane.ui.entrypoint": "chat_picker",
				"codeplane.ui.target":     "chat_target_handoff",
				"codeplane.ui.result":     "ok",
				"crush.chat.target":       "opencode",
			})
		})
		waitForMetricAtLeast(t, obsAddr, "codeplane_ui_navigation_total", map[string]string{
			"entrypoint": "chat_picker",
			"target":     "chat_target_handoff",
			"result":     "ok",
		}, 1, 10*time.Second)
	})
}

const chatPickerPrompt = "Choose how you want to chat in this workspace."

func openChatTargetPicker(t *testing.T, tui *TUITestInstance) {
	t.Helper()

	openCommandsPalette(t, tui)
	tui.SendKeys("target")
	require.NoError(t, tui.WaitForNoText("Switch Model", 5*time.Second))
	require.NoError(t, tui.WaitForText("Choose Chat Target", 5*time.Second))
	tui.SendKeys("\r")
	require.NoError(t, tui.WaitForText(chatPickerPrompt, 10*time.Second))
}

func chatTargetObservabilityEnv(addr string) map[string]string {
	return map[string]string{
		"CRUSH_OBSERVABILITY_ADDR":               addr,
		"CRUSH_OBSERVABILITY_TRACE_BUFFER_SIZE":  "128",
		"CRUSH_OBSERVABILITY_TRACE_SAMPLE_RATIO": "1",
	}
}

func writeFakeChatAgent(t *testing.T, dir, binaryName, markerPath string) string {
	t.Helper()

	script := fmt.Sprintf(`#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "%s 0.1.0"
  exit 0
fi
printf 'launched\n' >> %s
exit 0
`, binaryName, shellQuote(markerPath))

	path := filepath.Join(dir, binaryName)
	require.NoError(t, os.WriteFile(path, []byte(script), 0o755))
	return path
}
