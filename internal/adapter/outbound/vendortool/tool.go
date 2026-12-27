// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vendortool

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/driver/process"
	"go.tbhb.dev/afakt/internal/driver/process/host"
	"go.tbhb.dev/afakt/internal/support/capture"
)

const (
	outputLimit = 1 << 20
	pipeDelay   = 200 * time.Millisecond
	pathEnv     = "PATH=/usr/bin:/bin:/usr/sbin:/sbin"
	langEnv     = "LANG=en_US.UTF-8"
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

	var captured bytes.Buffer

	cmd.Stdout = capture.Limit(&captured, outputLimit+1)

	err = start(ctx, cmd, home)
	if err != nil {
		return nil, -1, err
	}

	waitErr := cmd.Wait()
	killErr := host.KillGroup(ctx, cmd.Process.Pid)

	if ctx.Err() != nil || killErr != nil || captured.Len() > outputLimit {
		return nil, -1, failure(ctx, port.SecretToolFailed, "tool output incomplete")
	}

	_, exited := errors.AsType[*exec.ExitError](waitErr)
	if waitErr != nil && !exited && !errors.Is(waitErr, exec.ErrWaitDelay) {
		return nil, -1, failure(ctx, port.SecretToolFailed, "could not collect tool output")
	}

	return captured.Bytes(), cmd.ProcessState.ExitCode(), nil
}

func (t Tool) command(ctx context.Context, home string, env, args []string) (*exec.Cmd, error) {
	if t.path == "" || ctx.Err() != nil {
		return nil, failure(ctx, port.SecretToolFailed, "tool cannot run")
	}

	work, tmp := filepath.Join(home, "work"), filepath.Join(home, "tmp")
	for _, folder := range []string{work, tmp} {
		err := os.MkdirAll(folder, privateDirPerm)
		if err != nil {
			return nil, failure(ctx, port.SecretToolFailed, "could not prepare tool home")
		}
	}

	//nolint:gosec // Vendor.Find checked the resolved executable.
	cmd := exec.CommandContext(ctx, t.path, args...)
	cmd.Dir = work

	cmd.Env = append([]string{"HOME=" + home, "TMPDIR=" + tmp, pathEnv, langEnv}, env...)
	cmd.WaitDelay = pipeDelay
	host.Detach(cmd)
	host.Group(cmd)

	return cmd, nil
}

func start(ctx context.Context, cmd *exec.Cmd, home string) error {
	err := cmd.Start()
	if err != nil {
		return failure(ctx, port.SecretToolFailed, "could not start tool")
	}

	identity, err := host.Identity(ctx, cmd.Process.Pid)
	if errors.Is(err, process.ErrGone) || err == nil && record(home, identity) {
		return nil
	}

	_ = host.KillGroup(ctx, cmd.Process.Pid)
	_ = cmd.Wait()

	return failure(ctx, port.SecretToolFailed, "could not record tool process")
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

func failure(ctx context.Context, code port.SecretCode, detail string) *port.SecretError {
	switch {
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		code, detail = port.SecretTimeout, ""
	case ctx.Err() != nil:
		code, detail = port.SecretCancelled, ""
	}

	return &port.SecretError{Code: code, Detail: detail, Granted: false}
}
