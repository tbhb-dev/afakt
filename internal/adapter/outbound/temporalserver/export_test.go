// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/domain/agent"
)

// StartOptions is what a launch starts its workflow with.
func StartOptions(launch agent.Launch) client.StartWorkflowOptions {
	return startOptions(launch)
}
