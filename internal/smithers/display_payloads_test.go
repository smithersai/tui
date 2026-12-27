package smithers

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDisplayPropsAdjacentIdentifiers(t *testing.T) {
	t.Parallel()
	require.Equal(t, []PromptProp{
		{Name: "_team2", Type: "string"}, {Name: "Team", Type: "string"}, {Name: "team", Type: "string"},
	}, discoverPropsFromSource("{props._team2}{props.Team}{props.team}"))
}

func TestDisplayPropsIgnoreExpressionsOutsideIdentifierGrammar(t *testing.T) {
	t.Parallel()
	source := "{props.2bad} {props.name.first} {props.task-name} {props.valid}"
	require.Equal(t, []PromptProp{{Name: "valid", Type: "string"}}, discoverPropsFromSource(source))
}

func TestDisplayTemplateSubstitutesAllOccurrences(t *testing.T) {
	t.Parallel()
	require.Equal(t, "A/A", renderTemplate("{props.x}/{props.x}", map[string]any{"x": "A"}))
}

func TestDisplayTemplateReplacementsAreNotRecursive(t *testing.T) {
	t.Parallel()
	require.Equal(t, "{props.next} done", renderTemplate("{props.first} {props.next}", map[string]any{
		"first": "{props.next}", "next": "done",
	}))
}

func TestDisplayTemplateLiteralReplacementText(t *testing.T) {
	t.Parallel()
	value := "$1 + $2\n結果"
	require.Equal(t, "# "+value, renderTemplate("# {props.text}", map[string]any{"text": value}))
}

func TestDisplayTemplateDistinguishesMissingAndFalseValues(t *testing.T) {
	t.Parallel()
	require.Equal(t, "false:0::{props.absent}", renderTemplate("{props.flag}:{props.n}:{props.text}:{props.absent}",
		map[string]any{"flag": false, "n": 0, "text": ""}))
}

func TestDisplayTemplateMatchesCaseExactly(t *testing.T) {
	t.Parallel()
	require.Equal(t, "{props.Team} core", renderTemplate("{props.Team} {props.team}", map[string]any{"team": "core"}))
}

func TestDisplayPromptKeepsExplicitEmptyDefault(t *testing.T) {
	t.Parallel()
	prompt, err := parsePromptJSON([]byte(`{"id":"p","inputs":[{"name":"x","defaultValue":""},{"name":"y"}]}`))
	require.NoError(t, err)
	require.Len(t, prompt.Props, 2)
	require.NotNil(t, prompt.Props[0].DefaultValue)
	require.Empty(t, *prompt.Props[0].DefaultValue)
	require.Nil(t, prompt.Props[1].DefaultValue)
}

func TestDisplayRenderResultPrefersCanonicalField(t *testing.T) {
	t.Parallel()
	result, err := parseRenderResultJSON([]byte(`{"result":"current","rendered":"legacy"}`))
	require.NoError(t, err)
	require.Equal(t, "current", result)
}

func TestDisplayRenderResultEmptyCanonicalFallback(t *testing.T) {
	t.Parallel()
	result, err := parseRenderResultJSON([]byte(`{"result":"","rendered":"legacy"}`))
	require.NoError(t, err)
	require.Equal(t, "legacy", result)
}

func TestDisplayRunListAdaptsBareProcessRows(t *testing.T) {
	t.Parallel()
	runs, err := parseRunSummariesJSON([]byte(`[{"id":"p","workflow":"Publish","status":"waiting-event","step":"review"}]`))
	require.NoError(t, err)
	require.Equal(t, []RunSummary{{RunID: "p", WorkflowName: "Publish", Status: RunStatusWaitingEvent}}, runs)
}

func TestDisplayWrappedRunsMaintainOrdering(t *testing.T) {
	t.Parallel()
	runs, err := parseRunSummariesJSON([]byte(`{"runs":[{"id":"z","status":"failed"},{"id":"a","status":"running"}]}`))
	require.NoError(t, err)
	require.Equal(t, []RunSummary{{RunID: "z", Status: RunStatusFailed}, {RunID: "a", Status: RunStatusRunning}}, runs)
}

func TestDisplayRunSummaryKeepsZeroStartTime(t *testing.T) {
	t.Parallel()
	run, err := parseRunSummaryJSON([]byte(`{"runId":"x","startedAtMs":0,"finishedAtMs":null}`))
	require.NoError(t, err)
	require.NotNil(t, run.StartedAtMs)
	require.Zero(t, *run.StartedAtMs)
	require.Nil(t, run.FinishedAtMs)
}

func TestDisplayRunUnknownStatusStaysNeutral(t *testing.T) {
	t.Parallel()
	runs, err := parseRunSummariesJSON([]byte(`[{"runId":"r","status":"scheduled"}]`))
	require.NoError(t, err)
	require.Len(t, runs, 1)
	require.Equal(t, RunStatus("scheduled"), runs[0].Status)
	require.False(t, runs[0].Status.IsTerminal())
	require.Equal(t, RunStatusSummary{}, SummariseRuns(runs))
}

func TestDisplayErrorReasonUnescapesStructuredMessage(t *testing.T) {
	t.Parallel()
	raw := `{"message":"first\nsecond: \"retry\""}`
	require.Equal(t, "first\nsecond: \"retry\"", (RunSummary{ErrorJSON: &raw}).ErrorReason())
}

func TestDisplayStructuredMessageKeepsLongContext(t *testing.T) {
	t.Parallel()
	message := strings.Repeat("context ", 15)
	raw := `{"message":"` + message + `"}`
	require.Equal(t, message, (RunSummary{ErrorJSON: &raw}).ErrorReason())
}

func TestDisplayEmptyMessageFallsBackToDiagnostic(t *testing.T) {
	t.Parallel()
	raw := `  {"message":"","code":"EMPTY"}  `
	require.Equal(t, strings.TrimSpace(raw), (RunSummary{ErrorJSON: &raw}).ErrorReason())
}

func TestDisplayErrorReasonTrimsBeforeLimiting(t *testing.T) {
	t.Parallel()
	raw := "\n   " + strings.Repeat("a", 80) + "excess"
	require.Equal(t, strings.Repeat("a", 80), (RunSummary{ErrorJSON: &raw}).ErrorReason())
}

func TestDisplayWorkflowLaunchPrefersTopLevelRun(t *testing.T) {
	t.Parallel()
	run, err := parseWorkflowRunResultJSON([]byte(`{"runId":"current","run":{"runId":"other"}}`))
	require.NoError(t, err)
	require.Equal(t, "current", run.RunID)
}

func TestDisplayWorkflowLaunchRequiresRunIdentity(t *testing.T) {
	t.Parallel()
	run, err := parseWorkflowRunResultJSON([]byte(`{"run":{"workflowName":"Build"}}`))
	require.ErrorContains(t, err, "unexpected shape")
	require.Nil(t, run)
}

func TestDisplayTicketPreservesMarkdownSpacing(t *testing.T) {
	t.Parallel()
	ticket, err := parseTicketJSON([]byte(`{"id":"docs","content":"# Title\n\n  - first\n"}`))
	require.NoError(t, err)
	require.Equal(t, "# Title\n\n  - first\n", ticket.Content)
}

func TestDisplayTicketAllowsEmptyDraft(t *testing.T) {
	t.Parallel()
	ticket, err := parseTicketJSON([]byte(`{"id":"new"}`))
	require.NoError(t, err)
	require.Equal(t, &Ticket{ID: "new"}, ticket)
}

func TestDisplayTicketSearchRetainsRanking(t *testing.T) {
	t.Parallel()
	items, err := parseTicketsSearchResultJSON([]byte(`[{"id":"z","score":9},{"id":"a","score":2}]`))
	require.NoError(t, err)
	require.Equal(t, []Ticket{{ID: "z"}, {ID: "a"}}, items)
}

func TestDisplayTicketSearchRejectsPartialResult(t *testing.T) {
	t.Parallel()
	items, err := parseTicketsSearchResultJSON([]byte(`[{"id":"ok"},{"id":"bad","content":42}]`))
	var mismatch *json.UnmarshalTypeError
	require.ErrorAs(t, err, &mismatch)
	require.Nil(t, items)
}

func TestDisplayTableProjectionUsesColumnLabels(t *testing.T) {
	t.Parallel()
	tables, err := parseTableInfoJSON([]byte(`{"columns":["type","extra","name"],"rows":[["view",1,"latest"]]}`))
	require.NoError(t, err)
	require.Equal(t, []TableInfo{{Name: "latest", Type: "view"}}, tables)
}

func TestDisplayTableProjectionAllowsNameOnly(t *testing.T) {
	t.Parallel()
	tables, err := parseTableInfoJSON([]byte(`{"columns":["name"],"rows":[["tasks"]]}`))
	require.NoError(t, err)
	require.Equal(t, []TableInfo{{Name: "tasks"}}, tables)
}

func TestDisplayTableProjectionRequiresNameColumn(t *testing.T) {
	t.Parallel()
	_, err := parseTableInfoJSON([]byte(`{"columns":["type"],"rows":[["view"]]}`))
	require.ErrorContains(t, err, "no 'name' column")
}

func TestDisplayTableProjectionRetainsShortRows(t *testing.T) {
	t.Parallel()
	tables, err := parseTableInfoJSON([]byte(`{"columns":["name","type"],"rows":[["runs"],["tasks","table"]]}`))
	require.NoError(t, err)
	require.Equal(t, []TableInfo{{Name: "runs"}, {Name: "tasks", Type: "table"}}, tables)
}

func TestDisplayCompositePrimaryKey(t *testing.T) {
	t.Parallel()
	cols, err := parseTableColumnsJSON([]byte(`[{"name":"run","pk":1},{"name":"node","pk":2}]`))
	require.NoError(t, err)
	require.Len(t, cols, 2)
	require.True(t, cols[0].PrimaryKey)
	require.True(t, cols[1].PrimaryKey)
}

func TestDisplayLatencyInterpolatesTwoSamples(t *testing.T) {
	t.Parallel()
	m := computeLatencyMetrics([]float64{10.5, 0.5})
	require.InDelta(t, 5.5, m.P50Ms, 0.0001)
	require.InDelta(t, 10, m.P95Ms, 0.0001)
}

func TestDisplayUsageKeepsLargeCounters(t *testing.T) {
	t.Parallel()
	m, err := parseTokenMetricsJSON([]byte(`{"totalTokens":9007199254740993,"byPeriod":[{"label":"x","cacheWriteTokens":42}]}`))
	require.NoError(t, err)
	require.Equal(t, int64(9007199254740993), m.TotalTokens)
	require.Equal(t, []TokenPeriodBatch{{Label: "x", CacheWriteTokens: 42}}, m.ByPeriod)
}

func TestDisplayLatencyKeepsFractionalPeriodData(t *testing.T) {
	t.Parallel()
	m, err := parseLatencyMetricsJSON([]byte(`{"byPeriod":[{"label":"build","count":3,"meanMs":1.25,"p50Ms":1.5,"p95Ms":2.125}]}`))
	require.NoError(t, err)
	require.Equal(t, []LatencyPeriodBatch{{Label: "build", Count: 3, MeanMs: 1.25, P50Ms: 1.5, P95Ms: 2.125}}, m.ByPeriod)
}

func TestDisplayCostReportPreservesPeriodBreakdown(t *testing.T) {
	t.Parallel()
	report, err := parseCostReportJSON([]byte(`{"byPeriod":[{"label":"day","inputCostUsd":0.25,"outputCostUsd":0.5,"totalCostUsd":0.75,"runCount":2}]}`))
	require.NoError(t, err)
	require.Equal(t, []CostPeriodBatch{{Label: "day", InputCostUSD: 0.25, OutputCostUSD: 0.5, TotalCostUSD: 0.75, RunCount: 2}}, report.ByPeriod)
}

func TestDisplayMetricsPathOmitsUnsetTimeBounds(t *testing.T) {
	t.Parallel()
	filter := MetricsFilter{StartMs: -1, EndMs: 1700000000123, NodeID: "build"}
	require.Equal(t, "/metrics?nodeId=build&endMs=1700000000123", buildMetricsPath("/metrics", filter))
}
