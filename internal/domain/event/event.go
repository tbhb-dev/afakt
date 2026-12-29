// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package event holds the events that afakt sends.
package event

import "time"

// External says that a record outside afakt may have changed, and where to read it.
type External struct {
	ID             string    // The outside system's name and its ID for the delivery: "github:72d3162e-…".
	System         string    // "github", a part of the subject.
	Source         string    // "https://github.com".
	Time           time.Time // When the webhook arrived.
	Kind           string    // "pull".
	Record         string    // The number of the pull request.
	RepositoryID   string
	InstallationID string    // Empty for a webhook that didn't come through a GitHub App.
	Version        string    // The newest commit.
	ChangedAt      time.Time // Zero if the outside system doesn't say it.
}
