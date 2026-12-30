// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// The supervisor of a workload from the server starts its main process itself,
// gives it the input of the start, and keeps what it writes. Nobody else
// attaches to it.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/controlwire"
)

// The files of a start's streams, in its folder.
const (
	inputFile  = "input"
	stdoutFile = "stdout"
	stderrFile = "stderr"
)

// keptOutput is the most of each stream that the folder keeps. A guest chooses
// how much it writes, so the rest is read and dropped.
const keptOutput = 64 << 20

var (
	errOutputChanging = errors.New("output may still be changing")
	errOutputStream   = errors.New("unknown output stream")
)

// OpenOutput opens the kept stream of a start after its supervisor is gone.
func (p Provider) OpenOutput(
	start workloads.Folder,
	stream workloads.Stream,
) (io.ReadCloser, error) {
	if !start.Gone {
		return nil, errOutputChanging
	}

	err := p.filed(start.Dir, start.WorkloadID)
	if err != nil {
		return nil, err
	}

	var name string

	switch stream {
	case workloads.Stdout:
		name = stdoutFile
	case workloads.Stderr:
		name = stderrFile
	default:
		return nil, fmt.Errorf("%w %q", errOutputStream, stream)
	}

	folder, err := os.OpenRoot(start.Dir)
	if err != nil {
		return nil, errors.Join(err)
	}

	defer func() { _ = folder.Close() }()

	info, err := folder.Lstat(name)
	if err != nil {
		return nil, errors.Join(err)
	}

	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("output %s: %w", name, os.ErrInvalid)
	}

	file, err := folder.Open(name)
	if err != nil {
		return nil, errors.Join(err)
	}

	return file, nil
}

// attachMain starts a main process that waits for that, and returns its streams.
type attachMain func(
	ctx context.Context, params guestv1.AttachParams,
) (guestv1.AttachResult, control.Tunnel, error)

// runMain starts the main process, gives it the bytes of the input file in dir
// and then the end of its input, and keeps its output there until it has ended.
// A process that doesn't read holds up nothing else. It fails only for what the
// folder couldn't give or keep: the supervisor sees a guest that fails.
func runMain(ctx context.Context, attach attachMain, dir string, limit int64) error {
	var params guestv1.AttachParams

	params.TaskId, params.Tunnel = mainName, *control.TunnelIDs()

	folder, err := os.OpenRoot(dir)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = folder.Close() }()

	// The files come first, so that no process starts without a place for them.
	stdout, outErr := openOutput(folder, stdoutFile, limit)
	stderr, errErr := openOutput(folder, stderrFile, limit)

	defer func() { _, _ = stdout.close(), stderr.close() }()

	err = errors.Join(outErr, errErr)
	if err != nil {
		return err
	}

	input, err := openInput(folder)
	if err != nil || input == nil {
		return errors.Join(err)
	}

	_, tunnel, refused := attach(ctx, params)
	if refused != nil || tunnel == nil {
		// A stop came first, or the guest couldn't start the process, which ends
		// the session.
		return errors.Join(input.Close())
	}

	sent := make(chan struct{})

	go func() {
		defer close(sent)
		defer func() { _ = input.Close() }()

		// A process may end before it has read everything, which is no error.
		_ = sendInput(tunnel, input)
	}()

	// The close ends a send that the process never read.
	defer func() { _ = tunnel.Close(); <-sent }()

	return keepOutput(tunnel, stdout, stderr)
}

// openInput returns the input of a start. A start without one has an empty one.
func openInput(folder *os.Root) (io.ReadCloser, error) {
	file, err := folder.Open(inputFile)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		return io.NopCloser(eof{}), nil
	case err != nil:
		return nil, errors.Join(err)
	}

	return file, nil
}

// eof is an input without a byte.
type eof struct{}

func (eof) Read([]byte) (int, error) { return 0, io.EOF }

// sendInput sends input in frames, and then its end.
func sendInput(tunnel control.Tunnel, input io.Reader) error {
	buffer := make([]byte, controlwire.MaxPayload)

	for {
		count, err := input.Read(buffer)
		if count > 0 {
			// The frame goes out before the next read reuses the buffer.
			sendErr := tunnel.WriteFrame(controlwire.Frame{
				Channel: controlwire.Input, Payload: buffer[:count],
			})
			if sendErr != nil {
				return errors.Join(sendErr)
			}
		}

		switch {
		case errors.Is(err, io.EOF):
			return errors.Join(tunnel.WriteFrame(controlwire.Frame{
				Channel: controlwire.EndOfInput, Payload: []byte{0},
			}))
		case err != nil:
			return errors.Join(err)
		}
	}
}

// keepOutput writes each frame of output to its stream, until the status says
// that the process has ended, or the streams end. It returns what couldn't be
// written.
func keepOutput(tunnel control.Tunnel, stdout, stderr *capped) error {
	var lost error

	for {
		frame, err := tunnel.ReadFrame()
		if err != nil {
			break
		}

		if frame.Channel == controlwire.Status {
			break
		}

		stream := stdout
		if frame.Channel == controlwire.ErrorOutput {
			stream = stderr
		}

		lost = errors.Join(lost, stream.write(frame.Payload))
	}

	return lost
}

// capped is a file that takes no more than left bytes.
type capped struct {
	file *os.File
	left int64
}

func openOutput(folder *os.Root, name string, limit int64) (*capped, error) {
	file, err := folder.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, privateFile)

	return &capped{file: file, left: limit}, errors.Join(err)
}

// write keeps what there's room for. After a failure, it keeps nothing more, and
// the process goes on.
func (c *capped) write(data []byte) error {
	if c.left <= 0 {
		return nil
	}

	if int64(len(data)) > c.left {
		data = data[:c.left]
	}

	count, err := c.file.Write(data)
	c.left -= int64(count)

	if err != nil {
		c.left = 0

		return fmt.Errorf("output file: %w", err)
	}

	return nil
}

func (c *capped) close() error {
	if c.file == nil {
		return nil
	}

	return errors.Join(c.file.Close())
}
