// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package service lets the system run a program of the current user at an
// interval, and restart it. Each system has its driver in a file of its own, and
// [New] returns the one of the present system.
package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Job is a program that runs at an interval, one run at a time.
type Job struct {
	Name    string   // Lowercase letters.
	Command []string // The program, as an absolute path, and its arguments.
	Every   time.Duration
}

// Driver is one system's service manager.
type Driver interface {
	// Enable makes the job run now, and at its interval whenever the user is signed
	// in. It replaces the job's earlier definition. The note says what a person has
	// to know or do, such as signing in first.
	Enable(ctx context.Context, job Job) (note string, err error)
	// Disable stops the job and deletes its definition. It succeeds without one.
	Disable(ctx context.Context, name string) error
	// Enabled reports whether the service manager knows the job.
	Enabled(ctx context.Context, name string) (bool, error)
	// Process returns the ID of the job's process, or 0 if none runs. It fails if it can't
	// tell.
	Process(ctx context.Context, name string) (int, error)
	// Restart ends the job's process, by force if it doesn't end by itself, and
	// starts a new one. That can take as long as the job may take to end.
	Restart(ctx context.Context, name string) error
	// RequestDump asks the process with this ID for a dump of its stacks. It fails if that
	// isn't the job's, because the request ends a process that doesn't expect it.
	RequestDump(ctx context.Context, name string, pid int) error
}

// Unsupported is the driver of a system without one.
type Unsupported struct{}

// Enable implements [Driver].
func (Unsupported) Enable(context.Context, Job) (string, error) { return "", errSystem }

// Disable implements [Driver].
func (Unsupported) Disable(context.Context, string) error { return errSystem }

// Enabled implements [Driver].
func (Unsupported) Enabled(context.Context, string) (bool, error) { return false, errSystem }

// Process implements [Driver].
func (Unsupported) Process(context.Context, string) (int, error) { return 0, errControl }

// Restart implements [Driver].
func (Unsupported) Restart(context.Context, string) error { return errControl }

// RequestDump implements [Driver].
func (Unsupported) RequestDump(context.Context, string, int) error { return errControl }

var errSystem = fmt.Errorf(
	"afaktup can't run by itself on this system yet: %w",
	errors.ErrUnsupported,
)

var errControl = fmt.Errorf("afakt can't control a service here yet: %w", errors.ErrUnsupported)

// Marker is a line in each definition. A file without it is somebody else's.
const Marker = "Written by afaktup. Changes here are lost."

var errForeign = errors.New("afaktup didn't write this file, so it stays: delete it first")

// Ours fails for a definition at path that afaktup didn't write.
func Ours(path string) error {
	content, err := os.ReadFile(path) //nolint:gosec // The driver's own choice.
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	if err == nil && !strings.Contains(string(content), Marker) {
		err = fmt.Errorf("%s: %w", path, errForeign)
	}

	return errors.Join(err)
}

// Run runs one of the system's own programs and returns its output, from both
// streams. The error of a program that fails wraps [*exec.ExitError] and has the
// output, too.
func Run(ctx context.Context, program string, args ...string) (string, error) {
	//nolint:gosec // A driver's own choice.
	output, err := exec.CommandContext(ctx, program, args...).CombinedOutput()
	text := strings.TrimSpace(string(output))

	if err == nil {
		return text, nil
	}

	err = fmt.Errorf("%s: %w", strings.Join(append([]string{program}, args...), " "), err)
	if text != "" {
		err = fmt.Errorf("%w: %s", err, text)
	}

	return text, err
}
