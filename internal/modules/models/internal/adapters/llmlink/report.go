// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	modelfaults "go.tbhb.dev/afakt/internal/modules/models/faults"
)

func reportTimeout(ctx context.Context, log *slog.Logger) {
	faults.LogReporter{Log: log}.Report(ctx, faults.Report{
		Fault:     modelfaults.ServerHangs(),
		Subject:   "afakt server",
		State:     faults.Unresolved,
		Since:     time.Now(),
		Tries:     1,
		Source:    "llmlink.send",
		LastError: "",
	})
}
