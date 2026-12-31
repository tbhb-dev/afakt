// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package programstest has the tests that the drivers for installed programs
// share on systems with symbolic links.
package programstest

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

// Tells the errortype analyzer how PathError is used.
var _ error = (*os.PathError)(nil)

const (
	first, second = "versions/1", "versions/2"
	theirs        = "somebody's file"

	private, privateDir = 0o600, 0o700
)

// Folders checks what a driver answers in the environment env.
func Folders(
	t *testing.T, driver programs.Driver, env map[string]string, want programs.Folders, fails error,
) {
	t.Helper()

	got, err := driver.Folders(func(name string) (string, bool) {
		value, ok := env[name]

		return value, ok
	})
	if !errors.Is(err, fails) || got != want {
		t.Errorf("with %v: got %+v, %v; want %+v, %v", env, got, err, want, fails)
	}
}

// Run checks the names and the links of a driver. Releases call its system system.
func Run(t *testing.T, driver programs.Driver, system string) {
	t.Helper()

	platform, file := driver.Platform(), driver.Executable("afakt")
	if platform != system+"_"+runtime.GOARCH || file != "afakt" {
		t.Errorf("got the platform %q and the file %q", platform, file)
	}

	for name, check := range map[string]func(*testing.T, programs.Driver, string){
		"replace":      replace,
		"never absent": neverAbsent,
		"file":         refuseFile,
		"other errors": otherErrors,
		"explain":      explain,
		"is link":      isLink,
		"open file":    LocksHoldFolders,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t, driver, filepath.Join(t.TempDir(), "current"))
		})
	}
}

func replace(t *testing.T, driver programs.Driver, link string) {
	t.Helper()

	for _, target := range []string{first, second} {
		want(t, driver.Point(link, target), nil)

		got, err := os.Readlink(link)
		if err != nil || got != target {
			t.Errorf("the link leads to %q, want %q: %v", got, target, err)
		}

		// Nothing is left, so this link can stand for one of a run that stopped.
		want(t, os.Symlink("versions/0", link+".next"), nil)
	}
}

// neverAbsent reads the link for as long as another goroutine moves it.
func neverAbsent(t *testing.T, driver programs.Driver, link string) {
	t.Helper()
	want(t, driver.Point(link, first), nil)

	const moves = 25

	moved := make(chan error, 1)

	// A failed test waits, too, so nothing moves the link while its folder goes.
	var mover sync.WaitGroup
	defer mover.Wait()

	mover.Go(func() {
		var err error
		for range moves {
			err = errors.Join(err, driver.Point(link, second), driver.Point(link, first))
		}

		moved <- err
	})

	for len(moved) == 0 {
		got, err := os.Readlink(link)
		if err != nil || got != first && got != second {
			t.Fatalf("while it moves, the link leads to %q: %v", got, err)
		}
	}

	want(t, <-moved, nil)
}

// refuseFile puts a file in the place of the new link, and then of the old one.
func refuseFile(t *testing.T, driver programs.Driver, link string) {
	t.Helper()

	for _, name := range []string{link + ".next", link} {
		want(t, os.WriteFile(name, []byte(theirs), private), nil)
		want(t, driver.Point(link, first), programs.ErrNotLink)

		got, err := os.ReadFile(name) //nolint:gosec // The test's own file.
		if err != nil || string(got) != theirs {
			t.Errorf("%s has %q, want %q: %v", name, got, theirs, err)
		}

		want(t, os.Remove(name), nil)

		_, err = os.Lstat(link)
		want(t, err, os.ErrNotExist)
	}
}

func otherErrors(t *testing.T, driver programs.Driver, link string) {
	t.Helper()

	// The folder of the link is missing, and then it's a file.
	below := filepath.Join(link, "current")
	want(t, driver.Point(below, first), os.ErrNotExist)
	want(t, driver.Sync(link), os.ErrNotExist)
	want(t, os.WriteFile(link, nil, private), nil)

	err := driver.Point(below, first)
	if err == nil || errors.Is(err, programs.ErrNotLink) || errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file in the place of the folder: %v", err)
	}
}

// explain checks that the driver has nothing to add to an error.
func explain(t *testing.T, driver programs.Driver, link string) {
	t.Helper()

	failed := &os.PathError{Op: "fork/exec", Path: link, Err: os.ErrPermission}

	got := driver.Explain(failed)
	if !errors.Is(got, failed) || got.Error() != failed.Error() {
		t.Errorf("an error became %v", got)
	}

	want(t, driver.Explain(nil), nil)
}

// isLink checks that the driver and Point agree on what a link is.
func isLink(t *testing.T, driver programs.Driver, link string) {
	t.Helper()

	check := func(exists bool, fails error) {
		t.Helper()

		got, err := driver.IsLink(link)
		if got != exists || !errors.Is(err, fails) {
			t.Errorf("got %t, %v; want %t, %v", got, err, exists, fails)
		}
	}

	check(false, nil)
	want(t, driver.Point(link, first), nil)
	check(true, nil)
	want(t, os.Remove(link), nil)
	want(t, os.WriteFile(link, nil, private), nil)
	check(false, programs.ErrNotLink)
}

// LocksHoldFolders renames a folder while a file in it is open, which shows
// whether the driver's answer about that is true.
func LocksHoldFolders(t *testing.T, driver programs.Driver, folder string) {
	t.Helper()

	want(t, os.Mkdir(folder, privateDir), nil)

	open, err := os.Create(filepath.Join(folder, "in-use")) //nolint:gosec // The path is inside the folder of this test.
	want(t, err, nil)

	err = os.Rename(folder, folder+".away")
	if refused := errors.Is(err, os.ErrPermission); refused != driver.LocksHoldFolders() {
		t.Errorf("the rename gave %v, and LocksHoldFolders says %t", err, !refused)
	}

	want(t, open.Close(), nil)
}

func want(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Fatalf("got the error %v, want %v", got, want)
	}
}
