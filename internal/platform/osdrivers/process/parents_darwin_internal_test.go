// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin

package process

import (
	"math"
	"os"
	"os/exec"
	"slices"
	"testing"
)

func TestPathAndFirst(t *testing.T) {
	t.Parallel()

	const file = "/bin/x"

	// What follows the count of arguments, and then the path and the first argument.
	for name, test := range map[string][3]string{
		"usual":                {file + "\x00\x00claude\x00KEY=secret\x00", file, "claude"},
		"an empty argument":    {file + "\x00\x00\x00KEY=secret\x00", file, ""},
		"no argument":          {file + "\x00\x00KEY=/a/claude\x00", file, ""},
		"nothing after a path": {file, file, ""},
		"nothing":              {"", "", ""},
	} {
		path, first := pathAndFirst(append([]byte{1, 0, 0, 0}, test[0]...))
		if path != test[1] || first != test[2] {
			t.Errorf("%s: got %q and %q, want %q and %q", name, path, first, test[1], test[2])
		}
	}

	if path, first := pathAndFirst(nil); path != "" || first != "" {
		t.Errorf("of no bytes, got %q and %q", path, first)
	}
}

// A child with an empty first argument shows no variable, and tells its parent and a start
// that isn't before this process's, which the rule about a reused ID needs.
func TestChild(t *testing.T) {
	t.Parallel()

	child := exec.CommandContext(t.Context(), "/bin/cat")
	child.Args, child.Env = []string{""}, []string{"KEY=secret"}

	// The input stays open, so cat runs until the test's context ends.
	_, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}

	err = child.Start()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = child.Wait() }) // It reports that the context ended it.

	own, ownRead := procEntry(os.Getpid())
	found, ok := procEntry(child.Process.Pid)

	if !ownRead || !ok || !slices.Equal(found.names, []string{"cat"}) ||
		found.parent != os.Getpid() || own.started <= 0 || found.started < own.started {
		t.Errorf("of cat, got %+v (%t), and of this test %+v (%t)", found, ok, own, ownRead)
	}
}

// A process that's gone reads as one, and so does an ID that no process can have.
func TestNoProcess(t *testing.T) {
	t.Parallel()

	if found, ok := procEntry(math.MaxInt32); ok {
		t.Errorf("of no process, got %+v", found)
	}
}
