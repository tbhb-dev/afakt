// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies dependencies for afakt commands.
package factory

import (
	"context"
	"io"
	"log/slog"

	"go.tbhb.dev/afakt/internal/config"
)

// ServerRunner starts the configured server.
type ServerRunner func(context.Context, *slog.Logger, config.Config) error

// Factory holds dependencies for one invocation.
type Factory struct {
	Stdout, Stderr io.Writer
	LookupEnv      func(string) (string, bool)
	Version        string
	ServerRun      ServerRunner
}

// ServerPort is the default for both startup and readiness checks.
const ServerPort = 8080
