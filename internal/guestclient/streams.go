// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sync"
)

var (
	errBroken = errors.New("the patch broke off")
	errAnswer = errors.New("the answer to a name lookup is over the 65535 bytes of a DNS message")
)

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

// Upload writes the body of a request as it goes. Its methods are safe for concurrent use.
type Upload struct {
	cancel context.CancelFunc
	pipe   *io.PipeWriter
	answer io.ReadCloser
	stop   func() bool // ends the watch of the context
	closed sync.Once
}

// upload starts a request whose body is what the returned Upload gets. The end of ctx ends it too.
func upload(
	ctx context.Context, send func(context.Context, io.Reader) (*http.Response, error),
) (*Upload, error) {
	within, cancel := context.WithCancel(ctx)
	body, pipe := io.Pipe()

	// A canceled context alone leaves a request open whose body is quiet, so the body has to close.
	stop := context.AfterFunc(ctx, func() { _ = pipe.CloseWithError(context.Canceled) })

	answer, err := opened(send(within, body))
	if err != nil {
		stop()
		cancel()

		return nil, err
	}

	made := new(Upload)
	made.cancel, made.pipe, made.answer, made.stop = cancel, pipe, answer, stop

	return made, nil
}

// Write passes on the body, and waits for a guest that reads slowly. It fails once the guest has ended the stream.
func (u *Upload) Write(data []byte) (int, error) {
	count, err := u.pipe.Write(data)
	if err != nil {
		return count, fmt.Errorf("upload: %w", err)
	}

	return count, nil
}

// CloseWrite ends the body, and waits for the guest to take all of it. The end of the Upload's context ends the wait.
func (u *Upload) CloseWrite() error {
	defer func() { _ = u.Close() }()

	_ = u.pipe.Close() // A pipe's writer closes without an error.

	_, err := io.Copy(io.Discard, u.answer)
	if err != nil {
		return fmt.Errorf("upload: %w", err)
	}

	return nil
}

// Close gives the stream up, and ends a Write that waits. The guest sees a reset, not the end of the body.
func (u *Upload) Close() error {
	var err error

	u.closed.Do(func() {
		u.stop()
		_ = u.pipe.CloseWithError(context.Canceled) // A pipe's writer closes without an error.
		u.cancel()
		err = u.answer.Close()
	})

	if err != nil {
		return fmt.Errorf("detach: %w", err)
	}

	return nil
}

// Input writes to a task's input. Its methods are safe for concurrent use. Close detaches, which leaves the task's
// input open.
type Input struct {
	*Upload

	session *Session
	id      string
}

// Input opens a stream to a task's input. CloseWrite ends the input. The stream ends with ctx too.
func (s *Session) Input(ctx context.Context, taskID string) (*Input, error) {
	made, err := upload(ctx, func(ctx context.Context, body io.Reader) (*http.Response, error) {
		return s.calls.TaskInputWithBody(ctx, taskID, "application/octet-stream", body)
	})
	if err != nil {
		return nil, fmt.Errorf("input: %w", err)
	}

	return &Input{Upload: made, session: s, id: taskID}, nil
}

// CloseWrite waits for the guest to take what was written, and then ends the task's input. ctx bounds the call that
// ends it.
func (i *Input) CloseWrite(ctx context.Context) error {
	err := i.Upload.CloseWrite()
	if err != nil {
		return err
	}

	_, err = i.session.calls.EndTaskInputWithResponse(ctx, i.id)
	if err != nil {
		return fmt.Errorf("end the input: %w", err)
	}

	return nil
}

// Reports reads the guest's reports of the connections of its programs. It has one caller at a time.
type Reports struct {
	body  io.ReadCloser
	lines *bufio.Reader
}

// Connections streams a report of each connection that a program makes, for as long as the session lasts. It's apart
// from every other stream, and the host opens the streams of each connection that it reports, or closes it with
// CloseConnectionWithResponse.
func (s *Session) Connections(ctx context.Context) (*Reports, error) {
	body, err := opened(s.calls.Connections(ctx))
	if err != nil {
		return nil, fmt.Errorf("connections: %w", err)
	}

	return &Reports{body: body, lines: bufio.NewReaderSize(body, maxLine)}, nil
}

// Next returns the next report, which is what the guest claims. It returns io.EOF once the guest has ended the
// stream.
func (r *Reports) Next() (Connection, error) {
	var none Connection

	line, err := r.lines.ReadSlice('\n') // The transport passes on only whole, checked lines.
	if isEnd(err) {
		return none, io.EOF
	}

	if err != nil {
		return none, fmt.Errorf("connections: %w", err)
	}

	got, err := checkReport(line)
	if err != nil {
		return none, violation(err)
	}

	return got, nil
}

// Close ends the reports.
func (r *Reports) Close() error { return r.body.Close() }

// ConnectionOutput streams what the program of a connection sends. It ends with io.EOF once the program has ended its
// sending side, and with another error if the connection broke. Close ends it.
func (s *Session) ConnectionOutput(
	ctx context.Context,
	connectionID string,
) (io.ReadCloser, error) {
	body, err := opened(s.calls.ConnectionOutput(ctx, connectionID))
	if err != nil {
		return nil, fmt.Errorf("connection output: %w", err)
	}

	return body, nil
}

// ConnectionInput opens the stream of what the program of a connection receives. CloseWrite ends that direction, and
// Close breaks the connection. The stream ends with ctx too.
func (s *Session) ConnectionInput(ctx context.Context, connectionID string) (*Upload, error) {
	made, err := upload(ctx, func(ctx context.Context, body io.Reader) (*http.Response, error) {
		return s.calls.ConnectionInputWithBody(ctx, connectionID, "application/octet-stream", body)
	})
	if err != nil {
		return nil, fmt.Errorf("connection input: %w", err)
	}

	return made, nil
}

// Lookups is the stream of the name lookups of the guest's programs.
type Lookups struct{ upload *Upload }

// Lookups opens the one stream of the programs' name lookups, which lasts as long as the session, ctx, and until Close.
func (s *Session) Lookups(ctx context.Context) (*Lookups, error) {
	made, err := upload(ctx, func(ctx context.Context, body io.Reader) (*http.Response, error) {
		return s.calls.LookupsWithBody(ctx, "application/octet-stream", body)
	})
	if err != nil {
		return nil, fmt.Errorf("lookups: %w", err)
	}

	return &Lookups{upload: made}, nil
}

// Next returns the next query, which is what the guest claims: a whole DNS message of at most 4096 bytes. It has one
// caller at a time, and returns io.EOF once the guest has ended the stream.
func (l *Lookups) Next() ([]byte, error) {
	var head [2]byte

	// The transport passes on only whole messages of an allowed size.
	_, err := io.ReadFull(l.upload.answer, head[:])
	if isEnd(err) {
		return nil, io.EOF
	}

	if err != nil {
		return nil, fmt.Errorf("lookups: %w", err)
	}

	query := make([]byte, binary.BigEndian.Uint16(head[:]))

	_, err = io.ReadFull(l.upload.answer, query)
	if err != nil {
		return nil, fmt.Errorf("lookups: %w", err)
	}

	return query, nil
}

// Answer passes the answer to a query to the guest. Its methods are safe for concurrent use.
func (l *Lookups) Answer(answer []byte) error {
	if len(answer) > math.MaxUint16 {
		return errAnswer
	}

	size := uint16(len(answer)) //nolint:gosec // Checked above.
	framed := binary.BigEndian.AppendUint16(nil, size)

	_, err := l.upload.Write(append(framed, answer...))

	return err
}

// Close gives the stream up.
func (l *Lookups) Close() error { return l.upload.Close() }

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
