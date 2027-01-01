// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
)

// The guest writes the text in the workload proxy's messages, so the supervisor takes only what's in the set, within
// its limits. Anything else ends the instance. The errors have no part of what came.
var (
	errProxy     = errors.New("the workload proxy broke its API")
	errOversized = fmt.Errorf("%w: a message is over the size limit", errProxy)
	errCut       = fmt.Errorf("%w: a message is cut off", errProxy)
	errUnknown   = fmt.Errorf("%w: a message that isn't one of its messages", errProxy)
)

// inbox has the proxy's messages, in their order.
type inbox struct {
	messages chan workloads.ProxyMessage
	err      error // Why no more come. Read it after messages has closed.
	// connect and refused are the messages about the link to the server. They don't wait behind the others, and each
	// holds one at most, however often the proxy says it.
	connect, refused chan struct{}
}

// read passes on each message of body until it ends, breaks a limit, or ctx does.
func (i *inbox) read(ctx context.Context, body io.ReadCloser) {
	defer close(i.messages)
	defer func() { _ = body.Close() }()

	lines := bufio.NewReaderSize(body, workloads.MaxProxyLine)

	for {
		said, err := nextMessage(lines)
		if err != nil {
			i.err = err

			return
		}

		if said.Kind == workloads.ProxyConnect {
			leave(i.connect)

			continue
		}

		if said.Kind == workloads.ProxyRefused {
			leave(i.refused)

			continue
		}

		select {
		case i.messages <- said:
		case <-ctx.Done():
			i.err = context.Cause(ctx)

			return
		}
	}
}

// leave leaves a signal, unless one is still there.
func leave(signal chan struct{}) {
	select {
	case signal <- struct{}{}:
	default:
	}
}

// nextMessage reads one line of lines, whose size is the limit on a line. It returns io.EOF at a clean end.
func nextMessage(lines *bufio.Reader) (workloads.ProxyMessage, error) {
	var none workloads.ProxyMessage

	line, err := lines.ReadSlice('\n')

	switch {
	case errors.Is(err, bufio.ErrBufferFull):
		return none, errOversized
	case errors.Is(err, io.EOF) && len(line) > 0:
		return none, errCut
	case err != nil:
		return none, fmt.Errorf("read the workload proxy's messages: %w", err)
	}

	return decodeMessage(line)
}

// The fields of a message apart from its type, as bits.
const (
	hasCertificate = 1 << iota
	hasStream
	hasData
	hasCode
	hasProblem
)

func fields(said api.Message) int {
	present := 0

	for bit, there := range map[int]bool{
		hasCertificate: said.Certificate != nil, hasStream: said.Stream != nil,
		hasData: said.Data != nil, hasCode: said.Code != nil, hasProblem: said.Problem != nil,
	} {
		if there {
			present |= bit
		}
	}

	return present
}

// fit says whether a message has the fields of its type, and no other ones.
func fit(kind api.MessageType, present int) bool {
	switch kind {
	case api.MessageTypeSignedIn:
		return present == hasCertificate
	case api.MessageTypeOutput:
		return present == hasStream|hasData
	case api.MessageTypeOutputGap, api.MessageTypeConnect, api.MessageTypeRefused:
		return present == 0
	case api.MessageTypeOutputEnd, api.MessageTypeDisconnected:
		return present&^hasProblem == 0
	case api.MessageTypeExited:
		return present == 0 || present == hasCode || present == hasProblem
	default:
		return false
	}
}

func decodeMessage(line []byte) (workloads.ProxyMessage, error) {
	var (
		none workloads.ProxyMessage
		said api.Message
	)

	err := json.Unmarshal(line, &said, json.RejectUnknownMembers(true))
	if err != nil || !fit(said.Type, fields(said)) {
		return none, errUnknown
	}

	got := workloads.ProxyMessage{
		Kind: workloads.ProxyMessageKind(said.Type), Certificate: "", Stream: 0, Data: nil,
		Code: said.Code, Problem: "",
	}

	if said.Certificate != nil {
		got.Certificate = *said.Certificate
	}

	if said.Problem != nil {
		got.Problem = *said.Problem
	}

	err = within(got)
	if err != nil {
		return none, err
	}

	if said.Type == api.MessageTypeOutput {
		return decodeOutput(got, *said.Stream, *said.Data)
	}

	return got, nil
}

// within checks the limits on the fields that are as they were sent.
func within(got workloads.ProxyMessage) error {
	const maxCode = 255

	switch {
	case len(got.Certificate) > workloads.MaxProxyCertificate,
		len(got.Problem) > workloads.MaxProxyProblem:
		return errOversized
	case got.Code != nil && (*got.Code < 0 || *got.Code > maxCode):
		return errUnknown
	default:
		return nil
	}
}

func decodeOutput(
	got workloads.ProxyMessage, stream api.MessageStream, data string,
) (workloads.ProxyMessage, error) {
	var none workloads.ProxyMessage

	switch stream {
	case api.MessageStreamStdout:
		got.Stream = workloads.GuestStdout
	case api.MessageStreamStderr:
		got.Stream = workloads.GuestStderr
	default:
		return none, errUnknown
	}

	decoded, err := base64.StdEncoding.Strict().DecodeString(data)
	if err != nil {
		return none, errUnknown
	}

	if len(decoded) > workloads.MaxProxyData {
		return none, errOversized
	}

	got.Data = decoded

	return got, nil
}
