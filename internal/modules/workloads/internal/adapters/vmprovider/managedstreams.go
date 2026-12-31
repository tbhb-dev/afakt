// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

// The supervisor of a workload from the server starts its main process itself,
// gives it the input of the instance, and keeps what it writes. Nobody else
// attaches to it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/controlwire"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// The files of an instance's streams, in its folder.
const (
	inputFile  = "input"
	stdoutFile = "stdout"
	stderrFile = "stderr"
)

// keptOutput is the most of each stream that the folder keeps. A guest chooses
// how much it writes, so the rest is read and dropped.
const keptOutput = 64 << 20

var errOutputStream = errors.New("unknown output stream")

// OpenOutput opens the kept stream of an instance. It grows while the instance's
// supervisor runs.
func (p Provider) OpenOutput(
	instance workloads.Folder,
	stream workloads.Stream,
) (io.ReadSeekCloser, error) {
	err := p.filed(instance.Dir, instance.WorkloadID)
	if err != nil {
		return nil, err
	}

	name, err := streamFile(stream)
	if err != nil {
		return nil, err
	}

	folder, err := os.OpenRoot(instance.Dir)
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

// sentParts is the record of the parts of a stream that the worker has set out to
// send.
type sentParts struct {
	ManagedInstance

	Sizes []int64 `json:"sizes"`
}

// partsRecord is the record's name, after the stream's file.
const partsRecord = "-parts"

// Parts reads the sizes of the parts of a stream that the worker has set out to
// send. A stream without any has none.
func (p Provider) Parts(instance workloads.Folder, stream workloads.Stream) ([]int64, error) {
	name, err := streamFile(stream)
	if err != nil {
		return nil, err
	}

	owner, err := instanceOf(instance)
	if err != nil {
		return nil, err
	}

	var record sentParts

	found, err := readRecord(instance.Dir, name+partsRecord, &record)
	if err != nil {
		return nil, err
	}

	// The worker cuts its buffer by these sizes.
	unfit := func(size int64) bool { return size < 1 || size > domain.MaxOutputPartSize }
	if found && (record.ManagedInstance != owner || slices.ContainsFunc(record.Sizes, unfit)) {
		return nil, fmt.Errorf(
			"record %s of %s: %w",
			name+partsRecord,
			instance.Dir,
			errContradiction,
		)
	}

	return record.Sizes, nil
}

// KeepParts replaces the sizes of a stream's parts, so that they last. After a
// failure, the old sizes may stand, or the new ones.
func (p Provider) KeepParts(
	instance workloads.Folder, stream workloads.Stream, sizes []int64,
) error {
	name, err := streamFile(stream)
	if err != nil {
		return err
	}

	owner, err := instanceOf(instance)
	if err != nil {
		return err
	}

	data, err := json.Marshal(sentParts{ManagedInstance: owner, Sizes: sizes})
	if err != nil {
		return errors.Join(err)
	}

	// Replace and not Record, which would take the old sizes with it on a failure.
	return errors.Join(p.records.Replace(filepath.Join(instance.Dir, name+partsRecord), data))
}

func streamFile(stream workloads.Stream) (string, error) {
	switch stream {
	case workloads.Stdout:
		return stdoutFile, nil
	case workloads.Stderr:
		return stderrFile, nil
	default:
		return "", fmt.Errorf("%w %q", errOutputStream, stream)
	}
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

// openInput returns the input of an instance. An instance without one has an empty one.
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
