// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

import (
	"time"
)

// ContentKind says what a piece of content is for.
type ContentKind string

// Content is what a workload reads or what it wrote.
const (
	InputContent  ContentKind = "input"
	OutputContent ContentKind = "output"
)

// Content is one stored object and its record. Only its state ever changes.
type Content struct {
	ID, ProjectID string
	// ObjectName is the object's name in the object store, which is never used again.
	ObjectName string
	// ObjectNUID is the object store's own ID of the bytes, known once they're stored.
	ObjectNUID string
	Kind       ContentKind
	// InstanceID and Stream say what an output counts for. An input has neither.
	InstanceID string
	Stream     Stream
	Size       int64
	Digest     string
	CreatedAt  time.Time
	WriteUntil time.Time
}

// InputRequest is a worker that asks for the input of an instance that it has
// claimed with this reservation, in its current run.
type InputRequest struct {
	InstanceID, WorkerID string
	Run, Reservation     int64
}

// Input is the whole input of an instance, checked against its digest.
type Input struct {
	Data   []byte
	Digest string
}

// ContentRef names stored content.
type ContentRef struct {
	ID     string
	Size   int64
	Digest string
}

// Stream is one of the two output streams of an instance.
type Stream string

// An instance writes standard output and standard error apart.
const (
	Stdout Stream = "stdout"
	Stderr Stream = "stderr"
)
