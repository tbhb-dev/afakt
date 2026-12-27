// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktwatchdog runs the command line of afakt-watchdog.
package afaktwatchdog

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
	"go.tbhb.dev/afakt/internal/cmd/afakt-watchdog/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt-watchdog/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/driver/service"
	"go.tbhb.dev/afakt/internal/driver/service/host"
	"go.tbhb.dev/afakt/internal/support/program"
)

// A check asks the server for 5 seconds at most. A restart gets 40 seconds, and the rest
// takes far less.
const limit = time.Minute

// A check logs far fewer lines than this. Once it's done, a slow reader has this long to
// take them, and then as long again to take the error.
const mostLines, lastLines = 16, time.Second

var errLimit = errors.New("the check didn't end within " + limit.String())

// Main does one check and returns the process status. It returns after a minute, or a
// second later, even if the check hangs, because launchd starts no second one while the
// first runs. A deadline in ctx can't do that: a call that reads or writes a file on a
// disk that doesn't answer never looks at it. The caller has to end the process then,
// and the check with it.
func Main(ctx context.Context, version string, args []string, stdout, stderr io.Writer) int {
	ended := make(chan error, 1)

	go func() { ended <- run(ctx, version, args, stdout, stderr) }()

	var err error

	select {
	case err = <-ended:
	case <-time.After(limit):
		err = errLimit
	}

	out, end := newWriter(stderr, 1, lastLines)
	defer end()

	var plain cmdutil.OutputMode // The zero mode reports errors as plain text.

	return cmdutil.Exit(err, out, plain)
}

func run(ctx context.Context, version string, args []string, stdout, stderr io.Writer) error {
	// Without it, afaktup could remove this version during the check.
	err := program.Hold(version)
	if err != nil {
		return err //nolint:wrapcheck // It says what to do.
	}

	//nolint:contextcheck // The check gets ctx from the command, which has it from here.
	cmd := command(factory.Factory{Stdout: stdout, Stderr: stderr, Version: version})
	cmd.SetArgs(args)

	return errors.Join(cmd.ExecuteContext(ctx))
}

func command(deps factory.Factory) *cobra.Command {
	return root.NewCmdRoot(deps, func(ctx context.Context, options factory.Options) error {
		return check(ctx, watchdog.Options(options), deps.Stderr, host.New())
	})
}

// check runs one check. Its log goes to stderr, and nothing waits for somebody to read it,
// because the restart mustn't either.
func check(
	ctx context.Context, options watchdog.Options, stderr io.Writer, services service.Driver,
) error {
	entries, end := newWriter(stderr, mostLines, lastLines)
	defer end()

	log := slog.New(slog.NewJSONHandler(entries, nil)).With("service", "watchdog")

	return errors.Join(watchdog.Run(ctx, options, log, services))
}
