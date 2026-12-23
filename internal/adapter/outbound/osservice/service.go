// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package osservice installs programs as services of the current user, under the
// service manager of the operating system. Only Linux, with systemd user units,
// has an implementation.
package osservice

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// ErrForeign reports a service of the same name that this package didn't write.
var ErrForeign = errors.New("a service that afaktup didn't write has this name")

// ErrNotInstalled reports a service that was never enabled.
var ErrNotInstalled = errors.New("the service isn't installed")

// ErrNoLinger reports that the user's services stop at logout. Enable returns it,
// with the command for an administrator, after it has enabled the service.
var ErrNoLinger = errors.New("the service stops at logout until an administrator runs")

// ErrDefinition reports a name or a definition that no service can have.
var ErrDefinition = errors.New("bad service definition")

// Definition says how one service runs.
type Definition struct {
	Name            string
	Command         []string // The program, as an absolute path, and its arguments.
	EnvironmentFile string   // Optional, and an absolute path.
	StopTimeout     time.Duration
}

var names = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)

func checkName(name string) error {
	if !names.MatchString(name) {
		return fmt.Errorf("%w: the name %q may hold only A-Z, 0-9 and ._-", ErrDefinition, name)
	}

	return nil
}

func (d *Definition) check() error {
	text := d.EnvironmentFile + strings.Join(d.Command, "")

	switch {
	case len(d.Command) == 0 || !filepath.IsAbs(d.Command[0]):
		return fmt.Errorf("%w: the command needs an absolute path", ErrDefinition)
	case d.EnvironmentFile != "" && !filepath.IsAbs(d.EnvironmentFile):
		return fmt.Errorf("%w: the environment file needs an absolute path", ErrDefinition)
	case strings.ContainsFunc(text, unicode.IsControl):
		return fmt.Errorf("%w: it holds a control character", ErrDefinition)
	case d.StopTimeout <= 0:
		return fmt.Errorf("%w: it has no stop timeout", ErrDefinition)
	}

	return checkName(d.Name)
}
