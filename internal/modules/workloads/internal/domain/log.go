// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"encoding/json/jsontext"
	"errors"
)

// LogKey identifies one run of one container of a workload instance.
type LogKey struct {
	InstanceID string
	Container  string
	Run        int64
}

// LogStatus is the metadata updated with a log segment or its End.
// Gaps is an array of validated Gap entries. An empty value means no gaps.
type LogStatus struct {
	State       string
	EndReason   string
	LeftRunning bool
	Gaps        jsontext.Value
}

// Log is the durable metadata for a container run. Bytes is the next position.
type Log struct {
	LogStatus

	Keep        string
	Bytes       int64
	StoredBytes int64
}

// LogSegment describes a confirmed object and its half-open position range.
type LogSegment struct {
	First       int64
	Next        int64
	OutputBytes int64
	StoredBytes int64
	ObjectName  string
	Digest      string
}

// ErrLogPosition means a write could not extend an open log at its durable position.
var ErrLogPosition = errors.New("log is absent, ended, or at a different position")
