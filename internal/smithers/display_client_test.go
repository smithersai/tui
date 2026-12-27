package smithers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// These transactions stay in memory and never use a network transport.
type displayExchange struct {
	request string
	body    string
	reply   string
}

type displayTransport struct {
	t     *testing.T
	steps []displayExchange
}

func (d *displayTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	d.t.Helper()
	if req.Body != nil {
		defer req.Body.Close()
	}
	require.NotEmpty(d.t, d.steps, "unexpected request %s", req.URL)
	step := d.steps[0]
	d.steps = d.steps[1:]
	require.Equal(d.t, step.request, req.Method+" "+req.URL.RequestURI())
	if step.body != "" {
		require.NotNil(d.t, req.Body)
		payload, err := io.ReadAll(req.Body)
		require.NoError(d.t, err)
		require.JSONEq(d.t, step.body, string(payload))
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(step.reply)),
		Request:    req,
	}, nil
}

func offlineDisplayClient(t *testing.T, steps ...displayExchange) *Client {
	t.Helper()
	transport := &displayTransport{
		t:     t,
		steps: append([]displayExchange{{request: "GET /health", reply: "{}"}}, steps...),
	}
	t.Cleanup(func() { require.Empty(t, transport.steps, "unused exchanges") })
	return NewClient(WithAPIURL("http://display.invalid"), WithWorkspaceID("team docs"),
		WithHTTPClient(&http.Client{Transport: transport}),
		withExecFunc(func(context.Context, ...string) ([]byte, error) {
			return nil, errors.New("unexpected command fallback")
		}))
}

func TestOfflineDisplayWorkflowCatalogToDefinition(t *testing.T) {
	t.Parallel()
	c := offlineDisplayClient(t,
		displayExchange{request: "GET /api/workspaces/team%20docs/workflows", reply: `[{"id":"weekly review","name":"Review","status":"active"}]`},
		displayExchange{request: "GET /api/workspaces/team%20docs/workflows/weekly%20review", reply: `{"id":"weekly review","source":"# Review\n"}`},
	)
	rows, err := c.ListWorkflows(t.Context())
	require.NoError(t, err)
	require.Len(t, rows, 1)
	def, err := c.GetWorkflowDefinition(t.Context(), rows[0].ID)
	require.NoError(t, err)
	require.Equal(t, rows[0].ID, def.ID)
	require.Equal(t, "# Review\n", def.Source)
}

func TestOfflineDisplayLaunchFieldsToRun(t *testing.T) {
	t.Parallel()
	c := offlineDisplayClient(t,
		displayExchange{request: "GET /api/workspaces/team%20docs/workflows/demo/launch-fields", reply: `{"workflowId":"demo","fields":[{"key":"count","type":"number"}]}`},
		displayExchange{request: "POST /api/workspaces/team%20docs/runs", body: `{"workflowId":"demo","input":{"count":0}}`, reply: `{"runId":"r","status":"running"}`},
		displayExchange{request: "GET /v1/runs/r", reply: `{"runId":"r","status":"finished","summary":{"finished":3}}`},
	)
	dag, err := c.GetWorkflowDAG(t.Context(), "demo")
	require.NoError(t, err)
	require.Len(t, dag.Fields, 1)
	created, err := c.RunWorkflow(t.Context(), dag.WorkflowID, map[string]any{dag.Fields[0].Key: 0})
	require.NoError(t, err)
	require.Equal(t, RunStatusRunning, created.Status)
	final, err := c.GetRunSummary(t.Context(), created.RunID)
	require.NoError(t, err)
	require.True(t, final.Status.IsTerminal())
	require.Equal(t, 3, final.Summary["finished"])
}

func TestOfflineDisplayHeaderRefresh(t *testing.T) {
	t.Parallel()
	c := offlineDisplayClient(t,
		displayExchange{request: "GET /v1/runs?limit=50", reply: `[{"runId":"r","status":"waiting-approval"},{"runId":"s","status":"waiting-event"}]`},
		displayExchange{request: "GET /v1/runs?limit=50", reply: `[{"runId":"r","status":"finished"},{"runId":"s","status":"running"}]`},
	)
	before, err := c.ListRuns(t.Context(), RunFilter{Limit: -1})
	require.NoError(t, err)
	after, err := c.ListRuns(t.Context(), RunFilter{})
	require.NoError(t, err)
	require.Equal(t, RunStatusSummary{ActiveRuns: 2, PendingApprovals: 1}, SummariseRuns(before))
	require.Equal(t, RunStatusSummary{ActiveRuns: 1}, SummariseRuns(after))
}

func TestOfflineDisplayFailedRunDetail(t *testing.T) {
	t.Parallel()
	c := offlineDisplayClient(t,
		displayExchange{request: "GET /v1/runs?limit=1&status=failed", reply: `[{"runId":"daily build","status":"failed"}]`},
		displayExchange{request: "GET /v1/runs/daily%20build", reply: `{"runId":"daily build","errorJson":"{\"message\":\"output missing\"}"}`},
	)
	runs, err := c.ListRuns(t.Context(), RunFilter{Limit: 1, Status: "failed"})
	require.NoError(t, err)
	require.Len(t, runs, 1)
	detail, err := c.GetRunSummary(t.Context(), runs[0].RunID)
	require.NoError(t, err)
	require.Equal(t, "output missing", detail.ErrorReason())
}

func TestOfflineDisplayEventResumeToView(t *testing.T) {
	t.Parallel()
	c := offlineDisplayClient(t,
		displayExchange{request: "GET /v1/runs/r", reply: `{"runId":"r","status":"running"}`},
		displayExchange{request: "GET /v1/runs/r/events?afterSeq=7", reply: "id: 8\ndata: {\"type\":\"Progress\",\"runId\":\"r\"}\n\n"},
		displayExchange{request: "GET /v1/runs/r/events?afterSeq=8", reply: "id: 9\ndata: {\"type\":\"RunFinished\",\"runId\":\"r\"}\n\n"},
	)
	run, err := c.GetRunSummary(t.Context(), "r")
	require.NoError(t, err)
	ch := make(chan RunEvent, 2)
	cursor, err := c.consumeSSEStream(t.Context(), run.RunID, 7, ch)
	require.ErrorIs(t, err, errSSEStreamDone)
	cursor, err = c.consumeSSEStream(t.Context(), run.RunID, cursor, ch)
	require.ErrorIs(t, err, errSSEStreamDone)
	require.Equal(t, int64(9), cursor)
	close(ch)
	for i, name := range []string{"Progress", "RunFinished"} {
		msg, ok := WaitForRunEvent(run.RunID, ch, nil)().(RunEventMsg)
		require.True(t, ok)
		require.Equal(t, name, msg.Event.Type)
		require.Equal(t, i+8, msg.Event.Seq)
	}
	require.Equal(t, RunEventDoneMsg{RunID: "r"}, WaitForRunEvent(run.RunID, ch, nil)())
}

func TestOfflineDisplayTicketDraftEditAndRead(t *testing.T) {
	t.Parallel()
	c := offlineDisplayClient(t,
		displayExchange{request: "POST /ticket/create", body: `{"id":"notes"}`, reply: `{"ok":true,"data":{"id":"notes"}}`},
		displayExchange{request: "POST /ticket/update/notes", body: `{"content":"# Review\n"}`, reply: `{"ok":true,"data":{"id":"notes","content":"# Review\n"}}`},
		displayExchange{request: "GET /ticket/get/notes", reply: `{"ok":true,"data":{"id":"notes","content":"# Review\n"}}`},
	)
	draft, err := c.CreateTicket(t.Context(), CreateTicketInput{ID: "notes"})
	require.NoError(t, err)
	edited, err := c.UpdateTicket(t.Context(), draft.ID, UpdateTicketInput{Content: "# Review\n"})
	require.NoError(t, err)
	reloaded, err := c.GetTicket(t.Context(), edited.ID)
	require.NoError(t, err)
	require.Equal(t, edited, reloaded)
	require.Empty(t, draft.Content)
}

func TestOfflineDisplaySearchToFullTicket(t *testing.T) {
	t.Parallel()
	c := offlineDisplayClient(t,
		displayExchange{request: "GET /ticket/search?q=weekly", reply: `{"ok":true,"data":[{"id":"plan"}]}`},
		displayExchange{request: "GET /ticket/get/plan", reply: `{"ok":true,"data":{"id":"plan","content":"Weekly plan"}}`},
	)
	matches, err := c.SearchTickets(t.Context(), "weekly")
	require.NoError(t, err)
	require.Len(t, matches, 1)
	ticket, err := c.GetTicket(t.Context(), matches[0].ID)
	require.NoError(t, err)
	require.Equal(t, "Weekly plan", ticket.Content)
}

func TestOfflineDisplayPromptInputsToPreview(t *testing.T) {
	t.Parallel()
	c := offlineDisplayClient(t,
		displayExchange{request: "GET /prompt/list", reply: `{"ok":true,"data":[{"id":"title"}]}`},
		displayExchange{request: "GET /prompt/props/title", reply: `{"ok":true,"data":[{"name":"topic","type":"string","defaultValue":"Review"}]}`},
		displayExchange{request: "POST /prompt/render/title", body: `{"input":{"topic":"Review"}}`, reply: `{"ok":true,"data":{"result":"# Review"}}`},
	)
	prompts, err := c.ListPrompts(t.Context())
	require.NoError(t, err)
	require.Len(t, prompts, 1)
	props, err := c.DiscoverPromptProps(t.Context(), prompts[0].ID)
	require.NoError(t, err)
	require.Len(t, props, 1)
	require.NotNil(t, props[0].DefaultValue)
	text, err := c.PreviewPrompt(t.Context(), prompts[0].ID, map[string]any{props[0].Name: *props[0].DefaultValue})
	require.NoError(t, err)
	require.Equal(t, "# Review", text)
}

func TestOfflineDisplayTableToSchema(t *testing.T) {
	t.Parallel()
	c := offlineDisplayClient(t,
		displayExchange{request: "GET /sql/tables", reply: `{"ok":true,"data":[{"name":"jobs","rowCount":7}]}`},
		displayExchange{request: "GET /sql/schema/jobs", reply: `{"ok":true,"data":{"tableName":"jobs","columns":[{"name":"id","primaryKey":true}]}}`},
	)
	tables, err := c.ListTables(t.Context())
	require.NoError(t, err)
	require.Len(t, tables, 1)
	schema, err := c.GetTableSchema(t.Context(), tables[0].Name)
	require.NoError(t, err)
	require.Equal(t, tables[0].Name, schema.TableName)
	require.Equal(t, []Column{{Name: "id", PrimaryKey: true}}, schema.Columns)
}
