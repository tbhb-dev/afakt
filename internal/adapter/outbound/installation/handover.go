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
)

// HandOver runs "afaktup update" of version, with both of its outputs going to
// output. It isn't a trial: that program changes the installation.
//
// After three minutes, or when ctx ends, the program gets the request to end, so
// that it can end a trial of its own, which has a process group of its own. Ten
// seconds later its group gets killed.
func (i Installation) HandOver(ctx context.Context, version string, output *os.File) error {
	ctx, cancel := context.WithTimeout(ctx, handOverLimit)
	defer cancel()

	path := filepath.Join(i.Folder(version), i.driver.Executable("afaktup"))

	command := exec.CommandContext(ctx, path, "update") //nolint:gosec // A verified release.

	command.Stdout, command.Stderr = output, output
	process.Group(command)

	var kill *time.Timer

	command.Cancel = func() error {
		pid := command.Process.Pid
		kill = time.AfterFunc(handOverGrace, func() { _ = process.KillGroup(pid) })

		return process.Terminate(command.Process)
	}

	err := command.Run()

	// What the program left in its group goes, too.
	if kill != nil {
		kill.Stop()
		_ = process.KillGroup(command.Process.Pid)
	}

	if ctx.Err() != nil {
		err = errors.Join(ctx.Err(), err)
	}

	if err != nil {
		return fmt.Errorf("afaktup update of %s: %w", version, err)
	}

	return nil
}
