// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundle_test

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/program"
)

const (
	// played makes a copy of this test stand for version v1 of an installed
	// program. Its value says what the copy does before it stops the first time.
	played  = "BUNDLE_TEST_PROGRAM"
	started = "started"
	found   = "found" // It looks for its folder.

	holds   = `^/versions/v1/afakt-workload\n$`
	refusal = "afaktup is changing this version: run the command again"

	// What afaktup does in the folder $0. The command is a link through "current",
	// with its supervisor beside the program that it leads to.
	install = `mkdir -p "$0/bin" "$0/versions/$1"; cp "$2" "$0/versions/$1/afakt"; cd "$0"
		touch "versions/$1/in-use" "versions/$1/afakt-workload"
		ln -s "versions/$1" current; ln -s ../current/afakt bin/afakt`
	update  = `cd "$0"; cp -R versions/v1 versions/v2; ln -sfn versions/v2 current; `
	cleanup = update + `mkdir staging; mv versions/v1 staging/` + program.Removed + `v1`
)

// A copy of the test never runs the tests again, whatever the variable says.
func TestMain(m *testing.M) {
	mode, ok := os.LookupEnv(played)
	if !ok {
		os.Exit(m.Run())
	}

	err := play(mode)
	if err != nil {
		_, _ = os.Stderr.WriteString(err.Error())

		os.Exit(1)
	}
}

// play stops twice until the test answers: before it holds its version, and
// before it ends.
func play(mode string) error {
	if mode == found {
		_, _ = program.Find("")
	} else if mode != started {
		return os.ErrInvalid
	}

	pause("ready")

	holdErr := program.Hold("v1")
	path, findErr := program.Find("afakt-workload")

	err := errors.Join(holdErr, findErr)
	if err != nil {
		return err
	}

	runtime.GC() // It closes files that nothing refers to.
	runtime.GC()
	pause(path)

	return nil
}

func pause(line string) {
	_, _ = os.Stdout.WriteString(line + "\n")
	_, _ = os.Stdin.Read(make([]byte, 1))
}

// installed makes an installation with one program, and returns its folder.
func installed(t *testing.T, version, file string) string {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir()) // As the program reports it.
	if err != nil {
		t.Fatal(err)
	}

	run(t, "sh", "-euc", install, root, version, file)

	return root
}

// startCase wants a pattern for the supervisor that the program finds, or for its
// refusal.
type startCase struct{ mode, script, want string }

// afaktup can change a version while one of its programs starts. The program then
// holds its own version and finds its supervisor there, or refuses to start.
func TestStartWhileVersionsChange(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]startCase{
		"nothing changes":                {started, "true", holds},
		"current moves":                  {started, update, holds + "|" + refusal},
		"current moves after the search": {found, update, holds},
		"cleanup before the search":      {started, cleanup, refusal},
		"cleanup after the search":       {found, cleanup, refusal},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			test.check(t)
		})
	}
}

func (c startCase) check(t *testing.T) {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	root := installed(t, "v1", self)

	var stderr strings.Builder

	//nolint:gosec // The test's own copy.
	child := exec.CommandContext(t.Context(), filepath.Join(root, "bin", "afakt"))
	child.Env, child.Stderr = []string{played + "=" + c.mode}, &stderr

	stdin, inErr := child.StdinPipe()
	stdout, outErr := child.StdoutPipe()

	err = errors.Join(inErr, outErr, child.Start())
	if err != nil || stdin == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	lines := bufio.NewReader(stdout)
	_, readyErr := lines.ReadString('\n')

	run(t, "sh", "-euc", c.script, root)

	_, writeErr := stdin.Write([]byte("\n"))
	path, _ := lines.ReadString('\n') // Empty when it refuses.
	_, lockErr := files.TryLock(filepath.Join(root, "versions/v1", program.InUse), files.Exclusive)

	err = errors.Join(readyErr, writeErr, stdin.Close())
	exitErr := child.Wait()

	answer := strings.TrimPrefix(path, root) + stderr.String()
	if err != nil || !regexp.MustCompile(c.want).MatchString(answer) ||
		errors.Is(lockErr, files.ErrLocked) != (exitErr == nil) {
		t.Errorf("%q, %v, exit %v, lock %v", answer, err, exitErr, lockErr)
	}
}

// built returns the path of the program that this build made for this computer.
func built(t *testing.T, name string) string {
	t.Helper()

	return runfile(t, os.Getenv("PROGRAM_"+strings.ToUpper(strings.ReplaceAll(name, "-", "_"))))
}

// afaktup asks each program of a release for its version. So each one prints one
// line, and refuses even that while cleanup has its version. The workload proxy
// alone holds no version, and answers all the same.
func TestProgramsHoldTheirVersion(t *testing.T) {
	t.Parallel()

	for _, name := range programs() {
		path := built(t, name)
		line := run(t, path, "--version")
		version := strings.TrimSpace(line)

		root := installed(t, version, path)
		command := filepath.Join(root, "bin", "afakt")
		inUse := filepath.Join(root, "versions", version, program.InUse)

		if out := run(t, command, "--version"); out != version+"\n" || out != line {
			t.Errorf("%s: it prints %q, and %q when installed", name, line, out)
		}

		lock, err := files.TryLock(inUse, files.Exclusive)
		if err != nil || lock == nil {
			t.Fatal(err)

			return // For the nil analyzer.
		}

		checkHold(t, name, command, line)

		_ = lock.Unlock()
	}
}

// unheld is the program that holds no version: its sandbox on Windows opens no
// file of the installation, and the supervisor that starts it holds the version.
const unheld = "afakt-workload-proxy-next"

// checkHold runs command while the test has its version, as cleanup does. Only a
// program that holds its version refuses to start then. line is what it prints
// otherwise.
func checkHold(t *testing.T, name, command, line string) {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), command, "--version").CombinedOutput()

	if name == unheld {
		if err != nil || string(out) != line {
			t.Errorf("%s holds its version: %q, %v", name, out, err)
		}

		return
	}

	if err == nil || !strings.Contains(string(out), refusal) {
		t.Errorf("%s doesn't hold its version: %q, %v", name, out, err)
	}
}
