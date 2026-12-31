// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package service_test

import (
	"context"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/service"
)

const (
	unit  = "user/afakt-updater.service"
	timer = "user/afakt-updater.timer"
	echo  = "/bin/echo"
)

func job(args ...string) service.Job {
	return service.Job{Name: "updater", Command: args, Every: time.Second / 2}
}

func require(t *testing.T, ok bool, detail ...any) {
	t.Helper()

	if !ok {
		t.Fatal(detail...)
	}
}

// The driver of this system is systemd's, which can't control a job's process.
func TestNew(t *testing.T) {
	t.Parallel()

	driver := service.New()
	require(t, driver.Run != nil && driver.Prefix == "afakt-", driver.Prefix)

	_, err := driver.Process(t.Context(), "updater")
	require(t, errors.Is(err, errors.ErrUnsupported), err)
}

func TestForeignUnitStays(t *testing.T) {
	t.Parallel()

	for _, path := range []string{unit, timer} {
		driver, host := fixture(t)
		require(t, os.Mkdir(filepath.Join(host.dir, "user"), 0o700) == nil, "create user folder")
		fullPath := filepath.Join(host.dir, path)
		require(t, os.WriteFile(fullPath, []byte("foreign"), 0o600) == nil, path)

		_, enableErr := driver.Enable(t.Context(), job("/bin/true"))
		stopErr := driver.Disable(t.Context(), "updater")
		require(t, enableErr != nil && stopErr != nil && host.read(path) == "foreign", path)
	}
}

func TestNoSystemd(t *testing.T) {
	t.Setenv("PATH", t.TempDir())

	driver := service.NewSystemd()
	_, err := driver.Enable(t.Context(), job("/bin/true"))
	require(t, errors.Is(err, errors.ErrUnsupported), err)

	driver.Run = func(context.Context, string, ...string) (string, error) {
		return "System has not been booted with systemd", os.ErrInvalid
	}
	_, err = driver.Enable(t.Context(), job("/bin/true"))
	require(t, errors.Is(err, errors.ErrUnsupported), err)
	require(t, strings.Contains(err.Error(), "/etc/wsl.conf"), err)
}

func TestUnitFolder(t *testing.T) {
	driver, host := fixture(t)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(host.dir, "shell"))

	_, err := driver.Enable(t.Context(), job("/bin/true"))
	require(t, err == nil && host.read(unit) != "" && host.read(timer) != "", err)
}

func TestRenderAndEscaping(t *testing.T) {
	t.Parallel()
	driver, host := fixture(t)

	_, err := driver.Enable(t.Context(), job(echo, `one "\" $HOME %h`))
	want := `ExecStart="/bin/echo" "one \"\\\" $$HOME %%h"`
	require(t, err == nil && strings.Contains(host.unit, want), host.unit, err)
	require(t, strings.Contains(host.timer, "OnUnitInactiveSec=1s"), host.timer)

	for _, args := range [][]string{nil, {echo, "\n"}, {echo, "\r"}, {echo, "\x00"}} {
		_, err := driver.Enable(t.Context(), job(args...))
		require(t, err != nil && host.active, "invalid command", args, err)
	}
}

func TestDataHome(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", "")
	driver, host := fixture(t)

	for _, data := range []string{"", "relative", `/a b/"\$d/%h`} {
		t.Setenv("XDG_DATA_HOME", data)
		_, err := driver.Enable(t.Context(), job("/bin/true"))
		_, line, present := strings.Cut(host.unit, "Environment=")
		valid := !present || line == `"XDG_DATA_HOME=/a b/\"\\$d/%%h"`+"\n"
		require(t, err == nil && present == filepath.IsAbs(data) && valid, host.unit, err)
	}
}

func TestNoLinger(t *testing.T) {
	t.Parallel()
	driver, host := fixture(t)

	for _, fault := range []error{nil, os.ErrInvalid} {
		host.linger, host.lingerErr = "no", fault
		note, err := driver.Enable(t.Context(), job("/bin/true"))
		help := fault != nil || strings.Contains(note, "loginctl enable-linger")
		require(t, err == nil && !host.badLogin && note != "" && help, fault, note, err)
	}
}

type systemd struct {
	dir             string
	unit, timer     string
	enabled, active bool
	fail            int
	linger          string
	lingerErr       error
	badLogin        bool
}

func fixture(t *testing.T) (service.Systemd, *systemd) {
	t.Helper()

	host := new(systemd)
	host.dir, host.linger = t.TempDir(), "yes"
	driver := service.NewSystemd()
	driver.Run = host.run

	return driver, host
}

func (m *systemd) read(path string) string {
	data, _ := fs.ReadFile(os.DirFS(m.dir), path)

	return string(data)
}

func (m *systemd) run(_ context.Context, program string, args ...string) (string, error) {
	command := strings.Join(args, " ")

	if program == "loginctl" {
		want := "show-user " + strconv.Itoa(os.Getuid()) + " --property=Linger --value"
		m.badLogin = command != want

		return m.linger, m.lingerErr
	}

	m.fail--
	if m.fail == 0 {
		return "", os.ErrInvalid
	}

	switch command {
	case "--user show --property=UnitPath --value":
		dir := m.dir

		return filepath.Join(dir, "user.control") + " " + filepath.Join(dir, "user"), nil
	case "--user show --property=LoadState,UnitFileState,ActiveState afakt-updater.timer":
		if m.active && m.enabled {
			return "ActiveState=active\nUnitFileState=enabled\nLoadState=loaded", nil
		}

		return "LoadState=not-found", nil
	case "--user stop afakt-updater.timer afakt-updater.service",
		"--user restart afakt-updater.timer":
		m.active = strings.Contains(command, "restart")
	case "--user daemon-reload":
		m.unit, m.timer = m.read(unit), m.read(timer)
	case "--user enable afakt-updater.timer", "--user disable afakt-updater.timer":
		m.enabled = strings.HasPrefix(command, "--user enable")
	}

	return "", nil
}

func TestAnyOrder(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(check *rapid.T) {
		driver, host := fixture(t)

		for range rapid.IntRange(1, 15).Draw(check, "steps") {
			cmd := rapid.SampledFrom([]string{"", "/bin/true", "/bin/false"}).Draw(check, "cmd")
			fault := rapid.IntRange(0, 5).Draw(check, "failing call")
			host.fail = fault

			err := change(t.Context(), driver, cmd)
			if err != nil {
				if host.active && fault > 2 {
					check.Fatal("a failed change started a job")
				}

				err = change(t.Context(), driver, cmd)
			}

			host.fail = 0

			on, statusErr := driver.Enabled(t.Context(), "updater")
			if err != nil || statusErr != nil || !host.matches(on, cmd) {
				check.Fatalf("command %q: enable %t, change %v, status %v", cmd, on, err, statusErr)
			}
		}
	})
}

func change(ctx context.Context, driver service.Systemd, command string) error {
	if command == "" {
		return errors.Join(driver.Disable(ctx, "updater"))
	}

	_, err := driver.Enable(ctx, job(command))

	return errors.Join(err)
}

func (m *systemd) matches(enabled bool, command string) bool {
	onDisk := m.unit == m.read(unit) && m.timer == m.read(timer)
	state := m.active == enabled && m.enabled == enabled

	content := m.unit == "" && m.timer == ""
	if command != "" {
		content = m.timer != "" && strings.Contains(m.unit, command)
	}

	return onDisk && content && state && enabled == (command != "")
}

// With the real user manager, the last definition runs at once and again at its
// interval, and Disable removes both files. The log shows what the manager had.
func TestSystemd(t *testing.T) {
	t.Parallel()

	driver := service.NewSystemd()
	driver.Prefix = "afakt-test-" + strings.ToLower(rand.Text()) + "-"

	_, err := driver.Run(t.Context(), "systemctl", "--user", "show-environment")
	if err != nil {
		t.Skip("no user manager answers:", err)
	}

	folder := t.TempDir()
	first, last := filepath.Join(folder, "first"), filepath.Join(folder, "last")
	timer := driver.Prefix + "updater.timer"

	t.Cleanup(func() {
		err := driver.Disable(context.WithoutCancel(t.Context()), "updater")
		if err != nil {
			t.Error(err)
		}
	})

	for _, out := range []string{first, last} {
		command := []string{"/bin/sh", "-c", `echo ran >>"$0"`, out}

		_, err = driver.Enable(t.Context(), service.Job{
			Name: "updater", Command: command, Every: 10 * time.Second,
		})
		require(t, err == nil, err)
	}

	enabled, err := driver.Enabled(t.Context(), "updater")
	require(t, err == nil && enabled, enabled, err)
	expectRuns(t, first, last)

	files := unitFiles(t, driver, timer)
	require(t, len(files) == 2, files)

	for _, path := range files {
		t.Logf("%s:\n%s", path, read(path))
	}

	t.Log(timers(t, driver))

	err = driver.Disable(t.Context(), "updater")
	require(t, err == nil, err)

	enabled, err = driver.Enabled(t.Context(), "updater")
	require(t, err == nil && !enabled, enabled, err)

	for _, path := range files {
		_, err = os.Lstat(path)
		require(t, errors.Is(err, os.ErrNotExist), path, err)
	}

	left := timers(t, driver)
	require(t, !strings.Contains(left, driver.Prefix), left)
	t.Log("after Disable:\n" + left)
}

// unitFiles returns the paths of the job's two units, as the user manager has them.
func unitFiles(t *testing.T, driver service.Systemd, timer string) []string {
	t.Helper()

	unit := strings.TrimSuffix(timer, ".timer") + ".service"

	out, err := driver.Run(t.Context(), "systemctl", "--user", "show",
		"--property=FragmentPath", "--value", timer, unit)
	require(t, err == nil, err)

	return strings.Fields(out)
}

// timers returns the list of the test's own timers.
func timers(t *testing.T, driver service.Systemd) string {
	t.Helper()

	out, err := driver.Run(t.Context(), "systemctl", "--user", "list-timers", "--all",
		"--no-pager", driver.Prefix+"*")
	require(t, err == nil, err)

	return out
}
