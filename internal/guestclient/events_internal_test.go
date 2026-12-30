// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"errors"
	"io"
	"net"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

// parts is a guest's stream that arrives in these pieces.
type parts struct{ left []string }

func (p *parts) Read(data []byte) (int, error) {
	if len(p.left) == 0 {
		return 0, io.EOF
	}

	count := copy(data, p.left[0])
	p.left[0] = p.left[0][count:]

	if p.left[0] == "" {
		p.left = p.left[1:]
	}

	return count, nil
}

func (*parts) Close() error { return nil }

// pieces cuts a stream wherever the test draws, as a network does.
func pieces(trial *rapid.T, stream string) []string {
	var cut []string

	for stream != "" {
		size := rapid.IntRange(1, len(stream)).Draw(trial, "size")
		cut = append(cut, stream[:size])
		stream = stream[size:]
	}

	return cut
}

const (
	output = `{"type":"stdout","data":"YQ=="}` + "\n"
	exit   = `{"type":"exit","code":0}` + "\n"
	junk   = `{"type":"sudo"}` + "\n"
	half   = `{"type":"std`
)

// honest is what a reader of the whole stream may pass on: outputs, and an exit only as the very last.
func honest(lines []string) string {
	var want strings.Builder

	for _, line := range lines {
		if line != output && line != exit {
			break
		}

		_, _ = want.WriteString(line) // A builder never fails.

		if line == exit {
			break
		}
	}

	return want.String()
}

// reading is the reader of a session's stream of output, which gets the stream in these pieces.
func reading(cut []string) (*events, func()) {
	host, guest := net.Pipe()

	session := new(Session)
	session.raw, session.done = host, make(chan struct{})

	reader := new(events)
	reader.exchange, reader.left, reader.take = new(exchange), messageLimit, isExit
	reader.session, reader.body = session, &parts{cut}
	reader.cancel = func(error) {}

	return reader, func() { _ = guest.Close() }
}

// Safety: a task's output reaches the caller only as whole, checked lines, never past its exit, and it ends with
// io.EOF only after an exit, however the stream is cut.
func TestOutputEndsWellOnlyAfterItsExit(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		kinds := rapid.SampledFrom([]string{output, output, exit, junk, half})
		lines := rapid.SliceOfN(kinds, 0, 6).Draw(trial, "lines")
		stream, want := strings.Join(lines, ""), honest(lines)

		reader, done := reading(pieces(trial, stream))
		defer done()

		got, err := io.ReadAll(reader)

		if !strings.HasPrefix(want, string(got)) {
			trial.Fatalf("passed on %q, which %q doesn't start with", got, want)
		}

		if whole := stream == want && strings.HasSuffix(want, exit); (err == nil) != whole {
			trial.Fatalf("stream %q ended with %v", stream, err)
		}

		if err != nil && !errors.Is(err, ErrViolation) && !errors.Is(err, ErrOutputLost) {
			trial.Fatalf("stream %q ended with %v", stream, err)
		}
	})
}

// Safety: a line over the limit is refused, also one whose end arrives with what takes it over.
func TestALineEndingPastTheLimit(t *testing.T) {
	t.Parallel()

	line := `{"type":"exit","code":0` + strings.Repeat(" ", maxLine) + "}\n"

	reader, done := reading([]string{line[:maxLine-6], line[maxLine-6:]})
	defer done()

	got, err := io.ReadAll(reader)
	if len(got) != 0 || !errors.Is(err, ErrViolation) {
		t.Errorf("want a violation and nothing passed on, got %d bytes and %v", len(got), err)
	}
}
