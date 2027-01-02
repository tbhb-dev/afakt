// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"context"
	"time"

	"go.tbhb.dev/afakt/internal/modules/faults"
	modelfaults "go.tbhb.dev/afakt/internal/modules/models/faults"
)

// Timeout returns what tells reporter that the server didn't answer a request.
func Timeout(reporter faults.Reporter) func(context.Context) {
	return func(ctx context.Context) {
		reporter.Report(ctx, faults.Report{
			Fault:     modelfaults.ServerHangs(),
			Subject:   "afakt server",
			State:     faults.Unresolved,
			Since:     time.Now(),
			Tries:     1,
			Source:    "llmlink.send",
			LastError: "no answer to the model request",
		})
	}
}
