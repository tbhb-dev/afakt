// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/capture"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

const (
	outputLimit = 1 << 20
	// outputDelay is for the output of a tool that ended by itself. On a busy computer it can
	// come late, and a child of the tool can still write it, or keep it open for good.
	outputDelay = 10 * time.Second
	// killDelay is for the rest of the output of a tool that afakt ended. A renewal has only 2
	// seconds left then.
	killDelay = 200 * time.Millisecond
)

// The errortype analyzer needs this to know how exec.ExitError is used.
var _ error = (*exec.ExitError)(nil)

// Tool is a program located and checked by a Vendor.
type Tool struct{ path string }

// Path returns the absolute path of the checked file, without symbolic links.
func (t Tool) Path() string { return t.path }

// Output runs the tool in home, returning its bounded stdout and exit status.
func (t Tool) Output(
	ctx context.Context,
	home string,
	env []string,
	args ...string,
) ([]byte, int, error) {
	cmd, err := t.command(ctx, home, env, args)
	if err != nil {
		return nil, -1, err
	}

	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, -1, failure(ctx, secrets.ToolFailed, "could not collect tool output")
	}
	defer func() { _ = reader.Close() }()

	cmd.Stdout = writer
	err = start(ctx, cmd, home)
	_ = writer.Close()

	if err != nil {
		return nil, -1, err
	}

	out, inTime, err := collect(ctx, cmd, reader)

	_, exited := errors.AsType[*exec.ExitError](err)

	switch {
	case ctx.Err() != nil || len(out) > outputLimit:
		return nil, -1, failure(ctx, secrets.ToolFailed, "tool output incomplete")
	case err != nil && !exited:
		return nil, -1, failure(ctx, secrets.ToolFailed, "could not collect tool output")
	case !inTime && len(out) == 0:
		return nil, -1, failure(ctx, secrets.ToolFailed, "the tool didn't answer in time")
	}

	return out, cmd.ProcessState.ExitCode(), nil
}

// collect waits for the end of the tool and of its output, and then ends the tool's children.
// It returns what arrived, and whether that's everything.
func collect(ctx context.Context, cmd *exec.Cmd, reader *os.File) ([]byte, bool, error) {
	var captured bytes.Buffer

	ended := make(chan struct{})

	go func() {
		defer close(ended)

		_, _ = io.Copy(capture.Limit(&captured, outputLimit+1), reader)
	}()

	err := cmd.Wait()
	inTime := within(ctx, ended, outputDelay)

	killErr := process.KillGroup(ctx, cmd.Process.Pid)
	if killErr != nil {
		err = killErr
	}

	_ = inTime || within(context.WithoutCancel(ctx), ended, killDelay)

	_ = reader.Close()

	<-ended

	return captured.Bytes(), inTime, err
}

// within reports whether ended comes before the end of ctx and of the time limit.
func within(ctx context.Context, ended <-chan struct{}, limit time.Duration) bool {
	ctx, stop := context.WithTimeout(ctx, limit)
	defer stop()

	select {
	case <-ended:
		return true
	case <-ctx.Done():
		return false
	}
}

func (t Tool) command(ctx context.Context, home string, env, args []string) (*exec.Cmd, error) {
	if t.path == "" || ctx.Err() != nil {
		return nil, failure(ctx, secrets.ToolFailed, "tool cannot run")
	}

	work, tmp := filepath.Join(home, "work"), filepath.Join(home, "tmp")

	private, folders, err := programs.HomeEnvironment(home, tmp)
	if err != nil {
		return nil, failure(ctx, secrets.ToolFailed, "could not prepare tool home")
	}

	folders = append(folders, work, tmp)
	for _, folder := range folders {
		err = os.MkdirAll(folder, privateDirPerm)
		if err != nil {
			return nil, failure(ctx, secrets.ToolFailed, "could not prepare tool home")
		}
	}

	//nolint:gosec // Vendor.Find checked the resolved executable.
	cmd := exec.CommandContext(ctx, t.path, args...)
	cmd.Dir = work

	cmd.Env = slices.Concat(private, env)
	cmd.WaitDelay = killDelay
	process.Detach(cmd)
	process.Group(cmd)

	return cmd, nil
}

func start(ctx context.Context, cmd *exec.Cmd, home string) error {
	err := process.Start(cmd)
	if err != nil {
		return failure(ctx, secrets.ToolFailed, "could not start tool")
	}

	identity, err := process.Identity(ctx, cmd.Process.Pid)
	if errors.Is(err, process.ErrGone) || err == nil && record(home, identity) {
		return nil
	}

	_ = process.KillGroup(ctx, cmd.Process.Pid)
	_ = cmd.Wait()

	return failure(ctx, secrets.ToolFailed, "could not record tool process")
}

func record(home, identity string) bool {
	file, err := os.CreateTemp(home, "process-*")
	if err != nil {
		return false
	}
	defer func() { _ = os.Remove(file.Name()) }()

	_, err = file.WriteString(identity)
	err = errors.Join(err, file.Close())

	return err == nil &&
		os.Rename(file.Name(), filepath.Join(home, processFile)) == nil
}

func failure(ctx context.Context, code secrets.Code, detail string) *secrets.Error {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		code, detail = secrets.Timeout, ""
	case ctx.Err() != nil:
		code, detail = secrets.Cancelled, ""
	}

	return &secrets.Error{Code: code, Detail: detail}
}
