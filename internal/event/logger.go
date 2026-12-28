package event

import (
	"log/slog"

	"github.com/posthog/posthog-go"
)

var _ posthog.Logger = logger{}

// SDK diagnostics can contain event bodies or provider responses. Retain severity only.
type logger struct{}

func (logger) Debugf(string, ...any) {
	slog.Debug("PostHog SDK debug")
}

func (logger) Logf(string, ...any) {
	slog.Info("PostHog SDK info")
}

func (logger) Warnf(string, ...any) {
	slog.Warn("PostHog SDK warning")
}

func (logger) Errorf(string, ...any) {
	slog.Error("PostHog SDK error")
}
