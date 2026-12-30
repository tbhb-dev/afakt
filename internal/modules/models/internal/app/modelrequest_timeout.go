// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	modelfaults "go.tbhb.dev/afakt/internal/modules/models/faults"
)

// Timeout returns what the forwarder calls when the provider sends no head within the
// time limit. It reports the fault to reporter, with the time that now gives then.
func Timeout(reporter faults.Reporter, now func() time.Time) func(context.Context) {
	return func(ctx context.Context) {
		reporter.Report(ctx, faults.Report{
			Fault:     modelfaults.ProviderUnreachable(),
			Subject:   "model provider",
			State:     faults.Unresolved,
			Since:     now(),
			Tries:     1,
			Source:    "llmgateway.forward",
			LastError: "no response head within the time limit",
		})
	}
}
