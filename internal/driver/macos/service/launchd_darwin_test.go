// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package service_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/driver/macos/service"
	seam "go.tbhb.dev/afakt/internal/driver/service"
)

// agent sets a home folder of the test's own, so that no definition gets near
// the user's.
func agent(t *testing.T, label string) string {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)

	return filepath.Join(home, "Library", "LaunchAgents", label+".plist")
}

//nolint:paralleltest // It sets HOME.
func TestForeignAgentStays(t *testing.T) {
	path := agent(t, "dev.afakt.it")
	driver := service.New()
	driver.Run = nil // A call of launchctl panics.

	err := os.MkdirAll(filepath.Dir(path), 0o700)

	err = errors.Join(err, os.WriteFile(path, []byte("theirs"), 0o600))
	if err != nil {
		t.Fatal(err)
	}

	_, err = driver.Enable(t.Context(), seam.Job{Name: "it", Command: nil, Every: 0})
	if err == nil || driver.Disable(t.Context(), "it") == nil || read(path) != "theirs" {
		t.Errorf("a foreign agent: %v, now %q", err, read(path))
	}

	// launchd cuts off a command at a control character, so refuse one without calling launchctl.
	other := filepath.Join(filepath.Dir(path), "dev.afakt.other.plist")

	for _, arg := range []string{"/a\nb", "/a\rb", "/a\x00b", "/a\x7fb"} {
		job := seam.Job{Name: "other", Command: []string{arg}, Every: time.Minute}

		_, err = driver.Enable(t.Context(), job)
		if err == nil || !strings.Contains(err.Error(), "control character") || read(other) != "" {
			t.Errorf("%q: %v, file %q", arg, err, read(other))
		}
	}
}

// Without a login at the screen, the definition waits for the next one.
//
//nolint:paralleltest // It sets HOME.
func TestNoSession(t *testing.T) {
	path := agent(t, "dev.afakt.it")
	driver := service.New()
	noSession := exit(t, 125)
	driver.Run = func(context.Context, string, ...string) (string, error) { return "", noSession }

	job := seam.Job{Name: "it", Command: []string{"/a&b"}, Every: time.Minute}

	note, err := driver.Enable(t.Context(), job)
	if err != nil || !strings.Contains(note, "sign in") {
		t.Fatalf("without a session: %q, %v", note, err)
	}

	extract := []string{"-extract", "ProgramArguments.0", "raw", path}

	out, err := seam.Run(t.Context(), "/usr/bin/plutil", extract...)
	if err != nil || out != "/a&b" {
		t.Errorf("the definition: %q, %v", out, err)
	}

	_, err = driver.Enabled(t.Context(), "it")
	_, processErr := driver.Process(t.Context(), "it")

	for _, err := range []error{err, processErr} {
		if err == nil || !strings.Contains(err.Error(), "aren't signed in") {
			t.Errorf("its status: %v", err)
		}
	}
}

// Whatever launchctl prints: the driver returns a process that it names, or none if the
// job's state says so, or it fails. The seeds have a job of each kind and changed formats.
func FuzzProcess(f *testing.F) {
	stopped := []string{"not running", "spawn scheduled", "spawning", "exited"}

	f.Fuzz(func(t *testing.T, about string) {
		driver, lines := service.New(), strings.Split(about, "\n")
		driver.Run = func(context.Context, string, ...string) (string, error) { return about, nil }

		pid, err := driver.Process(t.Context(), "it")
		named := pid > 0 && slices.Contains(lines, "\tpid = "+strconv.Itoa(pid))
		none := pid == 0 && slices.ContainsFunc(stopped, func(state string) bool {
			return slices.Contains(lines, "\tstate = "+state)
		})

		if (err == nil) != (named || none) {
			t.Errorf("process %d, %v, from %q", pid, err, about)
		}
	})
}

// exit returns the error of a program that ends with this status.
func exit(t *testing.T, status int) error {
	t.Helper()

	//nolint:gosec,wrapcheck // The test's own command, and its error is the result.
	return exec.CommandContext(t.Context(), "/bin/sh", "-c", "exit "+strconv.Itoa(status)).Run()
}

// The driver's limit on waiting, and how often it asks.
const limit, poll = 10 * time.Second, 100 * time.Millisecond

// launchd stands in for the real one, with one job that takes its time to end.
type launchd struct {
	broken, busy, unknown error // What launchctl fails with.

	path, job string        // The only definition that it loads, and the one that it has.
	takes     time.Duration // How long its job runs on after a bootout.
	ends      time.Time     // When it ends, after a bootout.
	fails     bool          // It can't say anything about the job.
	entry     bool          // Someone called "launchctl enable", which nobody can undo.
}

func (l *launchd) has() bool {
	if !l.ends.IsZero() && !time.Now().Before(l.ends) {
		l.job, l.ends = "", time.Time{}
	}

	return l.job != ""
}

// left returns how long the job still runs if a bootout comes now.
func (l *launchd) left() time.Duration {
	if l.has() && l.ends.IsZero() {
		return l.takes
	}

	return max(0, time.Until(l.ends))
}

func (l *launchd) run(ctx context.Context, _ string, args ...string) (string, error) {
	loaded, load := l.has(), slices.Contains(args, "bootstrap")
	l.entry = l.entry || slices.Contains(args, "enable")

	switch {
	case ctx.Err() != nil:
		return "", fmt.Errorf("launchctl: %w", ctx.Err())
	case load && loaded:
		return "", l.busy
	case load:
		l.job = read(l.path)
	case l.fails:
		return "", l.broken
	case !loaded:
		return "", l.unknown
	case slices.Contains(args, "bootout") && l.ends.IsZero():
		l.ends = time.Now().Add(l.takes)
	}

	return "", nil
}

// However long a job takes to end, and whatever came before: a call that succeeds
// leaves launchd with the job that it names, or with none. One that fails leaves the
// definition, so that the next can finish. None waits for more than ten seconds.
//
//nolint:paralleltest // It sets HOME.
func TestAnyOrder(t *testing.T) {
	path := agent(t, "dev.afakt.it")
	broken, busy, unknown := exit(t, 1), exit(t, 5), exit(t, 113)

	rapid.Check(t, func(run *rapid.T) {
		_ = os.Remove(path) // From the case before.

		rapid.SyncTest(run, func(run *rapid.T) {
			fake, driver := new(launchd), service.New()
			fake.path, fake.broken, fake.busy, fake.unknown = path, broken, busy, unknown
			driver.Run = fake.run

			for range rapid.IntRange(1, 8).Draw(run, "calls") {
				fake.expect(run, driver)
				fake.expectEnabled(run, driver)
			}
		})
	})
}

// expect enables or disables the job and looks at what that leaves behind.
func (l *launchd) expect(run *rapid.T, driver service.Driver) {
	command := rapid.SampledFrom([]string{"", "/one", "/two"}).Draw(run, "command, or disable")
	l.fails = rapid.IntRange(0, 4).Draw(run, "launchctl fails at 0") == 0
	// Never a multiple of the time between two questions.
	l.takes = time.Duration(rapid.IntRange(0, 25).Draw(run, "seconds"))*time.Second + poll/2
	before, left, start := read(l.path), l.left(), time.Now()

	var err error
	if command == "" {
		err = driver.Disable(run.Context(), "it")
	} else {
		job := seam.Job{Name: "it", Command: []string{command}, Every: time.Minute}
		_, err = driver.Enable(run.Context(), job)
	}

	took, file := time.Since(start), read(l.path)
	if took > min(limit, left+poll) || (err == nil) != (!l.fails && left < limit) {
		run.Fatalf("a job that ends in %s: %v after %s", left, err, took)
	}

	if (err != nil && file != before) || (err == nil && !l.settled(file, command)) {
		run.Fatalf("%q: %v; the file was %q and is %q, and launchd has %q",
			command, err, before, file, l.job)
	}
}

// expectEnabled compares the driver's answer with what launchd has.
func (l *launchd) expectEnabled(run *rapid.T, driver service.Driver) {
	enabled, err := driver.Enabled(run.Context(), "it")
	if (err != nil) != l.fails || enabled != (err == nil && l.has()) {
		run.Fatalf("enabled: %t, %v; launchd has %q", enabled, err, l.job)
	}
}

// settled says whether launchd has the job from the file, with this command, or
// neither a job nor a file without a command.
func (l *launchd) settled(file, command string) bool {
	return !l.entry && l.job == file && (file == "") == (command == "") &&
		strings.Contains(file, command)
}

// With the real launchd, the last definition runs at once and again at its interval,
// and Disable forgets it. Restart gives a job a new process, even if the old one ignores
// the request to end.
//
//nolint:paralleltest // It sets HOME.
func TestLaunchd(t *testing.T) {
	name, driver := strings.ToLower(rand.Text()), service.New()
	driver.Prefix = "org.example.afakt-test."
	path, folder := agent(t, driver.Prefix+name), t.TempDir()
	first, last := filepath.Join(folder, "first"), filepath.Join(folder, "last")

	_, err := seam.Run(t.Context(), "/bin/launchctl", "print", "gui/"+strconv.Itoa(os.Getuid()))
	if err != nil {
		driver.Session = service.Background
	}

	t.Cleanup(func() {
		err := driver.Disable(context.WithoutCancel(t.Context()), name)
		if err != nil {
			t.Error(err)
		}
	})

	for _, out := range []string{first, last} {
		enable(t, driver, name, 10*time.Second, `echo ran >>"$0"`, out)
	}

	expect(t, driver, name, path, true)
	expectRuns(t, first, last)

	enable(t, driver, name, time.Hour, `trap "" TERM; while :; do sleep 1; done`)
	old := process(t, driver, name, 0)

	err = driver.Restart(t.Context(), name)
	if err != nil {
		t.Error(err)
	}

	expectSignal(t, driver, name, process(t, driver, name, old))

	err = driver.Disable(t.Context(), name)
	if err != nil {
		t.Error(err)
	}

	expect(t, driver, name, path, false)

	_, err = driver.Process(t.Context(), name)
	if err == nil || driver.Restart(t.Context(), name) == nil {
		t.Errorf("a job that launchd doesn't know: %v", err)
	}
}

// enable gives the job a shell script to run.
func enable(
	t *testing.T, driver service.Driver, name string, every time.Duration, script ...string,
) {
	t.Helper()

	command := append([]string{"/bin/sh", "-c"}, script...)

	note, err := driver.Enable(t.Context(), seam.Job{Name: name, Every: every, Command: command})
	if err != nil || note != "" {
		t.Fatal(note, err)
	}
}

// patience is how long a test waits for launchd. A busy Mac can start a job much later than
// it should, so only a real failure takes this long.
const patience = 2 * time.Minute

// process waits for a process of the job that isn't the old one, and returns its ID.
func process(t *testing.T, driver service.Driver, name string, old int) int {
	t.Helper()

	for start := time.Now(); ; {
		pid, err := driver.Process(t.Context(), name)
		if err != nil || time.Since(start) > patience {
			t.Fatalf("process %d after %d: %v", pid, old, err)
		}

		if pid != 0 && pid != old {
			return pid
		}

		// ast-grep-ignore: go-testing-024 -- launchd doesn't say when a process starts.
		time.Sleep(100 * time.Millisecond)
	}
}

// expectSignal ends the job's process with a signal. Any other process gets none: this test
// stands for one that isn't the job's, and it would end.
func expectSignal(t *testing.T, driver service.Driver, name string, pid int) {
	t.Helper()

	start := time.Now()
	other := driver.Signal(t.Context(), name, os.Getpid(), syscall.SIGHUP)
	err := driver.Signal(t.Context(), name, pid, syscall.SIGHUP)

	// For a moment, launchd's own program has the process, and that starts as root.
	for errors.Is(err, os.ErrPermission) && time.Since(start) < patience {
		// ast-grep-ignore: go-testing-024 -- launchd doesn't say when the job has it.
		time.Sleep(100 * time.Millisecond)

		err = driver.Signal(t.Context(), name, pid, syscall.SIGHUP)
	}

	if err != nil || other == nil {
		t.Fatalf("a signal to the job: %v, and to another process: %v", err, other)
	}

	for pid != 0 {
		pid, err = driver.Process(t.Context(), name)
		if err != nil || time.Since(start) > patience {
			t.Fatalf("after the signal: process %d, %v", pid, err)
		}

		// ast-grep-ignore: go-testing-024 -- launchd doesn't say when a process ends.
		time.Sleep(100 * time.Millisecond)
	}

	if driver.Signal(t.Context(), name, pid, syscall.SIGHUP) == nil {
		t.Error("a job without a process got a signal")
	}
}

// expectRuns waits for two runs of the last definition, which take ten seconds. The
// first one, which it replaced, runs no more.
func expectRuns(t *testing.T, first, last string) {
	t.Helper()

	replaced := runs(first)

	for start := time.Now(); runs(last) < 2 && time.Since(start) < patience; {
		// ast-grep-ignore: go-testing-024 -- launchd doesn't say when a program ran.
		time.Sleep(100 * time.Millisecond)
	}

	if runs(last) < 2 || runs(first) != replaced {
		t.Fatalf("the job ran %d times, and the replaced one %d times after %d",
			runs(last), runs(first), replaced)
	}
}

// runs counts the lines that a job has written.
func runs(path string) int {
	return strings.Count(read(path), "\n")
}

// read returns the content of a file, or nothing without one.
func read(path string) string {
	content, _ := os.ReadFile(path) //nolint:gosec // The test's own file.

	return string(content)
}

// expect fails unless launchd knows the job and its definition is there, or neither.
func expect(t *testing.T, driver service.Driver, name, path string, want bool) {
	t.Helper()

	enabled, err := driver.Enabled(t.Context(), name)
	if err != nil || enabled != want || (read(path) != "") != want {
		t.Errorf("enabled: %t, %v; want %t, with the definition %q", enabled, err, want, read(path))
	}
}
