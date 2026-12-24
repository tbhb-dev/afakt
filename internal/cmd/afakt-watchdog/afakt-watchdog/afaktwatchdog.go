// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktwatchdog runs the command line of afakt-watchdog.
package afaktwatchdog

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"go.tbhb.dev/afakt/internal/bootstrap/watchdog"
	"go.tbhb.dev/afakt/internal/support/program"
)

// A check asks the server for 5 seconds at most, and the rest takes far less.
const limit = time.Minute

var errLimit = errors.New("the check didn't end within " + limit.String())

// Main does one check and returns the process status. It returns after a minute even
// if the check hangs, because launchd starts no second one while the first runs. A
// deadline in ctx can't do that: a call that reads or writes a file on a disk that
// doesn't answer never looks at it. The caller has to end the process then, and the
// check with it.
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
		_, _ = fmt.Fprintln(stderr, "error:", err)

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

	return watchdog.Run(ctx, args, stderr) //nolint:wrapcheck // It says what failed.
}
