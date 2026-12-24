// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/containerd/containerd/v2/client"
	"github.com/containerd/containerd/v2/pkg/cio"

	"go.tbhb.dev/afakt/internal/guest/tasklog"
)

// running is a started process with its streams, as a hostconn.Process. Its
// Resize is containerd's, which ends with its context.
type running struct {
	client.Process

	log    *tasklog.Log    // nil if nobody reads the output
	output *tasklog.Reader // all of the log
	ended  chan struct{}   // closes once the process has ended and code is set
	code   *int            // nil if nobody knows it
}

// ExitCode returns once the process has ended, or with ctx's error.
func (r *running) ExitCode(ctx context.Context) (*int, error) {
	select {
	case <-r.ended:
		return r.code, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the process: %w", ctx.Err())
	}
}

// Write fails, because no process gets input yet.
func (*running) Write([]byte) (int, error) { return 0, errors.ErrUnsupported }

// CloseWrite has no effect, because there's no input.
func (*running) CloseWrite() error { return nil }

// record makes a log for a process that's about to start, attaches the reader,
// and has containerd put the output into the log. The pipes go to folder too.
func (r *running) record(folder, taskID string) (cio.Creator, error) {
	log, err := tasklog.Create(folder, taskID)
	if err != nil {
		return nil, fmt.Errorf("record the output: %w", err)
	}

	r.log = log

	r.output, err = log.Attach(0)
	if err != nil {
		r.discard()

		return nil, fmt.Errorf("read the output: %w", err)
	}

	return cio.NewCreator(
		cio.WithStreams(
			nil,
			recorder{log.Writer(tasklog.Stdout), log}, recorder{log.Writer(tasklog.Stderr), log},
		),
		cio.WithFIFODir(folder),
	), nil
}

// discard deletes the log and the pipes.
func (r *running) discard() {
	if r.log != nil {
		_ = r.log.Remove()
	}

	if r.Process != nil {
		r.IO().Cancel()
		_ = r.IO().Close()
	}
}

// await waits for the end of the process.
func (r *running) await(exited <-chan client.ExitStatus) {
	status := <-exited
	if status.Error() == nil {
		r.code = new(int(status.ExitCode()))
	}

	close(r.ended)
}

// recorder puts one stream of a process into its log.
type recorder struct {
	io.Writer

	log *tasklog.Log
}

// ReadFrom makes the whole copy for cio, whose Wait hides that a copy failed.
// The log then ends with the error. The rest of the output is dropped, so that
// the process doesn't wait forever, and can still give its exit code.
func (r recorder) ReadFrom(pipe io.Reader) (int64, error) {
	count, err := io.Copy(r.Writer, pipe)
	if err != nil {
		r.log.Fail(fmt.Errorf("copy the output: %w", err))

		_, _ = io.Copy(io.Discard, pipe)
	}

	return count, err //nolint:wrapcheck // cio drops it.
}
