// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"errors"
	"math"
	"slices"
	"time"
)

// MaxLogOutputBytes is the largest decoded payload of one Output entry.
const MaxLogOutputBytes = 32 << 10

// LogStream names the stream that produced a piece of process output.
type LogStream string

// The two process output streams.
const (
	LogStdout LogStream = "Stdout"
	LogStderr LogStream = "Stderr"
)

func (s LogStream) valid() bool { return s == LogStdout || s == LogStderr }

// LogGapReason explains why a range of bytes is absent from a log.
type LogGapReason string

// Why a range of process output is absent.
const (
	LogDropped    LogGapReason = "Dropped"
	LogNotWritten LogGapReason = "NotWritten"
	LogRemoved    LogGapReason = "Removed"
	LogDeleted    LogGapReason = "Deleted"
	LogPassedOn   LogGapReason = "PassedOn"
)

// Lost reports whether the gap keeps a log from becoming Complete.
func (r LogGapReason) Lost() bool { return r == LogDropped || r == LogNotWritten }

// LogEndReason describes what produced the end of a log.
type LogEndReason string

// How a process log ended.
const (
	LogNotStarted     LogEndReason = "NotStarted"
	LogExited         LogEndReason = "Exited"
	LogGuestLost      LogEndReason = "GuestLost"
	LogSupervisorLost LogEndReason = "SupervisorLost"
	LogWorkerLost     LogEndReason = "WorkerLost"
)

// LogState describes whether a log can grow and whether all its bytes arrived.
type LogState string

// The states of a process log.
const (
	LogOpen       LogState = "Open"
	LogComplete   LogState = "Complete"
	LogIncomplete LogState = "Incomplete"
)

// LogEntry has exactly one body. Offset counts process bytes on both streams.
type LogEntry struct {
	Offset int64
	Body   LogEntryBody
}

// LogEntryBody is a LogOutput, LogGap, or LogEnd value.
type LogEntryBody interface{ logEntryBody() }

func (LogOutput) logEntryBody() {}
func (LogGap) logEntryBody()    {}

// LogOutput holds bytes from one stream and their arrival time on the host.
type LogOutput struct {
	Stream LogStream `json:"stream"`
	Time   time.Time `json:"time"`
	Data   []byte    `json:"data"`
}

// LogGap counts absent bytes on both streams. MidLine identifies the streams
// whose next byte continues a line.
type LogGap struct {
	Reason     LogGapReason `json:"reason"`
	Size       int64        `json:"size"`
	StderrSize int64        `json:"stderrSize"`
	MidLine    []LogStream  `json:"midLine"`
}

// LogEnd marks the known end of the process output.
type LogEnd struct {
	Reason      LogEndReason `json:"reason"`
	LeftRunning bool         `json:"leftRunning"`
}

// LogStateAfterEnd gives the state after accepting an End. lost records whether
// any preceding gap lost bytes before they reached their destination.
func (e LogEnd) LogStateAfterEnd(lost bool) LogState {
	if !lost && (e.Reason == LogExited || e.Reason == LogNotStarted) {
		return LogComplete
	}

	return LogIncomplete
}

func (LogEnd) logEntryBody() {}

// ErrInvalidLogEntry indicates a log entry with an invalid shape or value.
var ErrInvalidLogEntry = errors.New("invalid workload log entry")

// NextOffset validates the entry and gives the position directly after it.
// An End does not advance the position.
func (e LogEntry) NextOffset() (int64, error) {
	size, valid := e.logEntrySize()
	if !valid || e.Offset < 0 || e.Offset > math.MaxInt64-size {
		return 0, ErrInvalidLogEntry
	}

	return e.Offset + size, nil
}

func (e LogEntry) logEntrySize() (int64, bool) {
	switch body := e.Body.(type) {
	case LogOutput:
		size := len(body.Data)

		return int64(size), body.Stream.valid() && size > 0 && size <= MaxLogOutputBytes
	case LogGap:
		return body.Size, body.valid()
	case LogEnd:
		return 0, body.validAt(e.Offset)
	default:
		return 0, false
	}
}

func (g LogGap) valid() bool {
	if g.Size <= 0 || g.StderrSize < 0 || g.StderrSize > g.Size || !validMidLine(g.MidLine) {
		return false
	}

	switch g.Reason {
	case LogDropped, LogNotWritten, LogRemoved, LogDeleted:
		return true
	case LogPassedOn:
		return g.StderrSize == 0
	default:
		return false
	}
}

func validMidLine(streams []LogStream) bool {
	for i, stream := range streams {
		if !stream.valid() || slices.Contains(streams[:i], stream) {
			return false
		}
	}

	return true
}

func (e LogEnd) validAt(offset int64) bool {
	switch e.Reason {
	case LogNotStarted:
		return offset == 0 && !e.LeftRunning
	case LogExited, LogGuestLost, LogSupervisorLost, LogWorkerLost:
		return true
	default:
		return false
	}
}
