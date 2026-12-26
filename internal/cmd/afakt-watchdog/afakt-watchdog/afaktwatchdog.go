// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktwatchdog runs the command line of afakt-watchdog.
package afaktwatchdog

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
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

var (
	errLimit = errors.New("the check didn't end within " + limit.String())
	errUsage = errors.New("it needs --service, --address and --folder, and nothing else")
)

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

	if err != nil {
		out, end := newWriter(stderr, 1, lastLines)
		_, _ = fmt.Fprintln(out, "error:", err)

		end()

		return 1
	}

	return 0
}

func run(ctx context.Context, version string, args []string, stdout, stderr io.Writer) error {
	// Without it, afaktup could remove this version during the check.
	err := program.Hold(version)
	if err != nil {
		return err //nolint:wrapcheck // It says what to do.
	}

	if len(args) == 1 && args[0] == "--version" {
		_, err = fmt.Fprintln(stdout, version)

		return err //nolint:wrapcheck // Nothing to add.
	}

	options, err := parse(args)
	if err != nil {
		return err
	}

	return check(ctx, options, stderr, host.New())
}

// check runs one check. Its log goes to stderr, and nothing waits for somebody to read it,
// because the restart mustn't either.
func check(
	ctx context.Context, options watchdog.Options, stderr io.Writer, services service.Driver,
) error {
	entries, end := newWriter(stderr, mostLines, lastLines)
	defer end()

	log := slog.New(slog.NewJSONHandler(entries, nil)).With("service", "watchdog")

	return watchdog.Run(ctx, options, log, services) //nolint:wrapcheck // It says what failed.
}

func parse(args []string) (watchdog.Options, error) {
	var options watchdog.Options

	flags := flag.NewFlagSet("afakt-watchdog", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // The caller reports the error.

	flags.StringVar(&options.Service, "service", "", "the server's name in the service manager")
	flags.StringVar(&options.Folder, "folder", "", "the folder of the record")
	flags.TextVar(&options.Server, "address", options.Server, "the server's IP address and port")

	err := flags.Parse(args)
	if err != nil {
		return options, fmt.Errorf("read the options: %w", err)
	}

	if options.Service == "" || options.Folder == "" || !options.Server.IsValid() ||
		flags.NArg() > 0 {
		return options, errUsage
	}

	return options, nil
}
