// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
)

var errBroken = errors.New("the patch broke off")

// opened is the body of a stream that's open, which its owner closes.
func opened(response *http.Response, err error) (io.ReadCloser, error) {
	if err != nil {
		return nil, err
	}

	return response.Body, nil
}

// Event is one event of a task's output. It's what the guest claims.
type Event struct {
	Type        TaskEventType
	Data        []byte // of stdout and stderr
	MissedBytes int    // of truncated
	Code        *int   // of exit, or nil if the guest says that it's lost
	Lost        bool
}

// Output reads a task's output. It has one caller at a time.
type Output struct {
	body  io.ReadCloser
	lines *bufio.Reader
}

// Output streams a task's output from offset on, and then its exit.
func (s *Session) Output(ctx context.Context, taskID string, offset int64) (*Output, error) {
	body, err := opened(s.calls.TaskOutput(ctx, taskID, &TaskOutputParams{Offset: &offset}))
	if err != nil {
		return nil, fmt.Errorf("output: %w", err)
	}

	return &Output{body: body, lines: bufio.NewReaderSize(body, maxLine)}, nil
}

// Next returns the next event, and io.EOF after the exit. Any other error means that output is lost, and says nothing
// about the exit code.
func (o *Output) Next() (Event, error) {
	line, err := o.lines.ReadSlice('\n') // The transport passes on only whole, checked lines.
	if isEnd(err) {
		return Event{}, io.EOF
	}

	if err != nil {
		return Event{}, fmt.Errorf("output: %w", err)
	}

	got, err := checkEvent(line)
	if err != nil {
		return Event{}, violation(err)
	}

	return got.Event, nil
}

// Close detaches, which does nothing to the task.
func (o *Output) Close() error { return o.body.Close() }

// Input writes to a task's input. Its methods are safe for concurrent use.
type Input struct {
	session *Session
	id      string
	cancel  context.CancelFunc
	pipe    *io.PipeWriter
	answer  io.ReadCloser
	closed  sync.Once
}

// Input opens a stream to a task's input. Close detaches and leaves the input open, and CloseWrite ends it. The
// stream ends with ctx too.
func (s *Session) Input(ctx context.Context, taskID string) (*Input, error) {
	ctx, cancel := context.WithCancel(ctx)
	body, pipe := io.Pipe()

	answer, err := opened(s.calls.TaskInputWithBody(ctx, taskID, "application/octet-stream", body))
	if err != nil {
		cancel()

		return nil, fmt.Errorf("input: %w", err)
	}

	made := new(Input)
	made.session, made.id, made.cancel, made.pipe, made.answer = s, taskID, cancel, pipe, answer

	return made, nil
}

// Write passes on input, and waits for a task that reads slowly. It fails once the guest has ended the stream, as it
// does when the task ends.
func (i *Input) Write(data []byte) (int, error) {
	count, err := i.pipe.Write(data)
	if err != nil {
		return count, fmt.Errorf("input: %w", err)
	}

	return count, nil
}

// CloseWrite waits for the guest to take what was written, and then ends the task's input. ctx bounds the call that
// ends it.
func (i *Input) CloseWrite(ctx context.Context) error {
	defer func() { _ = i.Close() }()

	_ = i.pipe.Close() // A pipe's writer closes without an error.

	_, err := io.Copy(io.Discard, i.answer)
	if err != nil {
		return fmt.Errorf("input: %w", err)
	}

	_, err = i.session.calls.EndTaskInputWithResponse(ctx, i.id)
	if err != nil {
		return fmt.Errorf("end the input: %w", err)
	}

	return nil
}

// Close detaches, which leaves the task's input open. It ends a Write that waits.
func (i *Input) Close() error {
	var err error

	i.closed.Do(func() {
		i.cancel()
		_ = i.pipe.CloseWithError(context.Canceled) // A pipe's writer closes without an error.
		err = i.answer.Close()
	})

	if err != nil {
		return fmt.Errorf("detach: %w", err)
	}

	return nil
}

// Patch asks for a patch from the commit From to the workspace. Out has the guest's whole patch only if Diff returns
// nil. After any error, what it has is no patch, and the caller discards it.
type Patch struct {
	ID, From string
	Out      io.Writer
	Limit    int // The most bytes to take, at most MaxPatch.
}

// Diff streams a patch of the workspace, and checks that it's whole: the size and the digest that the guest names
// for it have to be those of what arrived.
func (s *Session) Diff(ctx context.Context, patch Patch) (TransferStatus, error) {
	var none TransferStatus

	response, err := s.calls.Diff(ctx, Diff{Id: patch.ID, From: patch.From})
	if err != nil {
		return none, fmt.Errorf("diff: %w", err)
	}

	defer func() { _ = response.Body.Close() }()

	sum := sha256.New()

	count, err := receive(io.MultiWriter(patch.Out, sum), response.Body, min(patch.Limit, MaxPatch))
	if err != nil && !errors.Is(err, errBroken) {
		return none, err
	}

	// The status also says why a patch broke off.
	answer, failed := s.calls.TransferStatusWithResponse(ctx, patch.ID)

	switch {
	case err != nil:
		return none, fmt.Errorf("%w: %w", ErrPatch, errors.Join(err, failed))
	case failed != nil:
		return none, fmt.Errorf("%w: %w", ErrPatch, failed)
	case answer == nil || answer.JSON200 == nil:
		return none, fmt.Errorf("%w: no status", ErrPatch)
	}

	status := *answer.JSON200
	if int64(status.Bytes) != count || status.Sha256 != hex.EncodeToString(sum.Sum(nil)) {
		return none, fmt.Errorf(
			"%w: got %d bytes, not the %d that the guest names",
			ErrPatch,
			count,
			status.Bytes,
		)
	}

	return status, nil
}

// receive copies at most limit bytes of a patch to out. A patch that broke off is errBroken.
func receive(out io.Writer, patch io.Reader, limit int) (int64, error) {
	count, err := io.Copy(out, io.LimitReader(patch, int64(limit)))
	if err != nil {
		return count, fmt.Errorf("%w: %w", errBroken, err)
	}

	// One byte more than the limit, which out doesn't get.
	var one [1]byte

	over, _ := io.ReadFull(patch, one[:]) // The count says all that's needed.
	if over > 0 {
		return count, fmt.Errorf("%w: over its limit of %d bytes", ErrPatch, limit)
	}

	return count, nil
}
