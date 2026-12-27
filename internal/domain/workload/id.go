// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"time"

	"go.tbhb.dev/afakt/internal/domain/typeid"
)

const (
	workloadPrefix  = "workload"
	workspacePrefix = "workspace"
)

// ErrID indicates an invalid ID or a mismatched prefix.
var ErrID = typeid.ErrID

// NewID creates a workload TypeID over a UUIDv7 of the supplied time and random bytes.
func NewID(now time.Time, random [10]byte) string {
	return typeid.New(workloadPrefix, now, random)
}

// NewWorkspaceID creates a workspace TypeID over a UUIDv7, as NewID does.
func NewWorkspaceID(now time.Time, random [10]byte) string {
	return typeid.New(workspacePrefix, now, random)
}

// ParseID accepts a workload TypeID or its unprefixed suffix.
func ParseID(value string) (string, error) {
	//nolint:wrapcheck // Preserve the shared ErrID sentinel.
	return typeid.Parse(workloadPrefix, value)
}

// ParseWorkspaceID accepts a workspace TypeID or its unprefixed suffix.
func ParseWorkspaceID(value string) (string, error) {
	//nolint:wrapcheck // Preserve the shared ErrID sentinel.
	return typeid.Parse(workspacePrefix, value)
}
