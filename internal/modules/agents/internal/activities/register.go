// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package activities has the activities of the workflows of agents.
package activities

import "go.temporal.io/sdk/worker"

// Register adds the module's activities to registry.
func Register(registry worker.Registry, launches Launches) {
	registry.RegisterActivity(launches.CreateAgentWorkload)
	registry.RegisterActivity(launches.FollowAgentLaunch)
}
