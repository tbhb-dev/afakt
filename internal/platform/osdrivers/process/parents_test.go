// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process_test

import (
	"bytes"
	"encoding/gob"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
)

// link starts the programs that its arguments name, one from the next, and the last one
// prints its parents.
func link() {
	var err error

	if len(os.Args) == 1 {
		err = gob.NewEncoder(os.Stdout).Encode(process.Parents())
	} else {
		child := new(exec.Cmd)
		child.Path, child.Args = os.Args[1], os.Args[1:]
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		err = child.Run()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// copyProgram writes a copy of this test under the name.
func copyProgram(t *testing.T, folder, name string) string {
	t.Helper()

	self, err := os.Executable()
	check(t, err)

	content, err := os.ReadFile(filepath.Clean(self))
	check(t, err)

	// Windows runs only a file with this ending.
	if filepath.Ext(self) == ".exe" {
		name += ".exe"
	}

	root, err := os.OpenRoot(folder)
	check(t, err)

	// A program that another test starts meanwhile would keep this file open for
	// writing, and then Linux can refuse to run it: "text file busy".
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()

	check(t, errors.Join(root.WriteFile(name, content, 0o700), root.Close()))

	return filepath.Join(folder, name)
}

// parentsBelow runs the programs, one from the next, and returns what the last one sees.
func parentsBelow(t *testing.T, program string, args ...string) []process.Parent {
	t.Helper()

	child := exec.CommandContext(t.Context(), program)
	child.Args = append(child.Args, args...)
	child.Env = append(os.Environ(), roleKey+"="+linked)

	out, err := child.Output()
	check(t, err)

	found := []process.Parent{}

	check(t, gob.NewDecoder(bytes.NewReader(out)).Decode(&found))

	return found
}

func TestParents(t *testing.T) {
	t.Parallel()

	own := process.Parents()
	if len(own) == 0 || own[0].ID != os.Getppid() {
		t.Errorf("parents = %+v, want %d first", own, os.Getppid())
	}

	folder := t.TempDir()
	outer := copyProgram(t, folder, "claude")
	// Linux puts a name into parentheses.
	inner := copyProgram(t, folder, "a) b")
	self, err := os.Executable()
	check(t, err)

	found := parentsBelow(t, outer, inner, self)
	if len(found) < 3 || !slices.Contains(found[0].Names, "a) b") ||
		!slices.Contains(found[1].Names, "claude") || found[2].ID != os.Getpid() {
		t.Errorf("parents = %+v, want a) b, claude, and this test %d", found, os.Getpid())
	}
}
