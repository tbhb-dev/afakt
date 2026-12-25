// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package service runs jobs as LaunchAgents of the current user.
package service

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/driver/service"
	"go.tbhb.dev/afakt/internal/support/files"
)

const (
	launchctl = "/bin/launchctl"
	unloading = 10 * time.Second       // How long a job may take to end.
	polling   = 100 * time.Millisecond // How often to ask whether it has ended.

	// The statuses of launchctl for a job that it doesn't know, and for a user who
	// isn't signed in at the screen. Another user may be.
	unknownJob, noSession = 113, 125
)

// The sessions that a job can run in. A test takes Background, which needs no
// login at the screen.
const (
	Aqua       = "Aqua"
	Background = "Background"
)

// Tells the errortype analyzer how ExitError is used.
var _ error = (*exec.ExitError)(nil)

var (
	errNoSession = errors.New("you aren't signed in at the screen, so your jobs don't run")
	errStillRuns = fmt.Errorf("its last run hasn't ended after %s: try again later", unloading)
)

// runs finds the process in what launchctl prints about a job, one tab deep.
var runs = regexp.MustCompile(`(?m)^\tpid = (\d+)$`)

// Driver implements [service.Driver].
type Driver struct {
	Run     func(ctx context.Context, program string, args ...string) (string, error)
	Session string // Aqua or Background.
	Prefix  string // What a job's label starts with. A test has its own.
}

// New returns the driver for the current user.
func New() Driver { return Driver{Run: service.Run, Session: Aqua, Prefix: "dev.afakt."} }

// Enable implements [service.Driver].
func (d Driver) Enable(ctx context.Context, job service.Job) (string, error) {
	const shared = 0o755

	path, err := d.definition(job.Name)
	if err == nil {
		//nolint:gosec // Other programs share this folder.
		err = os.MkdirAll(filepath.Dir(path), shared)
	}

	if err == nil {
		err = d.unload(ctx, job.Name)
	}

	if err == nil {
		err = files.Replace(path, []byte(d.render(job)))
	}

	if err == nil {
		_, err = d.Run(ctx, launchctl, "bootstrap", d.domain(), path)
	}

	if status(err) == noSession {
		return job.Name + " starts when you next sign in at the screen", nil
	}

	if err != nil {
		return "", fmt.Errorf("enable %s: %w", job.Name, err)
	}

	return "", nil
}

// Disable implements [service.Driver].
func (d Driver) Disable(ctx context.Context, name string) error {
	path, err := d.definition(name)
	if err == nil {
		err = d.unload(ctx, name)
	}

	if err == nil {
		err = os.Remove(path)
	}

	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("disable %s: %w", name, err)
	}

	return nil
}

// Enabled implements [service.Driver].
func (d Driver) Enabled(ctx context.Context, name string) (bool, error) {
	_, err := d.Run(ctx, launchctl, "print", d.target(name))

	switch status(err) {
	case unknownJob:
		return false, nil
	case noSession:
		return false, errNoSession
	default:
		return err == nil, err
	}
}

// Process implements [service.Driver].
func (d Driver) Process(ctx context.Context, name string) (int, error) {
	about, err := d.Run(ctx, launchctl, "print", d.target(name))

	found := runs.FindStringSubmatch(about)
	if err != nil || found == nil {
		return 0, err
	}

	return strconv.Atoi(found[1]) //nolint:wrapcheck // Only digits.
}

// Restart implements [service.Driver].
func (d Driver) Restart(ctx context.Context, name string) error {
	_, err := d.Run(ctx, launchctl, "kickstart", "-k", d.target(name))

	return err
}

// Signal implements [service.Driver].
func (d Driver) Signal(ctx context.Context, name, signal string) error {
	_, err := d.Run(ctx, launchctl, "kill", signal, d.target(name))

	return err
}

// unload ends the job, and waits until launchd has forgotten it: launchd refuses to
// load the job again before that.
func (d Driver) unload(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeoutCause(ctx, unloading, errStillRuns)
	defer cancel()

	// It fails for a job that isn't loaded.
	_, _ = d.Run(ctx, launchctl, "bootout", d.target(name))

	for {
		loaded, err := d.Enabled(ctx, name)

		switch {
		case errors.Is(err, errNoSession), err == nil && !loaded:
			return nil
		case ctx.Err() != nil:
			return fmt.Errorf("end it: %w", context.Cause(ctx))
		case err != nil:
			return err
		}

		select {
		case <-ctx.Done():
		case <-time.After(polling):
		}
	}
}

func (d Driver) domain() string {
	if d.Session == Background {
		return "user/" + strconv.Itoa(os.Getuid())
	}

	return "gui/" + strconv.Itoa(os.Getuid())
}

func (d Driver) target(name string) string { return d.domain() + "/" + d.Prefix + name }

func status(err error) int {
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}

	return 0
}

// definition returns the path of the job's file, unless somebody else wrote it.
func (d Driver) definition(name string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find the LaunchAgents: %w", err)
	}

	path := filepath.Join(home, "Library", "LaunchAgents", d.Prefix+name+".plist")

	return path, errors.Join(service.Ours(path))
}

func (d Driver) render(job service.Job) string {
	var arguments bytes.Buffer

	for _, argument := range job.Command {
		arguments.WriteString("\n    <string>")

		_ = xml.EscapeText(&arguments, []byte(argument)) // A buffer takes everything.

		arguments.WriteString("</string>")
	}

	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<!-- %s -->
<plist version="1.0">
<dict>
  <key>Label</key> <string>%s</string>
  <key>ProgramArguments</key>
  <array>%s
  </array>
  <key>RunAtLoad</key> <true/>
  <key>StartInterval</key> <integer>%d</integer>
  <key>ProcessType</key> <string>Background</string>
  <key>LimitLoadToSessionType</key> <string>%s</string>
</dict>
</plist>
`, service.Marker, d.Prefix+job.Name, arguments.String(), int(job.Every.Seconds()), d.Session)
}
