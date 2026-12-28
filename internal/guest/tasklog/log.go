// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package tasklog

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// Stream is the output of a command that a byte came from.
type Stream uint8

// The streams of a command. A command with a terminal writes only to Stdout.
const (
	Stdout Stream = 1
	Stderr Stream = 2
)

const (
	segmentSize = 8 << 20 // output in one file
	header      = 4
	lengthBits  = 24
	lengthMask  = 1<<lengthBits - 1
	private     = 0o600
)

var (
	// ErrClosed means that the log takes no more output, that it's removed, or
	// that the reader is detached.
	ErrClosed = errors.New("task log is closed")
	// ErrBeyondEnd means that a reader asked for output that isn't written yet.
	ErrBeyondEnd = errors.New("position is beyond the task log")
)

// segment is one of the two files.
type segment struct {
	file  *os.File
	start uint64 // position of its first byte of output
	size  uint64 // bytes of output in it
	end   int64  // bytes of the file in use
}

// Log is the output of one command. It's safe for concurrent use.
type Log struct {
	mu             sync.Mutex // guards everything below
	changed        *sync.Cond
	current, older segment
	readers        map[*Reader]struct{} // nil once the log is removed
	waiting        int                  // writes that wait for a reader
	end            error                // what follows the output of a closed log
}

// Create makes the log of the command called name in dir, a folder that exists.
// Only the user of this process can read the files. The error wraps os.ErrExist
// if there is such a log already.
func Create(dir, name string) (*Log, error) {
	if !filepath.IsLocal(name) || filepath.Base(name) != name {
		return nil, fmt.Errorf("task log name %q: %w", name, os.ErrInvalid)
	}

	var files [2]*os.File

	for index, suffix := range []string{".0", ".1"} {
		var err error

		path := filepath.Join(dir, name+suffix)

		//nolint:gosec // The name is one local file name.
		files[index], err = os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, private)
		if err != nil {
			if index > 0 {
				_ = os.Remove(files[0].Name())
				_ = files[0].Close()
			}

			return nil, fmt.Errorf("create task log: %w", err)
		}
	}

	log := &Log{
		mu:      sync.Mutex{},
		changed: nil,
		current: segment{files[0], 0, 0, 0},
		older:   segment{files[1], 0, 0, 0},
		readers: map[*Reader]struct{}{},
		waiting: 0,
		end:     nil,
	}
	log.changed = sync.NewCond(&log.mu)

	return log, nil
}

// Writer adds what's written to it to the log, as output of stream. A write
// waits while it would drop output that an attached reader hasn't read.
func (l *Log) Writer(stream Stream) io.Writer {
	return writer(func(data []byte) (int, error) { return l.write(stream, data) })
}

// Close ends the output. Readers still get what's left, and then io.EOF.
func (l *Log) Close() { l.finish(io.EOF) }

// Fail ends the output because some of it is lost. Readers still get what's
// left, and then err, or io.ErrUnexpectedEOF for io.EOF, which only Close gives.
// It has no effect on a log that has ended already.
func (l *Log) Fail(err error) {
	if err == io.EOF { //nolint:errorlint // A wrapped one stays as it is.
		err = io.ErrUnexpectedEOF
	}

	l.finish(err)
}

// Blocked reports whether a write waits for a reader.
func (l *Log) Blocked() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.waiting > 0
}

// Remove ends the log and deletes its files.
func (l *Log) Remove() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.end, l.readers = ErrClosed, nil
	l.changed.Broadcast()

	return errors.Join(
		l.current.file.Close(), os.Remove(l.current.file.Name()),
		l.older.file.Close(), os.Remove(l.older.file.Name()),
	)
}

func (l *Log) finish(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.end == nil {
		l.end = err
	}

	l.changed.Broadcast()
}

// written is the position that the next byte of output gets.
func (l *Log) written() uint64 { return l.current.start + l.current.size }

// unread reports whether an attached reader still needs the older file.
func (l *Log) unread() bool {
	for reader := range l.readers {
		if reader.position < l.older.start+l.older.size {
			return true
		}
	}

	return false
}

// add appends data, which fits, to the file as a record. After a failure, for
// example on a full disk, the segment still ends where it did.
func (s *segment) add(stream Stream, data []byte) error {
	//nolint:gosec // A record holds at most segmentSize bytes, which fit.
	record := binary.BigEndian.AppendUint32(nil, uint32(stream)<<lengthBits|uint32(len(data)))

	written, err := s.file.WriteAt(append(record, data...), s.end)
	if err != nil {
		return err //nolint:wrapcheck // The caller wraps it.
	}

	s.end += int64(written)
	s.size += uint64(len(data))

	return nil
}

type writer func([]byte) (int, error)

func (w writer) Write(data []byte) (int, error) { return w(data) }

func (l *Log) write(stream Stream, data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	done := 0

	for done < len(data) {
		var err error

		switch {
		case l.end != nil:
			return done, ErrClosed
		case l.current.size < segmentSize:
			part := data[done:]
			part = part[:min(uint64(len(part)), segmentSize-l.current.size)]

			err = l.current.add(stream, part)
			if err == nil {
				done += len(part)

				l.changed.Broadcast()
			}
		case l.unread():
			l.waiting++
			l.changed.Wait()
			l.waiting--
		default: // empty the older file, and make it the current one
			err = l.older.file.Truncate(0)
			if err == nil {
				l.older, l.current = l.current, segment{l.older.file, l.written(), 0, 0}
			}
		}

		if err != nil {
			return done, fmt.Errorf("add to task log: %w", err)
		}
	}

	return done, nil
}
