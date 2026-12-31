// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package program

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/filestest"
	"go.tbhb.dev/afakt/internal/support/atomicfile"
)

// The folders of version v1, before and after its cleanup.
const (
	installed = "versions/v1"
	removed   = "staging/" + Removed + "v1"
)

// The errortype analyzer needs this to know how exec.ExitError is used.
var _ error = (*exec.ExitError)(nil)

// played makes a copy of this test stand for another program.
const played = "PROGRAM_TEST_PLAYED"

// A copy never runs the tests again. The tests set the variable for themselves
// too, so a copy that wrongly gets their environment also ends here.
func TestMain(m *testing.M) {
	role, copied := os.LookupEnv(played)
	if copied {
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
	case "holds":
		os.Exit(playHolds())
	case "waits": // It looks for itself only after a line on its input.
		_, _ = fmt.Println("started")
		_, _ = fmt.Scanln() // It reads no further than the line.

		os.Exit(playHolds())
	case "other":
		_, _ = fmt.Print(os.Getpid(), " ", os.Args[1:])

		os.Exit(7)
	}

	os.Exit(1)
}

// playHolds holds its version, and after a line on its input, says where the
// program beside it is.
func playHolds() int {
	err := Hold("v1")
	if err != nil {
		_, _ = fmt.Println(err)

		return 1
	}

	_, _ = fmt.Println("held")

	_, err = bufio.NewReader(os.Stdin).ReadString('\n')

	path, findErr := Find("other")
	_, _ = fmt.Println(path)

	if errors.Join(err, findErr) != nil {
		return 1
	}

	return 0
}

// copyTest writes a copy of this test to path.
func copyTest(t *testing.T, path string) {
	t.Helper()

	self, err := os.Executable()
	content, readErr := os.ReadFile(filepath.Clean(self))

	root, rootErr := os.OpenRoot(filepath.Dir(path))

	// A program that another test starts meanwhile would keep this file open for
	// writing, and then Linux can refuse to run it: "text file busy".
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	err = errors.Join(err, readErr, rootErr)
	if err == nil {
		err = errors.Join(root.WriteFile(filepath.Base(path), content, 0o700), root.Close())
	}

	if err != nil {
		t.Fatal(err)
	}
}

// start starts the program at path in a role, waits until it says ready, and
// returns where to write to it and what it says.
func start(t *testing.T, path, role, ready string) (io.Writer, *bufio.Reader) {
	t.Helper()

	command := exec.CommandContext(t.Context(), path)
	command.Env = []string{played + "=" + role}
	input, inErr := command.StdinPipe()
	output, outErr := command.StdoutPipe()

	err := errors.Join(inErr, outErr)
	if err == nil {
		err = command.Start()
	}

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = errors.Join(command.Process.Kill(), command.Wait()) })

	said := bufio.NewReader(output)

	line, err := said.ReadString('\n')
	if err != nil || strings.TrimSpace(line) != ready {
		t.Fatalf("it didn't start through the link: %q, %v", line, err)
	}

	return input, said
}

// checkFree checks that nobody holds the lock at path.
func checkFree(t *testing.T, path string) {
	t.Helper()

	lock, err := files.TryLock(path, files.Exclusive)
	if err != nil || lock.Unlock() != nil {
		t.Errorf("the version that the link leads to is held: %v", err)
	}
}

// exeSuffix is what the system puts after the name of a program.
func exeSuffix() string {
	if strings.EqualFold(filepath.Ext(os.Args[0]), ".exe") {
		return ".exe"
	}

	return ""
}

// A program that starts through a link holds its own version's lock, and still
// finds that version's programs after the link moved.
func TestHoldThroughLink(t *testing.T) {
	t.Parallel()

	first, other := "first"+exeSuffix(), "other"+exeSuffix()

	root, err := files.Resolve(t.TempDir()) // As the program reports it.
	if err != nil {
		t.Fatal(err)
	}

	old, oldLock := install(t, root, installed)
	next, nextLock := install(t, root, "versions/v2")
	link := filepath.Join(root, "current")

	copyTest(t, filepath.Join(old, first))
	copyTest(t, filepath.Join(old, other))
	copyTest(t, filepath.Join(next, first))

	filestest.Link(t, link, old)

	// Go can't resolve a path through a junction, so Hold must not ask it to.
	_, err = filepath.EvalSymlinks(filepath.Join(link, first))
	if exeSuffix() != "" && err == nil {
		t.Error("Go resolves a junction, so this test no longer shows what broke")
	}

	input, said := start(t, filepath.Join(link, first), "holds", "held")
	late, lateSaid := start(t, filepath.Join(link, first), "waits", "started")

	err = os.Remove(link)
	if err != nil {
		t.Fatal(err)
	}

	filestest.Link(t, link, next)

	_, err = files.TryLock(oldLock, files.Exclusive)
	if !errors.Is(err, files.ErrLocked) {
		t.Errorf("its own version isn't held: %v", err)
	}

	checkFree(t, nextLock)

	_, err = io.WriteString(input, "\n")

	line, readErr := said.ReadString('\n')
	if want := filepath.Join(old, other); err != nil || strings.TrimSpace(line) != want {
		t.Errorf("after the move, it finds %q, want %q: %v", line, want, errors.Join(err, readErr))
	}

	checkLate(t, late, lateSaid)
	checkFree(t, nextLock)
}

// checkLate lets a waiting program look for itself after its link moved. It
// keeps to its version, as on Linux, or refuses to start.
func checkLate(t *testing.T, input io.Writer, said *bufio.Reader) {
	t.Helper()

	_, err := io.WriteString(input, "\n")
	line, readErr := said.ReadString('\n')
	refused := strings.HasPrefix(line, errChanging.Error())

	if err != nil || !refused && strings.TrimSpace(line) != "held" {
		t.Errorf("it looked after the move: %q, %v", line, errors.Join(err, readErr))
	}
}

// A program that a link led to becomes the one beside it, and not beside the link.
func TestBecome(t *testing.T) {
	t.Parallel()

	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	self, selfErr := Find(name)                     // This test is beside itself, too.
	folder, folderErr := files.Resolve(t.TempDir()) // As the program reports it.
	first, other := filepath.Join(folder, "first"), filepath.Join(folder, "other")
	link := filepath.Join(t.TempDir(), "link")

	windows := strings.HasSuffix(self, ".exe")
	if windows { // It lets only some people make links.
		first, other, link = first+".exe", other+".EXE", first+".exe"
	}

	copyTest(t, first)

	err := errors.Join(selfErr, folderErr)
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

	copyTest(t, other)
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

	lock, lockErr := files.TryLock(oldLock, files.Shared)
	cleanup, cleanupErr := files.TryLock(inUse, files.Exclusive)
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

	_, err = files.TryLock(oldLock, files.Exclusive)
	if err != nil {
		t.Errorf("a refusal kept its lock: %v", err)
	}
}
