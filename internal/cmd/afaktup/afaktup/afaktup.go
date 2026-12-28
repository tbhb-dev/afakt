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

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/factory"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/release"
	"go.tbhb.dev/afakt/internal/support/program"
)

const commandLimit = 10 * time.Minute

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

	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, Version: cmp.Or(options.Version, "dev"), Getenv: os.Getenv,
		Check: func(ctx context.Context) (release.Status, error) {
			// Only a command that needs the environment reads it.
			updater, err := afaktup.New(options.Source, os.LookupEnv, notices{stderr})
			if err != nil {
				return release.Status{}, errors.Join(err)
			}

			return updater.Check(ctx)
		},
		Install: func(ctx context.Context) (string, error) {
			updater, err := afaktup.New(options.Source, os.LookupEnv, notices{stderr})
			if err != nil {
				return "", errors.Join(err)
			}

			return updater.Install(ctx)
		},
		Update: func(ctx context.Context) (string, error) {
			updater, err := afaktup.New(options.Source, os.LookupEnv, notices{stderr})
			if err != nil {
				return "", errors.Join(err)
			}

			return updater.Update(ctx)
		},
		EnableUpdater: func(ctx context.Context) (string, error) {
			updater, err := afaktup.New(options.Source, os.LookupEnv, notices{stderr})
			if err != nil {
				return "", errors.Join(err)
			}

			return updater.EnableUpdater(ctx)
		},
		DisableUpdater: func(ctx context.Context) (string, error) {
			updater, err := afaktup.New(options.Source, os.LookupEnv, notices{stderr})
			if err != nil {
				return "", errors.Join(err)
			}

			return updater.DisableUpdater(ctx)
		},
	})
	cmd.SetArgs(append([]string{}, args...))

	return execute(ctx, cmd, args, stderr)
}

func execute(ctx context.Context, cmd *cobra.Command, args []string, stderr io.Writer) int {
	var mode cmdutil.OutputMode

	ran, err := cmd.ExecuteContextC(ctx)
	if _, usage := errors.AsType[*cmdutil.FlagError](err); usage {
		mode = cmdutil.UsageMode(ran, err, args, os.Getenv)
	}

	// Only the limit ends ctx this way. After an interruption, it says canceled.
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		err = fmt.Errorf("afaktup stopped after ten minutes: %w", err)
	}

	return cmdutil.Exit(err, stderr, mode)
}
