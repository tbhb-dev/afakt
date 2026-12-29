// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktup runs the afaktup command line.
package afaktup

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/release"
	"go.tbhb.dev/afakt/internal/support/program"
)

// commandLimit bounds a command apart from its download, and again after it.
const commandLimit = 10 * time.Minute

// Options are what a test changes about afaktup.
type Options struct {
	Version string
	Source  afaktup.Source // The published releases, if it has no List.
	Limit   time.Duration  // Ten minutes when zero.
}

// updater is what afaktup's commands do.
type updater interface {
	Check(ctx context.Context) (release.Status, error)
	Install(ctx context.Context) (string, error)
	Update(ctx context.Context) (string, error)
	EnableUpdater(ctx context.Context) (string, error)
	DisableUpdater(ctx context.Context) (string, error)
}

// Main runs afaktup and returns its process status.
func Main(ctx context.Context, options Options, args []string, stdout, stderr io.Writer) int {
	// expired says whether the newest limit has ended what it bounded.
	expired := func() bool { return false }
	limit := func(ctx context.Context) (context.Context, context.CancelFunc) {
		part, stop := context.WithTimeout(ctx, cmp.Or(options.Limit, commandLimit))
		expired = func() bool { return errors.Is(part.Err(), context.DeadlineExceeded) }

		return part, stop
	}

	var mode cmdutil.OutputMode

	err := program.Hold(options.Version)
	if err != nil {
		return cmdutil.Exit(err, stderr, mode)
	}

	connect := func() (updater, error) {
		return afaktup.New(options.Source, os.LookupEnv, notices{stderr}, limit)
	}
	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, Version: cmp.Or(options.Version, "dev"), Getenv: os.Getenv,
		Check:          run(connect, updater.Check),
		Install:        run(connect, updater.Install),
		Update:         run(connect, updater.Update),
		EnableUpdater:  run(connect, updater.EnableUpdater),
		DisableUpdater: run(connect, updater.DisableUpdater),
	})
	cmd.SetArgs(append([]string{}, args...))

	ran, err := cmd.ExecuteContextC(ctx)
	if _, usage := errors.AsType[*cmdutil.FlagError](err); usage {
		mode = cmdutil.UsageMode(ran, err, args, os.Getenv)
	}

	// Only the limit ends a part this way. After an interruption, it says canceled.
	if err != nil && expired() {
		err = fmt.Errorf("afaktup stopped after ten minutes: %w", err)
	}

	return cmdutil.Exit(err, stderr, mode)
}

// run connects afaktup for one command. Only a command that needs the environment reads it.
func run[T any](
	connect func() (updater, error),
	command func(updater, context.Context) (T, error),
) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) {
		connected, err := connect()
		if err != nil {
			var none T

			return none, errors.Join(err)
		}

		return command(connected, ctx)
	}
}
