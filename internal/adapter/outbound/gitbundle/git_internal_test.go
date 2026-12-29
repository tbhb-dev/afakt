// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"pgregory.net/rapid"
)

const version245 = "git version 2.45.0"

// write writes a file, which a script can run. Linux can't start a file that another
// process has open for writing, and a child that a parallel test starts would have it
// open for a moment.
func write(test interface{ Fatal(args ...any) }, path, text string) {
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	//nolint:gosec // Scripts have to be executable.
	err := os.WriteFile(path, []byte(text), 0o700)
	if err != nil {
		test.Fatal(err)
	}
}

// read returns a file's text, or nothing if it can't.
func read(path string) string {
	data, _ := os.ReadFile(path) //nolint:gosec // The test's own file.

	return string(data)
}

func TestFindRefusesRelativeEntries(t *testing.T) {
	root, good := t.TempDir(), t.TempDir()
	calls := filepath.Join(root, "calls")
	record := "#!/bin/sh\necho \"$*\" >>'" + calls + "'\necho " + version245

	t.Chdir(root)

	err := os.Mkdir("bin", 0o700)
	if err != nil {
		t.Fatal(err)
	}

	write(t, "git", record)
	write(t, "bin/git", record)
	write(t, filepath.Join(good, "git"), "#!/bin/sh\necho "+version245)

	// With execerrdot=0, LookPath accepts a relative path, and find still doesn't.
	for _, godebug := range []string{"", "execerrdot=0"} {
		for _, entry := range []string{".", "", "bin"} {
			t.Setenv("GODEBUG", godebug)
			t.Setenv("PATH", entry+":"+good)

			_, err := makeBundle(t.Context(), root, "")
			if !errors.Is(err, exec.ErrDot) || read(calls) != "" {
				t.Errorf("%q %q: ran %q, error %v", entry, godebug, read(calls), err)
			}
		}
	}

	t.Setenv("PATH", good)

	_, err = find(t.Context())
	if err != nil {
		t.Errorf("an absolute entry: %v", err)
	}
}

func TestFindRefusesOldVersions(t *testing.T) {
	folder := t.TempDir()
	calls, answer := filepath.Join(folder, "calls"), filepath.Join(folder, "answer")
	write(
		t,
		filepath.Join(folder, "git"),
		"#!/bin/sh\necho \"$*\" >>'"+calls+"'\n/bin/cat '"+answer+"'",
	)
	t.Setenv("PATH", folder)

	after := []string{"", ".5", ".1.windows.1", ".1 (Apple Git-155)"}

	rapid.Check(t, func(run *rapid.T) {
		major := rapid.IntRange(0, 4).Draw(run, "major")
		minor := rapid.IntRange(0, 99).Draw(run, "minor")
		before := rapid.SampledFrom([]string{"git version ", "git version x", ""}).
			Draw(run, "before")
		text := fmt.Sprintf(
			"%s%d.%d%s",
			before,
			major,
			minor,
			rapid.SampledFrom(after).Draw(run, "after"),
		)
		accepted := before == "git version " && major*100+minor >= 245

		write(run, answer, text)
		write(run, calls, "")

		// An accepted Git fails too, because it answers rev-parse with its version.
		_, err := makeBundle(t.Context(), folder, "")

		refused := errors.Is(err, errVersion)
		if refused == accepted || refused != (read(calls) == "version\n") {
			run.Fatalf("%q: called %q, error %v", text, read(calls), err)
		}

		// The error names the version that's there and the one that's needed.
		if refused &&
			(!strings.Contains(err.Error(), text) || !strings.Contains(err.Error(), "2.45.0")) {
			run.Fatalf("%q: error %v", text, err)
		}
	})
}

// plain runs Git as a person would, but with no settings and no GIT_ variable of
// the computer that the test runs on.
func plain(t *testing.T, folder string, args ...string) (string, error) {
	t.Helper()

	return plainWith(t, folder, nil, args...)
}

// plainWith is plain with more variables. Without its option, a commit starts Git's
// maintenance in the background, whose lock file comes and goes while a test copies
// the repository.
func plainWith(t *testing.T, folder string, env []string, args ...string) (string, error) {
	t.Helper()

	//nolint:gosec // The test's own.
	command := exec.CommandContext(t.Context(), "git",
		append([]string{"-c", "maintenance.auto=false"}, args...)...)
	command.Dir = folder
	command.Env = append(slices.DeleteFunc(command.Environ(), isGitVariable),
		"GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_AUTHOR_NAME=a",
		"GIT_AUTHOR_EMAIL=a@b.invalid", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@b.invalid")
	command.Env = append(command.Env, env...)
	out, err := command.CombinedOutput()

	return strings.TrimSpace(string(out)), err
}

// do is plain for a command that has to work.
func do(t *testing.T, folder string, args ...string) string {
	t.Helper()

	out, err := plain(t, folder, args...)
	if err != nil {
		t.Fatalf("git %v: %s: %v", args, out, err)
	}

	return out
}

// repository makes a repository with one commit, and gives the test a home of its
// own, so that no setting of the person who runs it counts.
func repository(t *testing.T, format string) string {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	root := t.TempDir()
	do(t, root, "init", "-q", "--object-format="+format)
	do(t, root, "commit", "-q", "--allow-empty", "-m", "first")

	return root
}

func TestPlainStartsNoMaintenance(t *testing.T) {
	t.Parallel()

	if got := do(t, t.TempDir(), "config", "maintenance.auto"); got != "false" {
		t.Fatalf("maintenance.auto is %q", got)
	}
}

// A repository's settings, its replacement objects and the caller's GIT_
// variables don't change what Git does.
func TestRunProtects(t *testing.T) {
	root := repository(t, "sha1")
	mark := filepath.Join(t.TempDir(), "mark")
	ran := mark + "-ran"
	write(t, mark, "#!/bin/sh\necho ran >>'"+ran+"'")
	do(t, root, "config", "protocol.ext.allow", "always")
	do(t, root, "config", "remote.origin.url", "ext::"+mark)
	do(t, root, "commit", "-q", "--allow-empty", "-m", "second")
	do(t, root, "replace", "HEAD", "HEAD~1")

	found, err := find(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("GIT_DIR", t.TempDir()) // As in a Git hook of another repository.

	// The remote's address starts a program, unless no protocol is allowed.
	_, _, remote := found.run(t.Context(), root, "ls-remote", "origin")
	text, _, err := found.run(t.Context(), root, "cat-file", "commit", "HEAD")

	if remote == nil || read(ran) != "" || err != nil || !strings.HasSuffix(text, "\nsecond\n") {
		t.Errorf("remote: %v; ran: %q; HEAD: %q, %v", remote, read(ran), text, err)
	}

	// The same settings do start the program for a plain Git, so the check above
	// can fail. The command fails, because the program says nothing.
	_, _ = plain(t, root, "ls-remote", "origin")

	if read(ran) == "" {
		t.Error("a plain git ls-remote didn't start the remote's program")
	}
}

func TestOwner(t *testing.T) { //nolint:paralleltest // repository sets HOME.
	root := repository(t, "sha1")

	found, err := find(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	read := func() error {
		_, err := found.head(t.Context(), root, "")

		return err
	}

	// Without the system's settings, which can trust every folder. The second
	// variable is Git's own test switch, which makes it see another owner.
	found.env = []string{"GIT_CONFIG_NOSYSTEM=1"}
	own := read()

	found.env = append(found.env, "GIT_TEST_ASSUME_DIFFERENT_OWNER=1")
	other := read()

	// The person's own global settings count.
	do(
		t,
		root,
		"config",
		"--file",
		filepath.Join(os.Getenv("HOME"), ".gitconfig"),
		"safe.directory",
		"*",
	)

	trusted := read()

	if own != nil || trusted != nil || other == nil ||
		!strings.Contains(other.Error(), "dubious ownership") {
		t.Errorf("own: %v; another owner: %v; trusted: %v", own, other, trusted)
	}
}

// Git's answer and its error text stay within their limits in memory, and an
// answer that's too long is refused.
func TestRunLimitsOutput(t *testing.T) { //nolint:paralleltest // It counts allocations.
	fake := filepath.Join(t.TempDir(), "git")
	// The arguments are a size and a stream: 1 for an answer, 2 for an error.
	write(t, fake, "#!/bin/sh\nhead -c \"$2\" /dev/zero >&$3\nexit $(($3 - 1))")

	for _, size := range []int{outputBytes, outputBytes + 1, 32 << 20} {
		out, _, err := runCounted(t, fake, size, "1")
		if size == outputBytes && len(out) != size ||
			size > outputBytes && (out != "" || !errors.Is(err, errAnswer)) {
			t.Errorf("answer of %d bytes: %d kept, %.300v", size, len(out), err)
		}

		_, text, err := runCounted(t, fake, size, "2")
		if len(text) != errorBytes {
			t.Errorf("error of %d bytes: %d kept, %.300v", size, len(text), err)
		}
	}
}

// runCounted runs the fake Git, and checks how much the call allocated.
func runCounted(t *testing.T, fake string, size int, stream string) (string, string, error) {
	t.Helper()

	var before, after runtime.MemStats

	runtime.ReadMemStats(&before)

	found := git{path: fake, dir: "", env: nil}
	out, text, err := found.run(t.Context(), "/", "x", strconv.Itoa(size), stream)

	runtime.ReadMemStats(&after)

	allocated := after.TotalAlloc - before.TotalAlloc
	if allocated > 4<<20 {
		t.Errorf("%d bytes on stream %s: %d allocated", size, stream, allocated)
	}

	return out, text, err
}

// A canceled call returns although a child that has left Git's group still
// holds its output. It needs a real child process, so it runs in real time.
func TestRunEndsWithChildHoldingOutput(t *testing.T) {
	t.Parallel()

	const childLife = 30 * time.Second

	fake := filepath.Join(t.TempDir(), "git")
	// set -m puts the child in its own process group, so the group kill misses it.
	write(t, fake, "#!/bin/bash\nset -m\n/bin/sleep 30 &\nwait")

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	deadline, _ := ctx.Deadline()

	_, _, err := git{path: fake, dir: "", env: nil}.run(ctx, "/", "rev-parse")
	late := time.Since(deadline)

	// It returned a pipe delay after the deadline, so the child held the output, and
	// before the child ended, so the delay cut the wait. Both are measured from the
	// deadline, not from the start: a busy machine can start the test late.
	cut := late < childLife-10*time.Second
	if !errors.Is(err, context.DeadlineExceeded) || late < pipeDelay || !cut {
		t.Errorf("%v after the deadline: %v", late, err)
	}
}

// A program that a test has just written runs at once, while other tests start
// processes: no child of theirs may keep the file open for writing.
func TestWrittenProgramRunsWhileOthersStartProcesses(t *testing.T) {
	t.Parallel()

	var (
		starters sync.WaitGroup
		stop     = make(chan struct{})
	)

	for range 2 {
		starters.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
					_ = exec.CommandContext(context.Background(), "/bin/true").Run()
				}
			}
		})
	}

	defer func() {
		close(stop)
		starters.Wait()
	}()

	folder := t.TempDir()

	for number := range 60 {
		program := filepath.Join(folder, "program"+strconv.Itoa(number))
		write(t, program, "#!/bin/sh\nexit 0\n")

		_, _, err := git{path: program, dir: "", env: nil}.run(t.Context(), "/", "rev-parse")
		if err != nil {
			t.Fatalf("program %d: %v", number, err)
		}
	}
}
