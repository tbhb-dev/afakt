// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package control

import (
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"sync"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

// requestID is the same each time, because a connection has only one request.
const requestID = "c_00000000000000000000000000"

var (
	// ErrNoReply is a supervisor that closed the connection without an answer.
	ErrNoReply = errors.New("the workload closed the connection without an answer: " +
		"it may be from another version of afakt")

	errTooLarge = errors.New("the command is too large")
	errMethod   = errors.New("unknown method")
	errAnswer   = errors.New("the workload's answer is invalid")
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
// *Error. The end of ctx closes conn. Once Call has returned, ctx has no effect
// on conn anymore.
func Call(ctx context.Context, conn net.Conn, method string, params, result any) error {
	request, err := encodeRequest(method, params)
	if err != nil {
		return err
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

	err := shared.WriteMessage(conn, request)
	if err == nil {
		answer, err = shared.ReadMessage(conn)
	}

	if errors.Is(err, shared.ErrMalformed) {
		return nil, fmt.Errorf("%w: %w", errAnswer, err)
	}

	if err != nil {
		return nil, ErrNoReply
	}

	return answer, nil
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
		return fmt.Errorf("%w: %q", errAnswer, err.Error())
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
