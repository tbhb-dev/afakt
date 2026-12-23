// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package osservice

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"

	"go.tbhb.dev/afakt/internal/support/files"
)

const marker = "# Written by afaktup. Changes here are lost.\n"

// Manager controls the systemd user units of the current user.
type Manager struct {
	folder string
	run    func(ctx context.Context, program string, args ...string) (string, error)
}

// New returns the manager for the current user.
func New() (*Manager, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return nil, fmt.Errorf("find the unit folder: %w", err)
	}

	return &Manager{folder: filepath.Join(config, "systemd", "user"), run: run}, nil
}

// Enable writes the unit and makes it start with the machine. It doesn't start or
// restart the service.
func (m *Manager) Enable(ctx context.Context, definition *Definition) error {
	err := definition.check()
	if err != nil {
		return err
	}

	path, _, err := m.unit(ctx, definition.Name)
	if err != nil {
		return err
	}

	err = os.MkdirAll(m.folder, 0o700) //nolint:mnd // The owner alone.
	if err == nil {
		err = files.Replace(path, []byte(render(definition)))
	}

	if err == nil {
		err = m.systemctl(ctx, "daemon-reload")
	}

	if err == nil {
		err = m.systemctl(ctx, "enable", definition.Name+".service")
	}

	if err != nil {
		return fmt.Errorf("enable %s: %w", definition.Name, err)
	}

	return m.linger(ctx)
}

// Disable stops the service from starting with the machine. It keeps the unit,
// and doesn't stop the service.
func (m *Manager) Disable(ctx context.Context, name string) error {
	_, installed, err := m.unit(ctx, name)
	if err == nil && !installed {
		err = ErrNotInstalled
	}

	if err == nil {
		err = m.systemctl(ctx, "disable", name+".service")
	}

	if err != nil {
		return fmt.Errorf("disable %s: %w", name, err)
	}

	return nil
}

// unit returns where the unit of name belongs and whether it's there. A unit that
// this package didn't write, in any folder that systemd reads, is an error.
func (m *Manager) unit(ctx context.Context, name string) (string, bool, error) {
	err := checkName(name)
	if err != nil {
		return "", false, err
	}

	path := filepath.Join(m.folder, name+".service")

	loaded, err := m.run(ctx, "systemctl", "--user", "show", "--property=FragmentPath",
		"--value", name+".service")
	if err != nil {
		return "", false, err
	}

	if loaded = strings.TrimSpace(loaded); loaded != "" && loaded != path {
		return "", false, fmt.Errorf("%w: %s", ErrForeign, loaded)
	}

	content, err := os.ReadFile(path) //nolint:gosec // The name is checked.
	if errors.Is(err, fs.ErrNotExist) {
		return path, false, nil
	}

	if err == nil && !bytes.HasPrefix(content, []byte(marker)) {
		err = fmt.Errorf("%w: %s", ErrForeign, path)
	}

	return path, err == nil, err
}

func (m *Manager) systemctl(ctx context.Context, args ...string) error {
	_, err := m.run(ctx, "systemctl", append([]string{"--user"}, args...)...)

	return err
}

func (m *Manager) linger(ctx context.Context) error {
	current, err := user.Current()
	if err != nil {
		return fmt.Errorf("check linger: %w", err)
	}

	output, err := m.run(ctx, "loginctl", "show-user", current.Username,
		"--property=Linger", "--value")
	if err != nil {
		return fmt.Errorf("check linger: %w", err)
	}

	if strings.TrimSpace(output) != "yes" {
		return fmt.Errorf("%w: sudo loginctl enable-linger %s", ErrNoLinger, current.Username)
	}

	return nil
}

// systemd reads glob patterns in EnvironmentFile.
var globs = regexp.MustCompile(`[\\*?\[]`)

// render writes the unit. The shell only runs the command in its own place:
// systemd refuses a program path with a quote in it, and the colon keeps it from
// reading variables in the arguments.
func render(definition *Definition) string {
	specifiers := strings.NewReplacer("%", "%%")
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%")
	command := make([]string, 1, 1+len(definition.Command))
	command[0] = `:/bin/sh -c "exec \"$0\" \"$@\""`

	for _, argument := range definition.Command {
		command = append(command, `"`+quote.Replace(argument)+`"`)
	}

	environment := ""
	if definition.EnvironmentFile != "" {
		environment = "EnvironmentFile=" +
			specifiers.Replace(globs.ReplaceAllString(definition.EnvironmentFile, `\$0`)) + "\n"
	}

	// KillMode=process leaves the VMs that a worker started when it ends.
	return marker + fmt.Sprintf(`
[Unit]
Description=%[1]s
StartLimitIntervalSec=0

[Service]
Type=exec
ExecStart=%[2]s
%[3]sRestart=always
RestartSec=10s
TimeoutStopSec=%[4]dms
KillMode=process
StandardOutput=journal
StandardError=journal
SyslogIdentifier=%[1]s
NoNewPrivileges=yes
PrivateTmp=yes
ProtectSystem=strict

[Install]
WantedBy=default.target
`, definition.Name, strings.Join(command, " "), environment, definition.StopTimeout.Milliseconds())
}

func run(ctx context.Context, program string, args ...string) (string, error) {
	command := exec.CommandContext(ctx, program, args...) //nolint:gosec // The package chooses it.

	output, err := command.CombinedOutput()
	if err != nil {
		return string(output), fmt.Errorf("%s: %w: %s", program, err, bytes.TrimSpace(output))
	}

	return string(output), nil
}
