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

	_ "embed"

	"go.tbhb.dev/afakt/internal/app/update"
	"go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/support/program"
)

//go:embed 1.root.json
var embeddedRoot []byte

// Root returns a copy of the embedded first root file of the release list.
func Root() []byte { return bytes.Clone(embeddedRoot) }

// Options are what a test changes about afaktup.
type Options struct {
	Version string
	Source  afaktup.Source // The published releases, if it has no List.
}

// Main runs afaktup and returns its process status.
func Main(ctx context.Context, options Options, args []string, stdout, stderr io.Writer) int {
	var mode cmdutil.OutputMode

	err := program.Hold(options.Version)
	if err != nil {
		return cmdutil.Exit(err, stderr, mode)
	}

	if options.Source.List == "" {
		options.Source = afaktup.Published(Root())
	}

	connect := func() (update.Updater, error) {
		return afaktup.New(options.Source, os.LookupEnv,
			func(text string) { _, _ = fmt.Fprintln(stderr, text) })
	}
	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, Version: cmp.Or(options.Version, "dev"), Getenv: os.Getenv,
		Check:   with(connect, update.Updater.Check),
		Install: with(connect, update.Updater.Install),
	})
	cmd.SetArgs(append([]string{}, args...))

	return cmdutil.Exit(cmd.ExecuteContext(ctx), stderr, mode)
}

// with connects a use case when its command runs, because only then does anything
// read the environment.
func with[T any](
	connect func() (update.Updater, error), use func(update.Updater, context.Context) (T, error),
) func(context.Context) (T, error) {
	return func(ctx context.Context) (T, error) {
		updater, err := connect()
		if err != nil {
			var none T

			return none, errors.Join(err)
		}

		return use(updater, ctx)
	}
}
