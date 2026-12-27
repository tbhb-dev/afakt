//go:build !android

// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package service schedules jobs with the current user's systemd manager.
package service

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"go.tbhb.dev/afakt/internal/driver/service"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

const (
	systemctl = "systemctl"
	private   = 0o700
)

// ErrNamedWorker explains why Linux won't start a named worker.
var ErrNamedWorker = errors.New("named workers need macOS for now")

var _ error = (*exec.ExitError)(nil)

var (
	errNoBus = errors.New("can't reach systemd's user manager: sign in or enable lingering")
	errJob   = errors.New("use an absolute command, a positive interval, and no CR, LF, or NUL")
)

// Driver implements [service.Driver].
type Driver struct {
	service.Unsupported

	Run    func(ctx context.Context, program string, args ...string) (string, error)
	Prefix string
}

// New returns the driver for the current user.
func New() Driver { return Driver{Unsupported: service.Unsupported{}, Run: run, Prefix: "afakt-"} }

// Enable implements [service.Driver].
func (d Driver) Enable(ctx context.Context, job service.Job) (string, error) {
	timer, unit, err := d.paths(ctx, job.Name)
	if err != nil {
		return "", err
	}

	unitText, timerText, err := render(job)
	if err == nil {
		_, err = d.system(ctx, "stop", filepath.Base(timer), filepath.Base(unit))
	}

	if err != nil {
		return "", err
	}

	err = os.MkdirAll(filepath.Dir(unit), private)
	if err == nil {
		err = errors.Join(atomicfile.Replace(unit, unitText), atomicfile.Replace(timer, timerText))
	}

	if err != nil {
		return "", fmt.Errorf("write user units: %w", err)
	}

	timerName := filepath.Base(timer)
	for _, args := range [][]string{{"daemon-reload"}, {"enable", timerName}, {"restart", timerName}} {
		_, err = d.system(ctx, args[0], args[1:]...)
		if err != nil {
			return "", err
		}
	}

	return d.linger(ctx, job.Name), nil
}

// Disable implements [service.Driver].
func (d Driver) Disable(ctx context.Context, name string) error {
	timer, unit, err := d.paths(ctx, name)
	if err == nil {
		_, err = d.system(ctx, "stop", filepath.Base(timer), filepath.Base(unit))
	}

	if err != nil {
		return err
	}

	_, err = os.Lstat(timer)
	if err == nil {
		_, err = d.system(ctx, "disable", filepath.Base(timer))
	}

	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("disable %s: %w", name, err)
	}

	removeErr := errors.Join(remove(timer), remove(unit))

	_, err = d.system(ctx, "daemon-reload")
	if err == nil {
		_, _ = d.system(ctx, "reset-failed", filepath.Base(timer), filepath.Base(unit))
	}

	return errors.Join(removeErr, err)
}

// Enabled implements [service.Driver].
func (d Driver) Enabled(ctx context.Context, name string) (bool, error) {
	props := "--property=LoadState,UnitFileState,ActiveState"
	out, err := d.system(ctx, "show", props, d.Prefix+name+".timer")
	lines := strings.Split(out, "\n")
	loaded := slices.Contains(lines, "LoadState=loaded")
	enabled := slices.Contains(lines, "UnitFileState=enabled")

	return loaded && enabled && slices.Contains(lines, "ActiveState=active"), err
}

func run(ctx context.Context, program string, args ...string) (string, error) {
	if program == systemctl && os.Getenv("XDG_RUNTIME_DIR") == "" &&
		os.Getenv("DBUS_SESSION_BUS_ADDRESS") == "" {
		uid := os.Getuid()
		dir := filepath.Join("/run/user", strconv.Itoa(uid))

		var bus syscall.Stat_t

		err := syscall.Lstat(filepath.Join(dir, "bus"), &bus)
		path, lookupErr := exec.LookPath(systemctl)

		if lookupErr == nil && err == nil && bus.Mode&syscall.S_IFMT == syscall.S_IFSOCK &&
			int(bus.Uid) == uid {
			args = append([]string{"XDG_RUNTIME_DIR=" + dir, path}, args...)
			program = "/usr/bin/env"
		}
	}

	out, err := service.Run(ctx, program, args...)

	return out, errors.Join(err)
}

func (d Driver) system(ctx context.Context, command string, args ...string) (string, error) {
	out, err := d.Run(ctx, systemctl, append([]string{"--user", command}, args...)...)
	exit, _ := errors.AsType[*exec.ExitError](err)

	switch {
	case err == nil, command == "stop" && exit != nil && exit.ExitCode() == 5:
		return out, nil
	case errors.Is(err, exec.ErrNotFound), strings.Contains(out, "not been booted with systemd"):
		return "", fmt.Errorf("systemd unavailable (WSL: /etc/wsl.conf): %w", errors.ErrUnsupported)
	case strings.Contains(out, "Failed to connect") && strings.Contains(out, "bus"):
		return "", errNoBus
	default:
		return out, err
	}
}

func (d Driver) paths(ctx context.Context, name string) (string, string, error) {
	out, err := d.system(ctx, "show", "--property=UnitPath", "--value")
	if err != nil {
		return "", "", err
	}

	for dir := range strings.FieldsSeq(out) {
		if filepath.IsAbs(dir) && filepath.Base(dir) == "user" {
			base := filepath.Join(dir, d.Prefix+name)
			timer, unit := base+".timer", base+".service"

			return timer, unit, errors.Join(checkUnit(timer), checkUnit(unit))
		}
	}

	return "", "", fmt.Errorf("find systemd user unit folder: %w", os.ErrNotExist)
}

func checkUnit(path string) error {
	info, err := os.Lstat(path)
	if err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s: %w", path, os.ErrInvalid)
	}

	return errors.Join(service.Ours(path))
}

func remove(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return errors.Join(err)
}

func (d Driver) linger(ctx context.Context, name string) string {
	uid := strconv.Itoa(os.Getuid())
	out, err := d.Run(ctx, "loginctl", "show-user", uid, "--property=Linger", "--value")

	switch {
	case err != nil || (out != "yes" && out != "no"):
		return "couldn't check whether " + name + " can run while you're signed out"
	case out == "no":
		return name + " stops at logout. To keep it scheduled, run loginctl enable-linger (use sudo if required)"
	default:
		return ""
	}
}

func render(job service.Job) ([]byte, []byte, error) {
	if len(job.Command) == 0 || !filepath.IsAbs(job.Command[0]) || job.Every <= 0 {
		return nil, nil, errJob
	}

	escape := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "%", "%%")
	command := make([]string, len(job.Command))

	for i, arg := range job.Command {
		if strings.ContainsAny(arg, "\r\n\x00") {
			return nil, nil, errJob
		}

		command[i] = `"` + strings.ReplaceAll(escape.Replace(arg), "$", "$$") + `"`
	}

	header := "# " + service.Marker + "\n"
	unit := header + "[Service]\nType=exec\nRuntimeMaxSec=15min\nTimeoutStopSec=10s\n"
	unit += "ExecStart=" + strings.Join(command, " ") + "\n"

	data := os.Getenv("XDG_DATA_HOME")
	if filepath.IsAbs(data) {
		if strings.ContainsAny(data, "\r\n\x00") {
			return nil, nil, errJob
		}

		unit += "Environment=\"XDG_DATA_HOME=" + escape.Replace(data) + "\"\n"
	}

	seconds := max(1, job.Every/time.Second)
	timer := header + fmt.Sprintf("[Timer]\nOnActiveSec=0\nOnUnitInactiveSec=%ds\n", seconds)
	timer += "AccuracySec=1s\n[Install]\nWantedBy=timers.target\n"

	return []byte(unit), []byte(timer), nil
}
