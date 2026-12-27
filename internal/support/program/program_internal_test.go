// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package program

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// The folders of version v1, before and after its cleanup.
const (
	installed = "versions/v1"
	removed   = "staging/" + Removed + "v1"
)

// The errortype analyzer needs this to know how exec.ExitError is used.
var _ error = (*exec.ExitError)(nil)

// played makes a copy of this test stand for the program that Try runs.
const played = "PROGRAM_TEST_PLAYED"

// A copy never runs the tests again. The tests set the variable for themselves
// too, so a copy that wrongly gets their environment also ends here.
func TestMain(m *testing.M) {
	role, copied := os.LookupEnv(played)
	_, trial := os.LookupEnv(onTrial)

	if copied || trial {
		play(role)
	}

	err := os.Setenv(played, "tests")
	if err != nil {
		os.Exit(1)
	}

	os.Exit(m.Run())
}

// play ends the process.
func play(role string) {
	switch role {
	case "answers":
		_, _ = os.Stdout.WriteString(os.Getenv(onTrial) + strings.Join(os.Args[1:], ","))
		_, _ = os.Stderr.WriteString("a warning")

		os.Exit(0)
	case "fails":
		_, _ = os.Stdout.WriteString("some output")
		_, _ = os.Stderr.WriteString("no such option\n\x1b" + strings.Repeat("x", 300))
	case "tries another":
		// The second program would answer.
		_, err := Try(context.Background(), []string{played + "=answers"}, os.Args[0])
		if errors.Is(err, errOnTrial) {
			_, _ = os.Stderr.WriteString("refused")
		}
	case "becomes":
		path, err := Find("other")
		if err == nil {
			//nolint:gosec // Another copy of the test.
			command := exec.CommandContext(context.Background(), path, "--port=0")
			command.Env, command.Stdout = []string{played + "=other"}, os.Stdout
			err = Become(command)
		}

		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			os.Exit(exit.ExitCode()) // Only on Windows.
		}

		_, _ = fmt.Print(err)
	case "other":
		_, _ = fmt.Print(os.Getpid(), " ", os.Args[1:])

		os.Exit(7)
	case "hangs":
		time.Sleep(time.Hour) // An empty select would end at once.
	}

	os.Exit(1)
}

func TestTry(t *testing.T) {
	t.Parallel()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	for role, want := range map[string]struct{ out, reason string }{
		"answers":       {"1--version,v1", ""},
		"fails":         {"some output", `"no such option\n\x1b` + strings.Repeat("x", 184) + `"`},
		"tries another": {"", "refused"},
		"unknown":       {"", "exit status 1"},
	} {
		out, err := Try(t.Context(), []string{played + "=" + role}, self, "--version", "v1")

		_, failed := errors.AsType[*exec.ExitError](err)
		if out != want.out || failed != (want.reason != "") ||
			failed && !strings.Contains(err.Error(), want.reason) {
			t.Errorf("%s: %q, %v", role, out, err)
		}
	}
}

// The caller's shorter deadline stands for Try's own. It needs a real program, so
// it takes real time.
func TestTryEndsProgram(t *testing.T) {
	t.Parallel()

	self, selfErr := os.Executable()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	_, err := Try(ctx, []string{played + "=hangs"}, self)

	_, ran := errors.AsType[*exec.ExitError](err)
	if selfErr != nil || !ran || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a program that hangs: %v, %v", err, selfErr)
	}
}

// A program that a link led to becomes the one beside it, and not beside the link.
func TestBecome(t *testing.T) {
	t.Parallel()

	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	self, selfErr := Find(name) // This test is beside itself, too.
	content, readErr := os.ReadFile(filepath.Clean(self))
	folder, folderErr := filepath.EvalSymlinks(t.TempDir()) // As the program reports it.
	first, other := filepath.Join(folder, "first"), filepath.Join(folder, "other")
	link := filepath.Join(t.TempDir(), "link")

	windows := strings.HasSuffix(self, ".exe")
	if windows { // It lets only some people make links.
		first, other, link = first+".exe", other+".EXE", first+".exe"
	}

	//nolint:gosec // A program has to be executable.
	err := errors.Join(selfErr, readErr, folderErr, os.WriteFile(first, content, 0o700))
	if !windows {
		err = errors.Join(err, os.Symlink(first, link))
	}

	// check runs the first program, which prints its answer and ends with status.
	check := func(status int, answer string) {
		command := exec.CommandContext(t.Context(), link)
		command.Env = []string{played + "=becomes"}
		out, runErr := command.Output()

		ended := command.ProcessState

		pid := strconv.Itoa(ended.Pid())
		if windows { // There, the other program has an ID of its own.
			pid = ""
		}

		answer = strings.ReplaceAll(answer, "PID", pid)
		if err != nil || ended.ExitCode() != status || !strings.Contains(string(out), answer) {
			t.Errorf("%q, %v, %v, want %q", out, runErr, err, answer)
		}
	}

	check(1, "other is missing from "+folder+": install the release again")

	//nolint:gosec // A program has to be executable.
	err = errors.Join(err, os.WriteFile(other, content, 0o700))

	check(7, "PID [--port=0]")
}

func TestBecomeFails(t *testing.T) {
	t.Parallel()

	//nolint:gosec // Nothing is there. Windows has its own error, and callers treat both alike.
	command := exec.CommandContext(t.Context(), filepath.Join(t.TempDir(), "none"))

	err := Become(command)
	if !errors.Is(err, os.ErrNotExist) && !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("a missing program: %v", err)
	}
}

// install makes a version's folder in root, and returns it with its lock file.
func install(t *testing.T, root, name string) (string, string) {
	t.Helper()

	folder := filepath.Join(root, name)
	inUse := filepath.Join(folder, InUse)

	err := errors.Join(os.MkdirAll(folder, 0o700), atomicfile.Create(inUse))
	if err != nil {
		t.Fatal(err)
	}

	return folder, inUse
}

//nolint:paralleltest // Each case reads the one lock that the process keeps.
func TestHold(t *testing.T) {
	for name, test := range map[string]struct {
		folder, deleted string // No file has the name "-".
		want            error
		holds           bool
	}{
		"installed":                      {installed, "-", nil, true},
		"outside versions":               {"elsewhere/v1", "-", nil, false},
		"another version":                {"versions/v2", "-", errChanging, false},
		"cleanup moved it":               {removed, "-", errChanging, false},
		"the folder is gone":             {installed, ".", errChanging, false},
		"somebody deleted the lock file": {installed, InUse, nil, false},
	} {
		folder, _ := install(t, t.TempDir(), test.folder)
		held = nil

		removeErr := os.RemoveAll(filepath.Join(folder, test.deleted))

		err := hold(folder, "v1")
		if removeErr != nil || !errors.Is(err, test.want) || (held != nil) != test.holds {
			t.Errorf("%s: %v, with the lock %v", name, err, held)
		}
	}
}

// Each check gets what a race leaves behind: the old version is in staging, and a
// new one has its place.
func TestHoldRefusesDuringCleanup(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	old, oldLock := install(t, root, removed)
	folder, inUse := install(t, root, installed)

	lock, lockErr := host.New().TryLock(oldLock, files.Shared)
	cleanup, cleanupErr := host.New().TryLock(inUse, files.Exclusive)
	opened, openErr := os.Open(old) //nolint:gosec // The test's own folder.

	err := errors.Join(lockErr, cleanupErr, openErr)
	if err != nil || lock == nil || cleanup == nil || opened == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	defer func() { _ = opened.Close() }()

	for name, err := range map[string]error{
		"cleanup has the lock":         hold(folder, "v1"),
		"replaced after the lock":      keep(lock, inUse),
		"reinstalled before the check": checkDamage(folder),
	} {
		if !errors.Is(err, errChanging) {
			t.Errorf("%s: %v", name, err)
		}
	}

	err = errors.Join(cleanup.Unlock(), os.Remove(inUse), checkMissing(opened, folder))
	if !errors.Is(err, errChanging) {
		t.Errorf("replaced during the check: %v", err)
	}

	_, err = host.New().TryLock(oldLock, files.Exclusive)
	if err != nil {
		t.Errorf("a refusal kept its lock: %v", err)
	}
}
