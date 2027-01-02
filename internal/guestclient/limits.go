// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import "time"

// Every limit on what a guest sends is here. The transport applies them, so that no caller can leave one out. A trial
// with a hostile guest measures which of Go's HTTP/2 settings hold, and its numbers replace these.

// The most time from a request to the headers of its answer, by operation. The guest's own limit is shorter, so that
// it can say that its time ran out.
const (
	// helloLimit is for the guest's first answer, after the handshake.
	helloLimit = 2 * time.Second
	// quickLimit is for health and the clock.
	quickLimit = 2 * time.Second
	// briefLimit is for what only reaches a running task: a signal, a size, the end of input and a cancel.
	briefLimit = 6 * time.Second
	// startLimit is for a start, a command, and the headers of a stream or of a wait.
	startLimit = time.Minute
	// createLimit is long, so that the call waits for a paused guest.
	createLimit = time.Hour
	// hydrateLimit is a clone of 10 minutes, which the guest ends, and a moment for its answer.
	hydrateLimit = 11 * time.Minute
	// shutdownLimit is the save of 10 s and the longest grace period of 60 s.
	shutdownLimit = 71 * time.Second
	// handshakeLimit bounds the TLS handshake.
	handshakeLimit = 4 * time.Second
)

// Time without progress. It counts only the time in which the host waits for the guest, not the time in which its own
// caller doesn't read.
const (
	// messageLimit is how long the guest may take over one message that it has started: an answer, or an event.
	// Between events, and before the body of a wait, a guest may be silent for as long as it takes, because a
	// command may print nothing for hours.
	messageLimit = 10 * time.Second
	// patchIdle is the longest pause in a patch.
	patchIdle = 30 * time.Second
	// patchLimit is the longest that a whole patch may take, with the diff before its first byte.
	patchLimit = time.Minute
	// exitGrace is how long a stream of output may stay open after its exit event.
	exitGrace = time.Second
)

// Sizes.
const (
	// maxHeaderBytes is the most bytes of the headers of an answer.
	maxHeaderBytes = 32 << 10
	// maxAnswer is the most bytes of an answer with JSON, also of an error.
	maxAnswer = 64 << 10
	// maxLine is the most bytes of one event of a task's output, with its newline.
	maxLine = 64 << 10
	// maxPiece is the most bytes of output in one event.
	maxPiece = 32 << 10
	// MaxPatch is the most bytes of a patch.
	MaxPatch = 8 << 20
	// maxText is the most bytes of the guest's words in an error.
	maxText = 256
)

// HTTP/2.
const (
	// maxStreams is the most calls and streams of tasks that are open at once on a connection. The guest decides
	// nothing here.
	maxStreams = 144
	// maxConnections is the most connections of the guest's programs that have their streams open at once. Each has
	// two.
	maxConnections = 64
	// minQuery is the fixed part of a DNS message, and maxQuery the most bytes of one that a program looks a name
	// up with.
	minQuery = 12
	maxQuery = 4096
	// maxHostName is the most bytes of a name that a program connects to.
	maxHostName = 253
	// maxFrameBytes is the largest frame that the host asks for.
	maxFrameBytes = 16 << 10
	// What the guest can send ahead on one stream, and on all of them together.
	streamWindow     = 64 << 10
	connectionWindow = (maxStreams + 2*maxConnections + 1) * streamWindow
)
