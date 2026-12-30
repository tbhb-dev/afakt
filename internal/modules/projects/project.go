// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package projects

import "time"

// Project is the container for everything that belongs together.
type Project struct {
	ID        string
	Name      string
	Revision  uint64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// DefaultID is the ID of the default project, which every database has.
const DefaultID = "project_01kc000000e008000000000001"
