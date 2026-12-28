# Observability

This document is the operating guide for Codeplane observability. It is written for
two audiences:

- Humans debugging production or staging issues.
- LLMs and contributors adding or changing instrumentation.

## Goals

Codeplane observability is designed to provide:

- End-to-end trace propagation across HTTP, SSE, async goroutines, and service
  boundaries.
- Low-cardinality metrics that stay safe for Prometheus and remote backends.
- Useful logs with request, trace, workspace, session, and component
  correlation.
- Safe debug endpoints and recent-span inspection without leaking secrets.

## What Exists Today

The main implementation lives in
[`internal/observability/observability.go`](../internal/observability/observability.go).

Key helpers:

- `Configure` / `Shutdown`: initialize and stop observability.
- `StartSpan`: create spans with the shared tracer.
- `WithRequestID`, `WithWorkspaceID`, `WithSessionID`, `WithTool`,
  `WithComponent`: attach correlation context.
- `ContextAttrs` and `LogAttrs`: emit logs with correlation IDs and trace IDs.
- `HTTPServerMiddleware`: extracts request context, starts server spans, and
  injects `X-Request-ID` and `X-Trace-ID`.
- `InstrumentedRoundTripper`: starts client spans and propagates headers.
- Redaction helpers:
  `RedactPayload`, `RedactHeaders`, `RedactURLString`.

## Human Workflow

Enable the local debug server in `codeplane.json`:

```json
{
  "$schema": "https://charm.land/codeplane.json",
  "options": {
    "observability": {
      "address": "127.0.0.1:9464",
      "trace_buffer_size": 1024,
      "trace_sample_ratio": 1
    }
  }
}
```

Keep the listener on loopback. The debug handlers share the metrics port.
Profiling, command-line arguments and process variables can contain private
information. Run a local scraper, or use an authenticated proxy restricted
to `/metrics` if collection must cross a network.

A bind error fails configuration immediately. Check the address and the
process already listening on that port. Port zero selects a free port and
the startup log reports the chosen address. When the CLI omits
`trace_sample_ratio` it uses 1. A value of 0 suppresses root traces.
Child spans follow their parent, including a sampled incoming trace. Metrics
are independent of trace sampling.

Useful endpoints

- `/metrics`: Prometheus metrics.
- `/debug/traces`: recent in-memory spans.
- `/debug/vars`: expvar state.
- `/debug/pprof/`: runtime profiling.
- `/debug/observability`: current config and safety state.

Recommended debugging order:

1. Check `/metrics` for elevated error, retry, backlog, or reconnect counters.
2. Inspect `/debug/traces` for the request, workspace, or session path.
3. Use `request_id` or `trace_id` from logs to correlate across layers.
4. Use `pprof` only after confirming the issue is resource- or latency-related.

## Prometheus and Grafana

Place [the recording rules](prometheus/codeplane.rules.yml) beside the
configuration of a local Prometheus instance. Add this job to the existing
scrape list and the filename to the rule list.

```yaml
rule_files:
  - codeplane.rules.yml
scrape_configs:
  - job_name: codeplane
    scrape_interval: 15s
    static_configs:
      - targets: ["127.0.0.1:9464"]
```

Validate the configuration before reloading Prometheus. From the repository
root, run the rule checks with `promtool`.

```sh
promtool check rules docs/prometheus/codeplane.rules.yml
promtool test rules docs/prometheus/codeplane.test.yml
curl -fsS http://127.0.0.1:9464/metrics | promtool check metrics
```

Import [the Codeplane dashboard](prometheus/codeplane.grafana.json) into
Grafana and select the Prometheus data source for this job. Generate a
few requests to the application server, then wait for at least two scrapes.
The debug listener and application listener use separate ports.

| Symptom | First checks |
| --- | --- |
| Empty panels | Check `up{job="codeplane"}`. A zero means the last scrape failed. An absent series calls for checking discovery, job name and the time range. Verify the rule group is loaded. |
| Rising error ratio | Filter by instance and registered route. The ratio counts 5xx responses. Compare request volume before interpreting a spike. Idle routes have no ratio. |
| High p95 | Inspect a slow trace for that route. Server latency includes the lifetime of a streaming handler. Client transport duration ends at the response headers. |
| Growing permission backlog | Compare active requests and pending requests across workspaces. Look for an unanswered prompt. Check that the backlog falls after a decision or cancellation. |
| Unexpected subscriber count | Check open sessions and event streams. Brokers sharing a name contribute to one process total. Closing one broker removes only its own subscriptions. |

The three five-minute rules group by job, instance and matched route.
Unmatched paths share `unmatched`. Client metrics use `loopback` or `other`
for the host. Unknown methods and components share `other`. Caller-provided
request IDs still propagate on the wire. Only UUIDs appear in HTTP
correlation fields. The server records the first committed response status,
including implicit 200 responses on write or flush.

## LLM And Contributor Rules

When adding instrumentation:

- Prefer `observability.StartSpan` over ad hoc tracing.
- Preserve the current architecture. Do not replace the shared middleware or
  transport stack.
- Propagate context across goroutines, retries, channels, and reconnection
  loops.
- Use `observability.LogAttrs` instead of raw `slog.*` when request or trace
  context exists.
- Use `WithComponent` on background paths so logs and spans stay attributable.
- Keep metrics low-cardinality.

Good metric labels:

- Result categories such as `ok`, `error`, `timeout`, `canceled`,
  `not_found`, `unauthorized`.
- Stable component names such as `workspace_events_client`, `db`, `codeplane`,
  `copilot_oauth`.
- Stable operation names such as `create`, `delete`, `query_row`, `commit`.

Bad metric labels:

- Request IDs, trace IDs, session IDs, workspace IDs, file paths, prompts,
  URLs with unbounded values, raw error strings, provider responses.

Trace attributes may include higher-cardinality identifiers when they are
needed for debugging, but metrics must not.

## Secret Safety

Never emit secrets into logs, traces, metrics, or debug endpoints.

Follow these rules:

- Prefer fixed operation names. Omit URLs, headers, request and response
  bodies, command text and working directories from transport and shell logs.
  Redaction helpers cannot identify every free-form secret.
- Use `RecordError` for spans and `ErrorType` for structured logs. Keep the
  original error for the caller. The category distinguishes cancellation,
  timeout, permission denial, missing data and other failures.
- Use `defer observability.EndSpan(span)` when panic propagation is possible.
  Direct SDK calls can serialize panic or error text before export. Use safe
  values for attributes and events added after span creation.
- Crash logs include the local stack trace. Treat them as private. Error
  reports use the Go type and call site with base filenames. They omit the
  raw exception message.
- Do not attach raw prompts, auth headers, tokens, cookies, API keys, or full
  request bodies as span attributes.
- Prefer event names and bounded status fields over raw payload dumps.

## Instrumentation Checklist

For any new async or network boundary:

1. Start from the incoming `context.Context`.
2. Attach missing correlation context with `WithRequestID`, `WithWorkspaceID`,
   `WithSessionID`, or `WithComponent` when appropriate.
3. Start a span for the lifecycle, not just the transport call.
4. Record retries with bounded reasons.
5. Record duration and final result.
6. Log failures with redacted, structured context.
7. Add a regression test for propagation, reconnect, retry, or redaction.

## Current High-Value Signals

The current metrics and spans cover:

- HTTP server and client requests.
- SQLite connect, migrate, queries, and transactions.
- Pubsub publish, delivery, drops, and subscriber counts.
- SSE connections, events, reconnects, and stream duration.
- Permission backlog, queue delay, request outcome, and lifecycle spans.
- Background job lifecycle and duration.
- Workspace create and delete lifecycle.
- App shutdown result and partial-failure logging.

Background jobs do not use an internal queue. They have a hard concurrency cap;
when the limit is hit the manager rejects the start request and records a
`rejected_limit` lifecycle result instead of queueing hidden work.

## Review Standard

Any observability change should be rejected if it:

- leaks secrets;
- adds high-cardinality metric labels;
- breaks trace propagation on retries or goroutines;
- adds noisy info-level logs on hot paths;
- introduces a second instrumentation path where the shared helper already
  exists.
