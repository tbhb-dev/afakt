// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktup runs the afaktup command line.
package afaktup

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	_ "embed"

	"go.tbhb.dev/afakt/internal/app/update"
	"go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/support/program"
)

const commandLimit = 10 * time.Minute

//go:embed 1.root.json
var embeddedRoot []byte

// Root returns a copy of the embedded first root file of the release list.
func Root() []byte { return bytes.Clone(embeddedRoot) }

// Options are what a test changes about afaktup.
type Options struct {
	Version string
	Source  afaktup.Source // The published releases, if it has no List.
	Limit   time.Duration  // Ten minutes when zero.
}

// Main runs afaktup and returns its process status.
func Main(ctx context.Context, options Options, args []string, stdout, stderr io.Writer) int {
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(options.Limit, commandLimit))
	defer cancel()

	var mode cmdutil.OutputMode

	err := program.Hold(options.Version)
	if err != nil {
		return cmdutil.Exit(err, stderr, mode)
	}

	if options.Source.List == "" {
		options.Source = afaktup.Published(Root())
	}

	notice := func(text string) { _, _ = fmt.Fprintln(stderr, text) }
	// Only a command that needs the environment reads it.
	connect := func() (update.Updater, error) {
		updater, err := afaktup.New(options.Source, os.LookupEnv, notice)
		updater.Own = options.Version

		return updater, errors.Join(err)
	}
	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, Version: cmp.Or(options.Version, "dev"), Getenv: os.Getenv,
		Check:          with(connect, update.Updater.Check),
		Install:        with(connect, update.Updater.Install),
		Update:         with(connect, update.Updater.Update),
		EnableUpdater:  with(connect, update.Updater.EnableUpdater),
		DisableUpdater: with(connect, update.Updater.DisableUpdater),
	})
	cmd.SetArgs(append([]string{}, args...))

	err = cmd.ExecuteContext(ctx)
	// Only the limit ends ctx this way. After an interruption, it says canceled.
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("afaktup stopped after ten minutes: %w", err)
	}

	return cmdutil.Exit(err, stderr, mode)
}

func with[T any](
	connect func() (update.Updater, error), call func(update.Updater, context.Context) (T, error),
) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) {
		updater, err := connect()
		if err != nil {
			var zero T

			return zero, errors.Join(err)
		}

		return call(updater, ctx)
	}
}
