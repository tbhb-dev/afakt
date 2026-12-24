// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package service_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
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
	driver.Run = func(context.Context, string, ...string) (string, error) {
		t.Error("it called launchd")

		return "", nil
	}

	err := os.MkdirAll(filepath.Dir(path), 0o700)
	if err == nil {
		err = os.WriteFile(path, []byte("theirs"), 0o600)
	}

	if err != nil {
		t.Fatal(err)
	}

	_, err = driver.Enable(t.Context(), seam.Job{Name: "it", Command: nil, Every: 0})
	if err == nil || driver.Disable(t.Context(), "it") == nil || read(path) != "theirs" {
		t.Errorf("a foreign agent: %v, now %q", err, read(path))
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

	note, err := driver.Enable(
		t.Context(),
		seam.Job{Name: "it", Command: []string{"/a&b"}, Every: 1},
	)
	if err != nil || !strings.Contains(note, "sign in") {
		t.Fatalf("without a session: %q, %v", note, err)
	}

	out, err := seam.Run(
		t.Context(),
		"/usr/bin/plutil",
		"-extract",
		"ProgramArguments.0",
		"raw",
		path,
	)
	if err != nil || out != "/a&b" {
		t.Errorf("the definition: %q, %v", out, err)
	}

	_, err = driver.Enabled(t.Context(), "it")
	if err == nil || !strings.Contains(err.Error(), "nobody is signed in") {
		t.Errorf("its status: %v", err)
	}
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

	path  string        // The only definition that it loads.
	job   string        // The definition of the job that it has, if any.
	takes time.Duration // How long that job runs on after a bootout.
	ends  time.Time     // When it ends, after a bootout.
	fails bool          // It can't say anything about the job.
	entry bool          // Someone called "launchctl enable", which nobody can undo.
}

func (l *launchd) has() bool {
	if !l.ends.IsZero() && !time.Now().Before(l.ends) {
		l.job, l.ends = "", time.Time{}
	}

	return l.job != ""
}

// left returns how long the job still runs if a bootout comes now.
func (l *launchd) left() time.Duration {
	switch {
	case !l.has():
		return 0
	case l.ends.IsZero():
		return l.takes
	default:
		return time.Until(l.ends)
	}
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

// call is one use of the driver.
type call struct {
	Command string        // What Enable gets. Without it, the call is Disable.
	Takes   time.Duration // How long the job that's there runs on.
	Fails   bool          // launchctl can't say anything about the job.
}

func calls() *rapid.Generator[[]call] {
	return rapid.SliceOfN(rapid.Custom(func(run *rapid.T) call {
		return call{
			Command: rapid.SampledFrom([]string{"", "/one", "/two"}).Draw(run, "command"),
			// Never a multiple of the time between two questions.
			Takes: time.Duration(rapid.IntRange(0, 25).Draw(run, "seconds"))*time.Second + poll/2,
			Fails: rapid.IntRange(0, 4).Draw(run, "fails at 0") == 0,
		}
	}), 1, 8)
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
		history := calls().Draw(run, "calls")

		rapid.SyncTest(run, func(run *rapid.T) {
			fake, driver := new(launchd), service.New()
			fake.path, fake.broken, fake.busy, fake.unknown = path, broken, busy, unknown
			driver.Run = fake.run

			for _, next := range history {
				fake.expect(run, driver, next)
				fake.expectEnabled(run, driver)
			}
		})
	})
}

// expect makes the call and looks at what it leaves behind.
func (l *launchd) expect(run *rapid.T, driver service.Driver, next call) {
	run.Helper()

	l.takes, l.fails = next.Takes, next.Fails
	before, left, start := read(l.path), l.left(), time.Now()

	var err error
	if next.Command == "" {
		err = driver.Disable(run.Context(), "it")
	} else {
		_, err = driver.Enable(run.Context(),
			seam.Job{Name: "it", Command: []string{next.Command}, Every: time.Minute})
	}

	took, file := time.Since(start), read(l.path)
	if took > min(limit, left+poll) || (err == nil) != (!next.Fails && left < limit) {
		run.Fatalf("a job that ends in %s: %v after %s", left, err, took)
	}

	if err != nil && file != before {
		run.Fatalf("a failed call left %q instead of %q", file, before)
	}

	if err == nil && !l.settled(file, next.Command) {
		run.Fatalf("%q left %q, and launchd has %q", next.Command, file, l.job)
	}
}

// expectEnabled compares the driver's answer with what launchd has.
func (l *launchd) expectEnabled(run *rapid.T, driver service.Driver) {
	run.Helper()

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
// and Disable forgets it.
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
		note, err := driver.Enable(t.Context(), seam.Job{
			Name: name, Every: 10 * time.Second,
			Command: []string{"/bin/sh", "-c", `echo ran >>"$0"`, out},
		})
		if err != nil || note != "" {
			t.Fatal(note, err)
		}
	}

	expect(t, driver, name, true)
	expectRuns(t, first, last)

	err = driver.Disable(t.Context(), name)
	if err != nil {
		t.Error(err)
	}

	_, err = os.Stat(path)
	if !os.IsNotExist(err) {
		t.Errorf("the definition stays: %v", err)
	}

	expect(t, driver, name, false)
}

// expectRuns waits for two runs of the last definition, which take ten seconds. The
// first one, which it replaced, runs no more.
func expectRuns(t *testing.T, first, last string) {
	t.Helper()

	replaced := runs(first)

	for start := time.Now(); runs(last) < 2 && time.Since(start) < 20*time.Second; {
		// ast-grep-ignore: go-testing-024 -- launchd doesn't say when a program ran.
		time.Sleep(100 * time.Millisecond)
	}

	if runs(last) < 2 || runs(first) != replaced {
		t.Errorf("the job ran %d times, and the replaced one %d times after %d",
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

func expect(t *testing.T, driver service.Driver, name string, want bool) {
	t.Helper()

	enabled, err := driver.Enabled(t.Context(), name)
	if err != nil || enabled != want {
		t.Errorf("enabled: %t, %v; want %t", enabled, err, want)
	}
}
