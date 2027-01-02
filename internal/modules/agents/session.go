// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents

import "time"

// Errors of the ACP session store.
const (
	// ErrSessionNotFound means that no ACP session matches the ID in the project.
	ErrSessionNotFound Error = "no such agent session"
	// ErrSessionOwned means that another server holds a valid lease on the session.
	ErrSessionOwned Error = "another server holds the session lease"
	// ErrStaleOwner means that the caller's owner epoch no longer owns the session.
	ErrStaleOwner Error = "the session owner epoch is stale"
)

// SessionTranscript holds the recorded transcript sizes and last stream sequences of a session.
type SessionTranscript struct {
	ControlSizeBytes, OutputSizeBytes, ControlLastSeq, OutputLastSeq int64
}

// Session is what the server keeps of one ACP session.
type Session struct {
	SessionID, ProjectID string
	// ACPSessionID and OwnerID are empty until set by the session owner.
	//exhaustruct:optional
	ACPSessionID, OwnerID string
	//exhaustruct:optional
	OwnerEpoch int64
	//exhaustruct:optional
	OwnerLeaseUntil time.Time
	//exhaustruct:optional
	Transcript SessionTranscript
	CreatedAt  time.Time
}
