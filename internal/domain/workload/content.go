// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// The limits on the content that the server stores for workloads.
const (
	// MaxInputSize is the largest input of a workload.
	MaxInputSize = 8 << 20
	// MaxInputWrites is how many inputs the server stores at once.
	MaxInputWrites = 4
	// ContentWriteTime is how long a writer has to store one piece of content.
	ContentWriteTime = 5 * time.Minute
	// UnreferencedContentAge is how long after it became available content stays
	// that nothing refers to.
	UnreferencedContentAge = 24 * time.Hour
	// LeftoverAge is how old bytes without a record are before the server removes them.
	LeftoverAge = time.Hour
	// ContentSweepInterval separates two sweeps of the stored content.
	ContentSweepInterval = 5 * time.Minute
	// MaxOutputPartSize is the largest part of an output stream.
	MaxOutputPartSize = 128 << 10
	// MaxOutputStreamParts and MaxOutputStreamSize limit one output stream.
	MaxOutputStreamParts = 320
	MaxOutputStreamSize  = 8 << 20
	// MaxOutputStartSize limits both output streams of a start together.
	MaxOutputStartSize = 12 << 20
	// MaxOutputReadSize is the most output that one read returns.
	MaxOutputReadSize = 1 << 20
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
	// StartID and Stream say what an output counts for. An input has neither.
	StartID    string
	Stream     Stream
	Size       int64
	Digest     string
	CreatedAt  time.Time
	WriteUntil time.Time
}

// ContentRef names stored content.
type ContentRef struct {
	ID     string
	Size   int64
	Digest string
}

const digestPrefix = "sha256:"

// Digest returns the digest of data as the API writes it.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)

	return digestPrefix + hex.EncodeToString(sum[:])
}

// The errors of stored content. Each text is the code of the API's answer.
const (
	ErrContentTooLarge         Error = "content-too-large"
	ErrContentSize             Error = "content-size-mismatch"
	ErrContentDigest           Error = "content-digest-mismatch"
	ErrContentBusy             Error = "content-writes-busy"
	ErrContentStoreFull        Error = "content-store-full"
	ErrContentStoreUnavailable Error = "content-store-unavailable"
	ErrContentDamaged          Error = "content-damaged"
	// ErrContentNotAvailable means that nothing can refer to the content.
	ErrContentNotAvailable Error = "content-not-available"
)

// Stream is one of the two output streams of a start.
type Stream string

// A start writes standard output and standard error apart.
const (
	Stdout Stream = "stdout"
	Stderr Stream = "stderr"
)
