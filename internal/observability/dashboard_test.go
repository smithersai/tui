package observability_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestGrafanaDashboard(t *testing.T) {
	t.Parallel()

	const dir = "../../docs/prometheus/"
	data, err := os.ReadFile(dir + "codeplane.grafana.json")
	require.NoError(t, err)
	var dashboard struct {
		Inputs []struct {
			Name, Type, PluginID string
		} `json:"__inputs"`
		Panels []struct {
			Datasource struct{ Type, UID string }
			Targets    []struct{ Expr, LegendFormat string }
		}
	}
	require.NoError(t, json.Unmarshal(data, &dashboard))
	require.Len(t, dashboard.Inputs, 1)
	input := dashboard.Inputs[0]
	require.NotEmpty(t, input.Name)
	require.Equal(t, "datasource", input.Type)
	require.Equal(t, "prometheus", input.PluginID)

	data, err = os.ReadFile(dir + "codeplane.rules.yml")
	require.NoError(t, err)
	var rules struct {
		Groups []struct {
			Name  string
			Rules []struct{ Record string }
		}
	}
	require.NoError(t, yaml.Unmarshal(data, &rules))

	var records []string
	for _, group := range rules.Groups {
		if group.Name != "codeplane.http" {
			continue
		}
		for _, rule := range group.Rules {
			if rule.Record != "" {
				records = append(records, rule.Record)
			}
		}
	}
	require.Len(t, records, 3, "expected HTTP throughput, error ratio and p95")

	// The scrape tests in gauges_test.go verify the exported gauge names.
	want := append(records,
		"up",
		"codeplane_permission_backlog",
		"codeplane_permission_active_requests",
		"codeplane_pubsub_subscribers",
	)

	// Direct selectors preserve instance boundaries and gaps on idle routes.
	var got []string
	for _, panel := range dashboard.Panels {
		require.Equal(t, "prometheus", panel.Datasource.Type)
		require.Equal(t, "${"+input.Name+"}", panel.Datasource.UID)
		require.NotEmpty(t, panel.Targets)
		for _, target := range panel.Targets {
			name, ok := strings.CutSuffix(target.Expr, `{job="codeplane"}`)
			require.True(t, ok, "unexpected selector %q", target.Expr)
			require.Contains(t, target.LegendFormat, "{{job}}")
			require.Contains(t, target.LegendFormat, "{{instance}}")
			switch {
			case strings.HasPrefix(name, "job_instance_route:"):
				require.Contains(t, target.LegendFormat, "{{route}}")
			case name == "codeplane_pubsub_subscribers":
				require.Contains(t, target.LegendFormat, "{{broker}}")
			}
			got = append(got, name)
		}
	}
	require.ElementsMatch(t, want, got)
}
