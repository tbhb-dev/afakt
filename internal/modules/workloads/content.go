// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"time"
)

// Content is one stored object and its record. Only its state ever changes.
type Content struct {
	ID, ProjectID string
	// ObjectName is the object's name in the object store, which is never used again.
	ObjectName string
	// ObjectNUID is the object store's own ID of the bytes, known once they're stored.
	ObjectNUID string
	// StartID and Stream say which start and stream the object belongs to.
	StartID    string
	Stream     Stream
	Size       int64
	Digest     string
	CreatedAt  time.Time
	WriteUntil time.Time
}

// Stream is one of the two output streams of a start.
type Stream string

// A start writes standard output and standard error apart.
const (
	Stdout Stream = "stdout"
	Stderr Stream = "stderr"
)
