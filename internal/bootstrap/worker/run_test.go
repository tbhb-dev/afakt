// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker //nolint:testpackage // Check the private startup error.

import (
	"errors"
	"log/slog"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

func TestRunRefusesNamedWorker(t *testing.T) {
	t.Parallel()

	var cfg config.Config

	cfg.WorkerName = "alpha"

	err := Run(t.Context(), slog.New(slog.DiscardHandler), cfg)
	if !errors.Is(err, errNoAgentRunner) {
		t.Fatalf("named worker returned %v, want %v", err, errNoAgentRunner)
	}
}
