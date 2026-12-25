// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"io"
	"log/slog"
	"testing"

	"go.tbhb.dev/afakt/internal/config"
)

func TestRunRefusesNamedWorker(t *testing.T) {
	t.Parallel()

	var cfg config.Config

	cfg.WorkerName = "alpha"

	err := Run(t.Context(), slog.New(slog.NewJSONHandler(io.Discard, nil)), cfg)
	if err == nil {
		t.Fatal("expected named worker to be refused")
	}
}
