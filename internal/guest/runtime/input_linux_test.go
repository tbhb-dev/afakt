// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the input of a running process.

// These tests use real pipes and real time, because the kernel decides when a
// pipe opens.

import (
	"bytes"
	"context"
	"io"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"
	"pgregory.net/rapid"
)

const (
	quiet = 5 * time.Millisecond // in which something mustn't happen
	soon  = 5 * time.Second      // by which something has to happen
)

// tester is a *testing.T or a *rapid.T.
type tester interface {
	Helper()
	Fatal(args ...any)
	Cleanup(cleanup func())
	Context() context.Context
}

// shim stands in for containerd and its shim.
type shim struct {
	client.Process

	streams cio.IO
	writer  *cio.DirectIO // the shim's own writer of the input
	closes  atomic.Int32  // the calls of CloseIO
}

func (s *shim) IO() cio.IO { return s.streams } //nolint:ireturn // It's client.Process.

func (s *shim) CloseIO(_ context.Context, options ...client.IOCloserOpts) error {
	var info client.IOCloseInfo

	for _, option := range options {
		option(&info)
	}

	s.closes.Add(1)

	if !info.Stdin {
		return nil
	}

	return s.writer.Stdin.Close() //nolint:wrapcheck // The input ignores it.
}

// copying closes done once cio's copy of the input has ended.
type copying struct {
	io.Reader

	done chan struct{}
}

func (c copying) WriteTo(pipe io.Writer) (int64, error) {
	defer close(c.done)

	return io.Copy(pipe, c.Reader) //nolint:wrapcheck // cio drops it.
}

// standIn gives a command its input as Exec does, in front of a shim that hasn't
// opened its reader yet. The channel closes once the copy of the input has ended.
func standIn(test tester, folder string) (*running, *shim, <-chan struct{}) {
	test.Helper()

	command := &running{} //nolint:exhaustruct_v5 // Nothing runs.
	input := copying{command.takeInput(test.Context()), make(chan struct{})}

	creator, err := command.record(folder, "one", input)
	if err != nil {
		test.Fatal(err)
	}

	streams, err := creator("one")
	if err != nil {
		test.Fatal(err)
	}

	paths := streams.Config()

	// An output that nobody opens would have to be canceled.
	for _, path := range []string{paths.Stdout, paths.Stderr} {
		output, err := os.OpenFile(path, os.O_WRONLY, 0) //nolint:gosec // The test's own pipe.
		if err != nil {
			test.Fatal(err)
		}

		_ = output.Close()
	}

	streams.Wait()

	// This opens the input just as the shim does.
	config := cio.Config{Stdin: paths.Stdin, Stdout: "", Stderr: "", Terminal: false}

	stdin := cio.NewFIFOSet(config, nil)

	writer, err := cio.NewDirectIO(context.WithoutCancel(test.Context()), stdin)
	if err != nil {
		test.Fatal(err)
	}

	process := &shim{streams: streams, writer: writer} //nolint:exhaustruct_v5 // Zero values.
	command.Process = process

	test.Cleanup(func() {
		command.discard()

		_ = writer.Close()
	})

	return command, process, input.done
}

// shimReader is what the shim reads of the input.
type shimReader struct {
	opened      chan error
	first, rest chan []byte // as many bytes as were sent, and all up to the end
}

func openReader(path string, sent int) shimReader {
	reader := shimReader{make(chan error, 1), make(chan []byte, 1), make(chan []byte, 1)}

	go func() {
		pipe, err := os.Open(path) //nolint:gosec // The test's own pipe.
		reader.opened <- err

		if err != nil {
			return
		}

		defer func() { _ = pipe.Close() }()

		first := make([]byte, sent)

		count, _ := io.ReadFull(pipe, first)
		reader.first <- first[:count]

		rest, _ := io.ReadAll(pipe)
		reader.rest <- rest
	}()

	return reader
}

// within returns what the channel gives, which has to come soon.
//
//nolint:ireturn // It's the channel's type.
func within[T any](test tester, channel <-chan T, what string) T {
	test.Helper()

	var got T

	select {
	case got = <-channel:
	case <-time.After(soon):
		test.Fatal("still waiting for " + what)
	}

	return got
}

// writeInput gives a command its input, and with ends the end.
func writeInput(command *running, pieces [][]byte, ends bool) error {
	for _, piece := range pieces {
		_, err := command.Write(piece)
		if err != nil {
			return err
		}
	}

	if !ends {
		return nil
	}

	return command.CloseWrite()
}

// checkWaits fails if the input doesn't wait for the shim's reader.
func checkWaits(test tester, process *shim, copied <-chan struct{}) {
	test.Helper()

	select {
	case <-copied:
		test.Fatal("the copy ended before the shim opened its reader")
	case <-time.After(quiet):
	}

	if process.closes.Load() != 0 {
		test.Fatal("CloseIO before the shim opened its reader")
	}
}

// checkEnd compares what the shim gets after the input with what the host sent.
func checkEnd(test tester, process *shim, reader shimReader, ends bool) {
	test.Helper()

	if !ends {
		select {
		case <-reader.rest:
			test.Fatal("an end that the host never sent")
		case <-time.After(quiet):
		}

		if process.closes.Load() != 0 {
			test.Fatal("CloseIO without an end from the host")
		}

		return
	}

	rest := within(test, reader.rest, "the end of the input")
	if len(rest) != 0 || process.closes.Load() != 1 {
		test.Fatal(len(rest), "bytes too many, or CloseIO calls:", process.closes.Load())
	}
}

// checkInput gives a command its input, and compares what the shim reads. With
// ends, the host sends an end. With late, the shim opens its reader only after
// the command has its input.
func checkInput(test tester, folder string, pieces [][]byte, ends, late bool) {
	test.Helper()

	command, process, copied := standIn(test, folder)
	want := bytes.Join(pieces, nil)
	path := process.streams.Config().Stdin
	sent := make(chan error, 1)
	write := func() { sent <- writeInput(command, pieces, ends) }

	var reader shimReader

	if !late {
		reader = openReader(path, len(want))
		_ = within(test, reader.opened, "the reader")
	}

	if len(pieces) == 0 {
		write() // CloseWrite never waits.
	} else {
		go write()
	}

	if late {
		checkWaits(test, process, copied)

		reader = openReader(path, len(want))
	}

	// Before the sender: it can wait forever if the input is cut.
	got := within(test, reader.first, "the input")
	if !bytes.Equal(got, want) {
		test.Fatal("the shim read", len(got), "of", len(want), "bytes, or others")
	}

	err := within(test, sent, "the sender")
	if err != nil {
		test.Fatal(err)
	}

	checkEnd(test, process, reader, ends)
}

// The shim gets all of the input, and each end that the host sends, also one that
// comes before the shim has opened its reader. It gets no other end.
//
// No case may clean up a pipe that hasn't opened, as TestInputCleanup explains.
// So an input without pieces always gets an end.
func TestEndOfInput(t *testing.T) {
	t.Parallel()

	checkInput(t, t.TempDir(), nil, true, true)

	piece := rapid.IntRange(1, 96<<10) // up to three of cio's buffers

	rapid.Check(t, func(run *rapid.T) {
		sizes := rapid.SliceOfN(piece, 0, 4).Draw(run, "sizes")
		pieces, total := make([][]byte, 0, len(sizes)), 0

		for _, size := range sizes {
			data := make([]byte, size)
			for i := range data {
				data[i] = byte((total + i) % 251) // A moved part shows.
			}

			pieces, total = append(pieces, data), total+size
		}

		ends := len(pieces) == 0 || rapid.Bool().Draw(run, "ends")

		checkInput(run, t.TempDir(), pieces, ends, rapid.Bool().Draw(run, "late"))
	})
}

// The cleanup ends a copy that waits, and neither it nor the end of the process
// tells containerd of an end of the input.
//
//nolint:paralleltest // fifo closes a pipe that never opened from two goroutines, which can disturb a newer pipe.
func TestInputCleanup(t *testing.T) {
	cases := []struct {
		name   string
		before func(*running, *shim)
	}{
		{"open", func(*running, *shim) {}},
		{"ended", func(command *running, _ *shim) { _ = command.CloseWrite() }},
		{"stopped", func(command *running, _ *shim) { command.stopInput() }},
		{"stopped with a reader", func(command *running, process *shim) {
			reader := openReader(process.streams.Config().Stdin, 0)
			_ = within(t, reader.opened, "the reader")

			command.stopInput()
		}},
	}
	commands := make([]*running, len(cases))
	shims := make([]*shim, len(cases))
	copies := make([]<-chan struct{}, len(cases))

	for index := range cases { // All of them open before the first cleanup.
		commands[index], shims[index], copies[index] = standIn(t, t.TempDir())
	}

	for index, each := range cases {
		each.before(commands[index], shims[index])
		<-time.After(quiet)

		if shims[index].closes.Load() != 0 {
			t.Fatal(each.name, "CloseIO before the cleanup")
		}

		deadline, discarded := time.After(soon), make(chan struct{})

		go func() {
			defer close(discarded)

			commands[index].discard()
		}()

		for _, done := range []<-chan struct{}{discarded, copies[index]} {
			select {
			case <-done:
			case <-deadline:
				t.Fatal(each.name, "the cleanup or the copy still waits")
			}
		}

		if shims[index].closes.Load() != 0 {
			t.Fatal(each.name, "CloseIO after the cleanup")
		}
	}
}
