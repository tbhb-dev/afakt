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
	"strings"
	"time"

	bootagent "go.tbhb.dev/afakt/internal/bootstrap/agent"
	bootkb "go.tbhb.dev/afakt/internal/bootstrap/kb"
	bootpr "go.tbhb.dev/afakt/internal/bootstrap/pr"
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

	reader := bootkb.New()
	refused, logRefusal := bootagent.Guard()
	cmd, mode := root.NewCmdRoot(factory.Factory{
		Refused: refused, LogRefusal: logRefusal,
		Stdout:   stdout,
		Stderr:   stderr,
		Getenv:   os.Getenv,
		Version:  version,
		IDBytes:  idbytes.New,
		Load:     reader.Load,
		Changed:  reader.Changed,
		Query:    reader.Query,
		Assemble: reader.Assemble,
		Export:   reader.Export,
		Run:      bootpr.Run(),
		RunTests: bootpr.Tests(),
	})
	cmd.SetArgs(args)

	ran, err := cmd.ExecuteContextC(ctx)

	var output cmdutil.OutputMode

	if _, usage := errors.AsType[*cmdutil.FlagError](err); usage {
		output = cmdutil.UsageMode(ran, err, args, os.Getenv)
	} else {
		output, _ = mode()
	}

	if err != nil && interrupted(ctx, err) {
		err = &cmdutil.CancelError{}
	}

	if err != nil && ran.Name() == "check-command" {
		return hookExit(err, stderr, output)
	}

	return cmdutil.Exit(err, stderr, output)
}

// A full pipe on standard error mustn't keep the hook alive after its deadline.
func hookExit(err error, stderr io.Writer, output cmdutil.OutputMode) int {
	const writeLimit = 10 * time.Millisecond

	var diagnostic strings.Builder

	status := cmdutil.Exit(err, &diagnostic, output)
	done := make(chan struct{})

	go func() {
		_, _ = io.WriteString(stderr, diagnostic.String())

		close(done)
	}()

	select {
	case <-done:
	case <-time.After(writeLimit):
	}

	return status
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
