// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package tasklog

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

// Reader reads a log from one position on. While it's attached, the log drops
// nothing that it hasn't read, so Close it when it stops reading.
type Reader struct {
	log    *Log
	missed uint64

	// The log's mu guards these.
	position uint64 // of the next byte to read
	record   int64  // where the record with that byte, or one before it, begins
	first    uint64 // position of that record's first byte
}

// Attach makes a reader that starts at position from. If that output is dropped
// already, it starts at the oldest that's left, and Missed says how much is gone.
func (l *Log) Attach(from uint64) (*Reader, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.readers == nil {
		return nil, ErrClosed
	}

	if from > l.written() {
		return nil, ErrBeyondEnd
	}

	start := max(from, l.older.start) // 0 until output is first dropped
	reader := &Reader{log: l, missed: start - from, position: start, record: 0, first: 0}
	l.readers[reader] = struct{}{}

	return reader, nil
}

// Missed is the number of bytes between the position that Attach was asked for
// and the one that it started at.
func (r *Reader) Missed() uint64 { return r.missed }

// Close detaches the reader. A Read that waits returns ErrClosed.
func (r *Reader) Close() {
	r.log.mu.Lock()
	defer r.log.mu.Unlock()

	delete(r.log.readers, r)
	r.log.changed.Broadcast()
}

// Read waits for output and reads the next of it into data, all from one stream.
// After the last output, it returns io.EOF, or the error that Fail got. If the
// log's file is too short, the error wraps io.ErrUnexpectedEOF.
func (r *Reader) Read(ctx context.Context, data []byte) (Stream, int, error) {
	log := r.log
	// Taking the lock makes sure that Read waits before this wakes it.
	defer context.AfterFunc(ctx, func() {
		log.mu.Lock()
		defer log.mu.Unlock()

		log.changed.Broadcast()
	})()

	log.mu.Lock()
	defer log.mu.Unlock()

	for {
		_, attached := log.readers[r]

		switch {
		case !attached:
			return 0, 0, ErrClosed
		case r.position < log.written():
			return r.next(data)
		case log.end != nil:
			return 0, 0, log.end
		case ctx.Err() != nil:
			return 0, 0, fmt.Errorf("wait for task log: %w", context.Cause(ctx))
		}

		log.changed.Wait()
	}
}

// next reads output that's there. The caller holds the log's mu.
func (r *Reader) next(data []byte) (Stream, int, error) {
	part := r.log.current
	if r.position < part.start {
		part = r.log.older
	}

	if r.first < part.start { // the last read was from the other file
		r.record, r.first = 0, part.start
	}

	for {
		var head [header]byte

		err := readAt(part.file, head[:], r.record)
		if err != nil {
			return 0, 0, fmt.Errorf("read output header: %w", err)
		}

		value := binary.BigEndian.Uint32(head[:])
		length := uint64(value & lengthMask)

		if r.position >= r.first+length {
			r.record += header + int64(value&lengthMask)
			r.first += length

			continue
		}

		skip := r.position - r.first
		count := int(min(uint64(len(data)), length-skip))

		//nolint:gosec // skip is inside one record.
		err = readAt(part.file, data[:count], r.record+header+int64(skip))
		if err != nil {
			return 0, 0, fmt.Errorf("read output: %w", err)
		}

		r.position += uint64(count)
		r.log.changed.Broadcast()

		return Stream(value >> lengthBits), count, nil
	}
}

// readAt fills data. All of it was written before, so the end of the file is no
// end of the output here.
func readAt(file *os.File, data []byte, position int64) error {
	_, err := file.ReadAt(data, position)
	if errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}

	return err //nolint:wrapcheck // The caller wraps it.
}
