// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testutil

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

const programMode = 0o700

// played makes a copy that [InstallTestProgram] made run as the program under test.
const played = "TEST_PROGRAM_PLAYED"

// ProgramMain is the TestMain of a program's package. A copy that [InstallTestProgram]
// made runs program, which has to end the process, and no test.
func ProgramMain(m *testing.M, program func()) {
	if os.Getenv(played) != "" {
		program()
	}

	os.Exit(m.Run())
}

// InstallTestProgram copies the running test program as name into a folder whose path has
// a space, beside an empty file as sibling. It returns both paths, with links resolved.
func InstallTestProgram(t *testing.T, name, sibling string) (string, string) {
	t.Helper()

	folder := filepath.Join(t.TempDir(), "a folder")

	err := os.Mkdir(folder, programMode)
	if err != nil {
		t.Fatal(err)
	}

	folder, err = filepath.EvalSymlinks(folder)
	if err != nil {
		t.Fatal(err)
	}

	suffix := "" // A program of Windows keeps its own.
	if ext := filepath.Ext(os.Args[0]); strings.EqualFold(ext, ".exe") {
		suffix = ext
	}

	own := filepath.Join(folder, name+suffix)
	beside := filepath.Join(folder, sibling+suffix)

	CopyTestProgram(t, own)
	WriteProgram(t, beside, nil)

	return own, beside
}

// FailTestProgram runs a command line of the copy at path with stdin, and returns what it
// writes. The command has to exit with status 1.
func FailTestProgram(t *testing.T, stdin, path string, args ...string) (string, string) {
	t.Helper()

	var stdout, stderr strings.Builder

	command := exec.CommandContext(t.Context(), path)
	command.Args = append(command.Args, args...)
	command.Env = []string{played + "=1"}
	command.Stdin = strings.NewReader(stdin)
	command.Stdout, command.Stderr = &stdout, &stderr

	err := command.Run()
	if command.ProcessState == nil || command.ProcessState.ExitCode() != 1 {
		t.Fatalf("%v: %v, stderr %q", args, err, &stderr)
	}

	return stdout.String(), stderr.String()
}

// WriteProgram writes a stand-in program that only its owner can change.
//
// Linux can't start a program that another process has open for writing, and a child
// that a parallel test starts would have it open for a moment.
func WriteProgram(t *testing.T, path string, content []byte) {
	t.Helper()

	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	//nolint:gosec // Nobody can start a stand-in for a tool without this bit.
	err := os.WriteFile(path, content, programMode)
	if err != nil {
		t.Fatal(err)
	}
}

// CopyTestProgram writes a copy of the running test program at path, as a stand-in for a
// tool on every system, Windows among them. The package's TestMain tells by the file's
// name what to play.
func CopyTestProgram(t *testing.T, path string) {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	content, err := fs.ReadFile(os.DirFS(filepath.Dir(self)), filepath.Base(self))
	if err != nil {
		t.Fatal(err)
	}

	WriteProgram(t, path, content)
}
