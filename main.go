// Package main is the entry point for the Codeplane CLI.
//
//	@title			Codeplane API
//	@version		1.0
//	@description	Codeplane is a terminal-based AI coding assistant. This API is served over a Unix socket (or Windows named pipe) and provides programmatic access to workspaces, sessions, agents, LSP, MCP, and more.
//	@contact.name	Charm
//	@contact.url	https://charm.sh
//	@license.name	MIT
//	@license.url	https://github.com/charmbracelet/crush/blob/main/LICENSE
//	@BasePath		/v1
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	_ "net/http/pprof"
	"os"

	"github.com/charmbracelet/crush/internal/cmd"
	_ "github.com/joho/godotenv/autoload"
)

func main() {
	startPprof("localhost:6060")
	cmd.Execute()
}

func startPprof(addr string) *http.Server {
	if os.Getenv("CODEPLANE_PROFILE") == "" {
		return nil
	}

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if err != nil {
		slog.Error("Failed to listen for pprof", "error", err)
		return nil
	}
	server := &http.Server{Addr: listener.Addr().String()}
	go func() {
		slog.Info("Serving pprof", "addr", server.Addr)
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("Failed to serve pprof", "error", err)
		}
	}()
	return server
}
