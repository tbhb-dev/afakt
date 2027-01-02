// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
)

const (
	hostLogFile   = "process.jsonl"
	hostLogLock   = "process-log.lock"
	hostLogWindow = 10 * time.Millisecond
	hostLogHeader = "{\"schemaVersion\":1,\"offset\":0,\"stdoutSize\":0,\"stderrSize\":0}\n"
)

var errHostLogUnmarked = errors.New("cannot create a process log before the start mark")

// HostLog owns the append-only log of one process. Submit pieces in receive
// order. At most one piece waits to be written, for up to hostLogWindow.
type HostLog struct {
	file     *os.File
	lock     *files.Lock
	mu       sync.Mutex
	timer    *time.Timer
	pending  domain.LogOutput
	offset   int64
	ended    bool
	writeErr error
}

// NewHostLog creates a log inside the supervisor's private directory. The
// caller supplies marked only after committing the process-start mark.
func NewHostLog(dir string, marked bool) (*HostLog, error) {
	if !marked {
		return nil, errHostLogUnmarked
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open process log directory: %w", err)
	}
	defer func() { _ = root.Close() }()

	// Keep a stable sibling lock for the entire lifetime of the writer.
	lockFile, err := root.OpenFile(hostLogLock, os.O_CREATE|os.O_RDONLY, outputMode)
	if err != nil {
		return nil, fmt.Errorf("create process log lock: %w", err)
	}

	err = lockFile.Close()
	if err != nil {
		return nil, fmt.Errorf("close process log lock: %w", err)
	}

	lock, err := files.TryLock(filepath.Join(dir, hostLogLock), files.Exclusive)
	if err != nil {
		return nil, fmt.Errorf("lock process log: %w", err)
	}

	flags := os.O_CREATE | os.O_EXCL | os.O_WRONLY | os.O_APPEND

	file, err := root.OpenFile(hostLogFile, flags, outputMode)
	if err != nil {
		return nil, fmt.Errorf("create process log: %w", errors.Join(err, lock.Unlock()))
	}

	err = errors.Join(appendHostLogLine(file, []byte(hostLogHeader)), files.SyncFolder(dir))
	if err != nil {
		err = errors.Join(err, file.Close(), lock.Unlock())

		return nil, fmt.Errorf("write process log header: %w", err)
	}

	log := new(HostLog)
	log.file, log.lock = file, lock

	return log, nil
}

// Output takes a bounded copy of a piece and stamps it with the host clock.
// Flush reports the durable offset, including any pieces accepted here.
func (log *HostLog) Output(stream domain.LogStream, data []byte) error {
	now := time.Now()

	log.mu.Lock()
	defer log.mu.Unlock()

	if log.ended || log.file == nil {
		return os.ErrClosed
	}

	piece := domain.LogOutput{Stream: stream, Time: now, Data: data}

	_, err := (domain.LogEntry{Offset: log.offset + int64(len(log.pending.Data)), Body: piece}).NextOffset()
	if err != nil {
		return err
	}

	pending := &log.pending
	if pending.Stream != stream || now.Sub(pending.Time) >= hostLogWindow ||
		len(pending.Data)+len(data) > domain.MaxLogOutputBytes {
		log.flush()
	}

	if log.writeErr != nil {
		return log.writeErr
	}

	if len(pending.Data) == 0 {
		pending.Stream, pending.Time = stream, now
		log.timer = time.AfterFunc(time.Until(now.Add(hostLogWindow)), log.flushDue)
	}

	pending.Data = append(pending.Data, data...)
	if len(pending.Data) == domain.MaxLogOutputBytes {
		log.flush()
	}

	return log.writeErr
}

// Flush writes pending output and returns the next durable process offset.
func (log *HostLog) Flush() (int64, error) {
	log.mu.Lock()
	defer log.mu.Unlock()

	log.flush()

	return log.offset, log.writeErr
}

// Gap records loss reported by the guest, in receive order.
func (log *HostLog) Gap(gap domain.LogGap) error {
	log.mu.Lock()
	defer log.mu.Unlock()

	if gap.Reason != domain.LogDropped && gap.Reason != domain.LogNotWritten {
		return domain.ErrInvalidLogEntry
	}

	log.flush()

	return log.append(gap)
}

// End seals the log. Exited requires the guest's final byte count to match
// the host's count. GuestLost ends it at the last known byte.
func (log *HostLog) End(end domain.LogEnd, size int64) error {
	log.mu.Lock()
	defer log.mu.Unlock()

	log.flush()

	if end.Reason != domain.LogGuestLost && (end.Reason != domain.LogExited || size != log.offset) {
		return domain.ErrInvalidLogEntry
	}

	return log.append(end)
}

// Close releases the files after flushing any pending output. An unfinished
// log stays open on disk for the worker to recover.
func (log *HostLog) Close() error {
	log.mu.Lock()
	defer log.mu.Unlock()

	if log.file == nil {
		return log.writeErr
	}

	log.flush()
	err := errors.Join(log.writeErr, log.file.Close(), log.lock.Unlock())
	log.file = nil

	return err
}

func (log *HostLog) flushDue() {
	log.mu.Lock()
	defer log.mu.Unlock()

	if len(log.pending.Data) > 0 && time.Since(log.pending.Time) >= hostLogWindow {
		log.flush()
	}
}

func (log *HostLog) flush() {
	if len(log.pending.Data) == 0 {
		return
	}

	log.timer.Stop()

	log.pending.Time = log.pending.Time.UTC()
	log.writeErr = log.append(log.pending)
	log.pending.Data = log.pending.Data[:0]
}

func (log *HostLog) append(body domain.LogEntryBody) error {
	if log.file == nil || log.ended {
		return os.ErrClosed
	}

	if log.writeErr != nil {
		return log.writeErr
	}

	entry := domain.LogEntry{Offset: log.offset, Body: body}

	next, err := entry.NextOffset()
	if err != nil {
		return err
	}

	line, err := domain.EncodeLogEntry(entry)
	if err != nil {
		return err
	}

	log.writeErr = appendHostLogLine(log.file, line)
	if log.writeErr == nil {
		log.offset = next
		_, log.ended = body.(domain.LogEnd)
	}

	return log.writeErr
}

func appendHostLogLine(file *os.File, line []byte) error {
	_, err := file.Write(line)

	return errors.Join(err, file.Sync())
}
