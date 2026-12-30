// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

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
	// MaxInputTransfers is how many inputs the server sends to workers at once.
	MaxInputTransfers = 4
	// InputTransferTime is how long one of those transfers may take.
	InputTransferTime = 5 * time.Minute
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

const digestPrefix = "sha256:"

// Digest returns the digest of data as the API writes it.
func Digest(data []byte) string {
	sum := sha256.Sum256(data)

	return digestPrefix + hex.EncodeToString(sum[:])
}
