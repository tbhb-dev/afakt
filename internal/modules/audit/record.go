// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package audit

// Action is what an audit entry records.
type Action string

// Entry is one entry of the audit log. It never holds a value. Fields that
// don't belong to the event are empty.
type Entry struct {
	Event    Action
	SecretID string
	Version  uint64
	Actor    string // Who asked for a change.

	// A grant.
	GrantID, Part, Purpose, LaunchID string
}
