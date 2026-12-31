// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import (
	"context"

	"go.temporal.io/sdk/activity"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/app"
)

// Launches has the activities of one launch. Each is safe to repeat.
type Launches struct{ Runner app.Runner }

// CreateAgentWorkload gives a launch its workload.
func (l Launches) CreateAgentWorkload(ctx context.Context, launchID string) error {
	return l.Runner.Create(ctx, launchID)
}

// FollowAgentLaunch follows a launch's workload until the launch has its result. It
// sends heartbeats, so that another attempt goes on soon after the server ends.
func (l Launches) FollowAgentLaunch(ctx context.Context, launchID string) error {
	return l.Runner.Follow(ctx, launchID, func() {
		if activity.IsActivity(ctx) {
			activity.RecordHeartbeat(ctx)
		}
	})
}
