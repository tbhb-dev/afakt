// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

var (
	errLong          = errors.New("an answer or an event is too long")
	errAfterExit     = errors.New("data after the exit")
	errPartialReport = errors.New("incomplete connection report")
	errPartialQuery  = errors.New("incomplete name lookup")
	errShort         = errors.New("a name lookup is too short")
)

// exchange is one request with its answer, while its stream is open.
type exchange struct {
	session *Session
	body    io.ReadCloser
	cancel  context.CancelCauseFunc
	done    func()      // gives back the stream's place
	gaveUp  func() bool // reports that the stream's context has ended
	close   sync.Once
}

// Close resets the stream if it's still open.
func (x *exchange) Close() error {
	var err error

	x.close.Do(func() {
		if x.body != nil {
			err = x.body.Close()
		}

		x.cancel(context.Canceled)
		x.done()
	})

	if err != nil {
		return fmt.Errorf("close the answer: %w", quoted(err))
	}

	return nil
}

// read reads from the guest. If left isn't nil, the read may take that long at the most, and takes its time from it.
func (x *exchange) read(data []byte, left *time.Duration) (int, error) {
	if left == nil {
		count, err := x.body.Read(data)

		return count, x.failed(err)
	}

	start := time.Now()
	timer := time.AfterFunc(*left, func() { x.cancel(ErrSlow) })
	count, err := x.body.Read(data)

	// Once the timer has fired, the guest was too slow, whatever the read says.
	if !timer.Stop() {
		return count, ErrSlow
	}

	*left -= time.Since(start)

	return count, x.failed(err)
}

// isEnd reports the end of a body. A wrapped io.EOF isn't one.
func isEnd(err error) bool { return errors.Is(err, io.EOF) && errors.Unwrap(err) == nil }

// failed marks the error of a read. io.EOF stays as it is.
func (x *exchange) failed(err error) error {
	if err == nil || isEnd(err) {
		return err
	}

	ended := x.session.Err()
	if ended != nil {
		return ended
	}

	return quoted(err)
}

// violate ends the session over a guest that sent what it may not.
func (x *exchange) violate(cause error) error {
	err := violation(cause)
	x.session.end(err)

	return err
}

// readWhole reads a whole answer of at most limit bytes. Once its first byte has arrived, the rest has to follow
// within messageLimit. If prompt, the first byte has to as well.
func (x *exchange) readWhole(limit int, prompt bool) ([]byte, error) {
	var (
		data  bytes.Buffer
		chunk [4096]byte
		timed *time.Duration
	)

	left := messageLimit
	if prompt {
		timed = &left
	}

	for {
		count, err := x.read(chunk[:], timed)
		data.Write(chunk[:count])

		if data.Len() > limit {
			return nil, x.violate(errLong)
		}

		if count > 0 {
			timed = &left
		}

		if isEnd(err) {
			return data.Bytes(), nil
		}

		if err != nil {
			return nil, err
		}
	}
}

// waited is the body of a wait. The guest may be silent for as long as it takes, and then its answer is read, checked
// and held for the caller.
type waited struct {
	*exchange

	check func([]byte) error
	held  *bytes.Reader
	err   error
}

func (w *waited) Read(data []byte) (int, error) {
	if w.held == nil && w.err == nil {
		var whole []byte

		whole, w.err = w.whole()
		w.held = bytes.NewReader(whole)
	}

	if w.err != nil {
		return 0, w.err
	}

	count, err := w.held.Read(data)
	if err != nil {
		return count, io.EOF // A reader in memory has no other error.
	}

	return count, nil
}

func (w *waited) whole() ([]byte, error) {
	whole, err := w.readWhole(maxAnswer, false)
	if err != nil {
		return nil, err
	}

	err = w.check(whole)
	if err != nil {
		return nil, w.violate(err)
	}

	return whole, nil
}

// events is the body of a stream of lines: a task's output, or the reports of connections. It passes on only whole,
// checked lines. A task's output ends with io.EOF only after an exit, and fails with ErrOutputLost without one. The
// reports have no last line, and are endless.
type events struct {
	*exchange

	line   []byte        // what has arrived of the next line
	ready  []byte        // a checked line that the caller hasn't taken
	left   time.Duration // for the rest of the line, or for the end after the exit
	exited bool
	err    error

	take    func([]byte) (bool, error) // checks a line, and reports whether it's the last one
	endless bool
}

// isExit checks a line of a task's output.
func isExit(line []byte) (bool, error) {
	got, err := checkEvent(line)

	return got.exit, err
}

// isReport checks a line of the reports of connections, none of which is the last.
func isReport(line []byte) (bool, error) {
	_, err := checkReport(line)

	return false, err
}

func (e *events) Read(data []byte) (int, error) {
	for len(e.ready) == 0 && e.err == nil {
		if bytes.IndexByte(e.line, '\n') >= 0 {
			e.err = e.pass()
		} else {
			e.err = e.fill()
		}
	}

	if len(e.ready) == 0 {
		return 0, e.err
	}

	count := copy(data, e.ready)
	e.ready = e.ready[count:]

	return count, nil
}

// fill reads more of a line. A guest may be silent between lines, but not inside one, nor after the exit.
func (e *events) fill() error {
	var (
		chunk [4096]byte
		timed *time.Duration
	)

	started := len(e.line) > 0
	if started || e.exited {
		timed = &e.left
	}

	count, err := e.read(chunk[:], timed)
	if !started && !e.exited {
		e.left = messageLimit
	}

	e.line = append(e.line, chunk[:count]...)

	return e.filled(err)
}

// filled is what the read of more of a line, which failed with err or not, means for the stream.
func (e *events) filled(err error) error {
	whole := bytes.IndexByte(e.line, '\n') >= 0

	switch {
	case e.exited && len(e.line) > 0:
		return e.violate(errAfterExit)
	case whole:
		return nil // It gets taken, also if the stream has ended.
	case len(e.line) >= maxLine:
		return e.violate(errLong)
	case isEnd(err):
		return e.ended()
	default:
		return err
	}
}

// ended is what the end of the body means for the stream.
func (e *events) ended() error {
	switch {
	case e.exited, e.endless && len(e.line) == 0:
		return io.EOF
	case e.endless:
		return e.violate(errPartialReport)
	}

	return fmt.Errorf("%w: no exit event", ErrOutputLost)
}

// pass checks the first line of what has arrived, and makes it ready.
func (e *events) pass() error {
	length := bytes.IndexByte(e.line, '\n') + 1

	switch {
	case e.exited:
		return e.violate(errAfterExit)
	case length > maxLine:
		return e.violate(errLong)
	}

	last, err := e.take(e.line[:length])
	if err != nil {
		return e.violate(err)
	}

	e.ready = bytes.Clone(e.line[:length])
	e.line = e.line[:copy(e.line, e.line[length:])]
	e.left = messageLimit

	if last {
		e.exited, e.left = true, exitGrace
	}

	return nil
}

// raw is the body of what a program sends on a connection: bytes, for as long as the program likes.
type raw struct{ *exchange }

func (r *raw) Read(data []byte) (int, error) { return r.read(data, nil) }

// patchBody is the body of a diff: raw bytes. It gives at most one byte more than MaxPatch, by which its caller sees
// that the patch is over.
type patchBody struct {
	*exchange

	total int
}

func (p *patchBody) Read(data []byte) (int, error) {
	left := MaxPatch + 1 - p.total
	if left <= 0 {
		return 0, ErrPatchTooLarge
	}

	idle := patchIdle
	count, err := p.read(data[:min(len(data), left)], &idle)
	p.total += count

	return count, err
}

// silent is the body of a call that answers with nothing. Any byte breaks the protocol.
type silent struct{ *exchange }

func (s *silent) Read([]byte) (int, error) {
	var one [1]byte

	count, err := s.read(one[:], nil)
	if count > 0 {
		return 0, s.violate(errLong)
	}

	return 0, err
}

// frames is the body of the name lookups of the guest's programs: DNS messages, each after two bytes of its length. It
// passes on only whole messages of an allowed size.
type frames struct {
	*exchange

	ready []byte // of a whole message that the caller hasn't taken
}

func (f *frames) Read(data []byte) (int, error) {
	if len(f.ready) == 0 {
		whole, err := f.whole()
		if err != nil {
			return 0, err
		}

		f.ready = whole
	}

	count := copy(data, f.ready)
	f.ready = f.ready[count:]

	return count, nil
}

// whole reads the next message with its length. A guest may be silent between messages, but not inside one.
func (f *frames) whole() ([]byte, error) {
	var head [2]byte

	err := f.fill(head[:1], nil, true)
	if err != nil {
		return nil, err
	}

	left := messageLimit

	err = f.fill(head[1:], &left, false)
	if err != nil {
		return nil, err
	}

	size := int(binary.BigEndian.Uint16(head[:]))

	switch {
	case size < minQuery:
		return nil, f.violate(errShort)
	case size > maxQuery:
		return nil, f.violate(errLong)
	}

	whole := make([]byte, len(head)+size)
	copy(whole, head[:])

	return whole, f.fill(whole[len(head):], &left, false)
}

// fill reads all of data. At the start of a message, the end of the body is its ordinary end.
func (f *frames) fill(data []byte, left *time.Duration, start bool) error {
	for len(data) > 0 {
		count, err := f.read(data, left)
		data = data[count:]

		switch {
		case len(data) == 0:
			return nil
		case isEnd(err) && start && count == 0:
			return io.EOF
		case isEnd(err):
			return f.violate(errPartialQuery)
		case err != nil:
			return err
		}
	}

	return nil
}
