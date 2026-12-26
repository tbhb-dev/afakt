// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package af runs the agent command line.
package af

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"time"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmd/af/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

var _ error = (*exec.ExitError)(nil) // errors.AsType matches the pointer.

// signalDelay bounds the wait for the signal that killed Git to reach af.
const signalDelay = time.Second

// Main runs af and returns its process status.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer, version string) int {
	if version == "" {
		version = "dev"
	}

	cmd, mode := root.NewCmdRoot(factory.Factory{
		Stdout:  stdout,
		Stderr:  stderr,
		Getenv:  os.Getenv,
		Version: version,
		IDBytes: idbytes.New,
	})
	cmd.SetArgs(args)

	err := cmd.ExecuteContext(ctx)
	output, _ := mode()

	if err != nil && interrupted(ctx, err) {
		err = &cmdutil.CancelError{}
	}

	return cmdutil.Exit(err, stderr, output)
}

// interrupted reports whether a failed command was cancelled. Ctrl+C also
// reaches Git, which can end before the signal cancels the context.
func interrupted(ctx context.Context, err error) bool {
	child, ok := errors.AsType[*exec.ExitError](err)
	if ok && child.ExitCode() == -1 {
		select {
		case <-ctx.Done():
		case <-time.After(signalDelay):
		}
	}

	return ctx.Err() != nil
}
