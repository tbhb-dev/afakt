// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"sync"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wire"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// requestID is the same each time, because a connection has only one request.
const requestID = "c_00000000000000000000000000"

var (
	// ErrNotSent is a call whose request never left this side, so the guest did nothing.
	ErrNotSent = errors.New("the request wasn't sent")
	// ErrNoReply is a supervisor that closed the connection without an answer.
	ErrNoReply = errors.New("the workload closed the connection without an answer")
	// ErrLost is a stream that ended without an exit status.
	ErrLost = errors.New("the connection to the guest was lost, " +
		"and the command may still be running")
	// ErrStatusLost is an exit status without a code, because the guest lost it.
	ErrStatusLost = errors.New("the workload lost the command's exit status, " +
		"and maybe some of its output: its system disk may be full, and the command may still be running")

	errTooLarge = errors.New("the command is too large")
	errMethod   = errors.New("unknown method")
	errFailed   = errors.New("the connection to the workload failed")
	errCut      = errors.New("the workload closed the connection in the middle of its answer")
	errAnswer   = errors.New("the workload's answer is invalid")
	errOutput   = errors.New("the command's output is invalid")
	errStatus   = errors.New("a status other than exit")
	errID       = errors.New("another request's id")
)

// results names the schema of each method's result.
//
//nolint:gochecknoglobals // a table that nothing changes
var results = map[string]string{
	"exec": "ExecResult", "attach": "AttachResult",
	"signal": "SignalResult", "health": "HealthResult",
}

// schemas resolves the guest's schemas once, when the first answer needs them.
//
//nolint:gochecknoglobals // a value that nothing changes
var schemas = sync.OnceValues(func() (*wirecheck.Checker, error) {
	return wirecheck.New(guestv1.Schemas)
})

// TunnelIDs fills the tunnel of exec and attach, which the schema requires. The
// supervisor puts its own IDs in their place.
func TunnelIDs() *guestv1.ExecTunnel {
	return &guestv1.ExecTunnel{
		Id: "t_00000000000000000000000000", InputId: "t_00000000000000000000000001", Offset: nil,
	}
}

// Call sends one request on conn, which has sent the key and CommandOp, and
// decodes the answer into result, which may be nil. An error in the answer is an
// *Error. Every other error except ErrNotSent leaves open whether the guest did
// what Call asked. The end of ctx closes conn, and a ctx that has ended sends
// nothing. Once Call has returned, ctx has no effect on conn anymore.
func Call(ctx context.Context, conn net.Conn, method string, params, result any) error {
	request, err := encodeRequest(method, params)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrNotSent, err)
	}

	err = ctx.Err()
	if err != nil {
		_ = conn.Close()

		return fmt.Errorf("%w: %w", ErrNotSent, err)
	}

	closed := make(chan struct{})
	stop := context.AfterFunc(ctx, func() { _ = conn.Close(); close(closed) })
	answer, err := exchange(conn, request)

	if !stop() {
		<-closed

		return fmt.Errorf("wait for the workload's answer: %w", ctx.Err())
	}

	if err != nil {
		return err
	}

	return decodeAnswer(answer, results[method], result)
}

// Stream has a command's input and output, after the answer to exec or attach.
// Write and CloseWrite have one caller at a time. Copy, Resize and Close can run
// beside them.
type Stream struct {
	conn net.Conn
	// writing is held for one frame. As a channel, it lets waiters in by turns, so
	// that a Resize doesn't wait for the rest of a long Write.
	writing chan struct{}
}

// NewStream returns the stream of the command that Call started or attached to
// on conn. Close closes conn.
func NewStream(conn net.Conn) *Stream {
	return &Stream{conn: conn, writing: make(chan struct{}, 1)}
}

// Write sends data as the command's input. It waits for a command that reads
// slowly, until Close.
func (s *Stream) Write(data []byte) (int, error) {
	written := 0

	for chunk := range slices.Chunk(data, shared.MaxPayload) {
		err := s.send(shared.Input, chunk)
		if err != nil {
			return written, err
		}

		written += len(chunk)
	}

	return written, nil
}

// CloseWrite ends the command's input. The output goes on.
func (s *Stream) CloseWrite() error {
	return s.send(shared.EndOfInput, []byte{byte(shared.Input)})
}

// Resize sends the new size of the command's terminal. It can go between the
// frames of a Write, but waits for a command that reads slowly, as that one does.
func (s *Stream) Resize(size guestv1.TtySize) error {
	body, err := json.Marshal(size)
	if err != nil {
		return fmt.Errorf("window size: %w", err)
	}

	return s.send(shared.WindowSize, body)
}

// Close closes the connection, which ends each call that waits. The command goes
// on.
func (s *Stream) Close() error {
	return s.conn.Close() //nolint:wrapcheck // The connection's own error says enough.
}

// Copy writes the output to out and stderr until the exit status, and returns
// that. Nobody else may read from s.
func (s *Stream) Copy(out, stderr io.Writer) (int, error) {
	for {
		frame, err := shared.ReadOutput(s.conn)

		switch {
		case errors.Is(err, shared.ErrMalformed):
			return 0, fmt.Errorf("%w: %w", errOutput, err)
		case endedHere(err):
			return 0, fmt.Errorf("%w: %w", ErrLost, err)
		case err != nil:
			return 0, ErrLost
		}

		dest := out

		switch frame.Channel { //nolint:exhaustive // ReadOutput refuses the others.
		case shared.Status:
			return exitCode(frame.Payload)
		case shared.ErrorOutput:
			dest = stderr
		}

		_, err = dest.Write(frame.Payload)
		if err != nil {
			return 0, fmt.Errorf("write the command's output: %w", err)
		}
	}
}

func (s *Stream) send(channel shared.Channel, payload []byte) error {
	s.writing <- struct{}{}

	defer func() { <-s.writing }()

	err := shared.WriteFrame(s.conn, shared.Frame{Channel: channel, Payload: payload})
	if err != nil {
		return fmt.Errorf("send to the command: %w", err)
	}

	return nil
}

func encodeRequest(method string, params any) ([]byte, error) {
	if results[method] == "" {
		return nil, fmt.Errorf("%w: %q", errMethod, method)
	}

	var request []byte

	body, err := json.Marshal(params)
	if err == nil {
		request, err = json.Marshal(guestv1.Request{
			Jsonrpc: guestv1.VersionN20, Id: requestID, Method: method, Params: body,
		})
	}

	if err != nil {
		return nil, fmt.Errorf("encode the request: %w", err)
	}

	if len(request) > shared.MaxMessage {
		return nil, fmt.Errorf(
			"%w: its request has %d bytes, and the limit is %d",
			errTooLarge, len(request), shared.MaxMessage,
		)
	}

	return request, nil
}

func exchange(conn net.Conn, request []byte) ([]byte, error) {
	var answer []byte

	received := new(bytes.Buffer)

	err := shared.WriteMessage(conn, request)
	if err == nil {
		answer, err = shared.ReadMessage(io.TeeReader(conn, received))
	}

	switch {
	case err == nil:
		return answer, nil
	case errors.Is(err, shared.ErrMalformed):
		return nil, fmt.Errorf("%w: %w", errAnswer, err)
	case endedHere(err):
		return nil, fmt.Errorf("%w: %w", errFailed, err)
	case received.Len() > 0:
		return nil, errCut
	default:
		return nil, ErrNoReply
	}
}

// endedHere reports whether a read or a write failed because of this side: its
// deadline, or its own Close. Any other failure is the end of the peer, because
// each system has its own errors for a reset.
func endedHere(err error) bool {
	return errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, net.ErrClosed) ||
		errors.Is(err, io.ErrClosedPipe)
}

// decodeAnswer checks an answer whose result has the schema definition. Nothing
// of it is in an error unquoted, because the guest can have written it.
func decodeAnswer(answer []byte, definition string, result any) error {
	checker, err := schemas()
	if err != nil {
		return fmt.Errorf("control schemas: %w", err)
	}

	var probe struct {
		Error jsontext.Value `json:"error"`
	}

	// An answer that doesn't parse fails the check below.
	_ = json.Unmarshal(answer, &probe)

	if probe.Error != nil {
		failed, err := wirecheck.Decode[guestv1.ErrorResponse](checker, "ErrorResponse", answer)
		if err == nil && failed.Id == requestID {
			return (*Error)(&failed.Error)
		}

		return fmt.Errorf("%w: %w", errAnswer, cmp.Or(err, errID))
	}

	body, err := checkResult(checker, answer, definition)
	if err != nil {
		return fmt.Errorf("%w: %w", errAnswer, err)
	}

	if result == nil {
		return nil
	}

	err = json.Unmarshal(body, result)
	if err != nil {
		return fmt.Errorf("%w: %s", errAnswer, wire.Quote(err.Error()))
	}

	return nil
}

func checkResult(
	checker *wirecheck.Checker, answer []byte, definition string,
) (jsontext.Value, error) {
	response, err := wirecheck.Decode[guestv1.ResultResponse](checker, "ResultResponse", answer)
	if err == nil && response.Id != requestID {
		err = errID
	}

	if err != nil {
		return nil, err
	}

	return wirecheck.Decode[jsontext.Value](checker, definition, response.Result)
}

func exitCode(payload []byte) (int, error) {
	checker, err := schemas()
	if err != nil {
		return 0, fmt.Errorf("control schemas: %w", err)
	}

	status, err := wirecheck.Decode[guestv1.ExecStatus](checker, "ExecStatus", payload)
	if err == nil {
		err = guestrules.ExecStatus(status)
	}

	// The output starts at its beginning, so none of it can be missing.
	if err == nil && status.Type != guestv1.ExecStatusTypeExit {
		err = errStatus
	}

	if err != nil {
		return 0, fmt.Errorf("%w: %w", errOutput, err)
	}

	if status.Code == nil {
		return 0, ErrStatusLost
	}

	return *status.Code, nil
}
