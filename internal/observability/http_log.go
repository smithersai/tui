package observability

import (
	"context"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// WithHTTPRouteIDs adds UUID correlation fields after ServeMux dispatch.
// Other path values stay available to the handler only.
func WithHTTPRouteIDs(ctx context.Context, r *http.Request) context.Context {
	span := trace.SpanFromContext(ctx)
	if id := r.PathValue("id"); isHTTPIdentifier(id) {
		span.SetAttributes(attribute.String("codeplane.workspace_id", id))
		ctx = WithWorkspaceID(ctx, id)
	}
	if id := r.PathValue("sid"); isHTTPIdentifier(id) {
		span.SetAttributes(attribute.String("codeplane.session_id", id))
		ctx = WithSessionID(ctx, id)
	}
	return ctx
}

// LogHTTPServer logs a controller diagnostic with the same correlation policy
// as HTTPServerMiddleware. Callers supply a fixed message and safe attributes.
func LogHTTPServer(r *http.Request, logger *slog.Logger, level slog.Level, msg string, attrs ...slog.Attr) {
	if logger == nil {
		return
	}
	ctx := r.Context()
	logCtx := httpLogContext(ctx, trace.SpanFromContext(ctx))
	if !logger.Enabled(logCtx, level) {
		return
	}
	logCtx = WithHTTPRouteIDs(logCtx, r)
	all := append(ContextAttrs(logCtx), slog.String("method", httpMethod(r.Method)), slog.String("route", httpRoute(r.Pattern)))
	logger.LogAttrs(logCtx, level, msg, append(all, attrs...)...)
}
