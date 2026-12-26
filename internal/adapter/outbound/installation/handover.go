// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/support/process"
)

const (
	handOverLimit = 3 * time.Minute
	handOverGrace = 10 * time.Second // Between the request to end and the kill.
	// launchd kills a job 5 seconds after it asked it to end. So a run that's told
	// to end has less time for the program that it started.
	stopGrace = 3 * time.Second
)

// HandOver runs "afaktup update" of version, with both of its outputs going to
// output. It isn't a trial: that program changes the installation.
//
// After three minutes, or when ctx ends, the program gets the request to end, so
// that it can end a trial of its own, which has a process group of its own. Ten
// seconds later its group gets killed, or three seconds after ctx ended.
func (i Installation) HandOver(ctx context.Context, version string, output *os.File) error {
	limited, cancel := context.WithTimeout(ctx, handOverLimit)
	defer cancel()

	path := filepath.Join(i.Folder(version), i.driver.Executable("afaktup"))

	command := exec.CommandContext(limited, path, "update") //nolint:gosec // A verified release.

	command.Stdout, command.Stderr = output, output
	process.Group(command)

	over, asked := make(chan struct{}), false

	command.Cancel = func() error {
		asked = true

		go killLater(ctx, over, command.Process.Pid)

		return process.Terminate(command.Process)
	}

	err := command.Run()

	close(over)

	// What the program left in its group goes, too.
	if asked {
		_ = process.KillGroup(command.Process.Pid)
	}

	if limited.Err() != nil {
		err = errors.Join(limited.Err(), err)
	}

	if err != nil {
		return fmt.Errorf("afaktup update of %s: %w", version, err)
	}

	return nil
}

// killLater kills the group of pid if its program doesn't end in time. ctx is the
// caller's, without the limit of the hand-over.
func killLater(ctx context.Context, over <-chan struct{}, pid int) {
	limit := time.After(handOverGrace)

	select {
	case <-over:
		return
	case <-limit:
	case <-ctx.Done():
		select {
		case <-over:
			return
		case <-limit:
		case <-time.After(stopGrace):
		}
	}

	_ = process.KillGroup(pid)
}
