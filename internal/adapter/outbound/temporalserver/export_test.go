// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package temporalserver

import (
	"go.temporal.io/sdk/client"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

// StartOptions is what a launch starts its workflow with.
func StartOptions(launch workload.AgentLaunch) client.StartWorkflowOptions {
	return startOptions(launch)
}
