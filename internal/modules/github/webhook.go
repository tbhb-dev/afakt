// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package github

import "time"

// Webhook says that a record at GitHub may have changed, and where to read it. It has what
// afakt takes from a signed webhook.
type Webhook struct {
	ID           string    // "github:" and GitHub's ID for the delivery, such as "github:72d3162e-…".
	Time         time.Time // When the webhook arrived.
	Kind         string    // "pull".
	Record       string    // The number of the pull request.
	RepositoryID string
	Version      string    // The newest commit.
	ChangedAt    time.Time // Zero if GitHub doesn't say it.
}
