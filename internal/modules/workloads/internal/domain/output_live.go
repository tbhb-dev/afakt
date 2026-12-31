// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "time"

// A running command's output goes in parts that don't fill MaxOutputPartSize. A
// stream takes MaxOutputStreamParts, so those parts leave room for every full one
// and for the last one.
const (
	maxLiveShortParts = MaxOutputStreamParts - MaxOutputStreamSize/MaxOutputPartSize - 1
	// The wait between short parts starts at one second and doubles after each of
	// this many, so that a command that prints all the time stays readable for hours.
	shortPartsForEachWait = 32
)

// ShortOutputPartDue says whether output that doesn't fill a part goes now, while
// its command runs. sent counts the stream's short parts so far, and waited is the
// time since its last one. After the last short part, only full ones go until the
// command has ended.
func ShortOutputPartDue(sent int, waited time.Duration) bool {
	return sent < maxLiveShortParts && waited >= time.Second<<(sent/shortPartsForEachWait)
}
