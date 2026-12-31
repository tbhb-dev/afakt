// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package programs_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"golang.org/x/sys/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs/programstest"
)

// The errortype analyzer needs these to know how the error types are used.
var (
	_ error = (*os.PathError)(nil)
	_ error = windows.Errno(0)
)

const theirs = "somebody's file"

func TestFolders(t *testing.T) {
	t.Parallel()

	const variable, local = "LOCALAPPDATA", `C:\Users\u\AppData\Local`

	root := local + `\Programs\afakt`
	want := programs.Folders{Root: root, Commands: root + `\current`}

	var none programs.Folders

	driver := programs.New()
	programstest.Folders(t, driver, map[string]string{variable: local}, want, nil)

	for _, value := range []string{"", "Local", `\Users\u`} {
		env := map[string]string{variable: value, "HOME": local}
		programstest.Folders(t, driver, env, none, programs.ErrNoHome)
	}

	programstest.Folders(t, driver, nil, none, programs.ErrNoHome)
}

func TestNames(t *testing.T) {
	t.Parallel()

	driver := programs.New()

	platform, file := driver.Platform(), driver.Executable("afakt")
	if platform != "windows_"+runtime.GOARCH || file != "afakt.exe" {
		t.Errorf("got the platform %q and the file %q", platform, file)
	}
}

// versions makes two folders with a file that tells them apart, and returns them
// with the place for a link to one of them.
func versions(t *testing.T) (link, first, second string) {
	t.Helper()

	root := t.TempDir()
	first, second = filepath.Join(root, "1"), filepath.Join(root, "2")

	for _, folder := range []string{first, second} {
		want(t, os.Mkdir(folder, 0o700), nil)
		name, content := filepath.Join(folder, "name"), []byte(filepath.Base(folder))
		want(t, os.WriteFile(name, content, 0o600), nil)
	}

	return filepath.Join(root, "current"), first, second
}

// leads checks that link is a junction to target, whose files a reader gets.
func leads(t *testing.T, link, target string) {
	t.Helper()

	got, err := os.Readlink(link)
	content, readErr := os.ReadFile(filepath.Join(link, "name"))

	info, statErr := os.Lstat(link)
	if err != nil || readErr != nil || statErr != nil || got != target ||
		string(content) != filepath.Base(target) || info.Mode()&os.ModeSymlink != 0 {
		t.Errorf("%s: a junction to %q with %q, want %q: %v",
			link, got, content, target, errors.Join(err, readErr, statErr))
	}
}

func gone(t *testing.T, name string) {
	t.Helper()

	_, err := os.Lstat(name)
	want(t, err, os.ErrNotExist)
}

// A junction for a run that stopped is at .next: before the first one, and later.
func TestPoint(t *testing.T) {
	t.Parallel()

	driver := programs.New()
	link, first, second := versions(t)
	next := link + ".next"

	leftover := filepath.Join(t.TempDir(), "current")
	want(t, driver.Point(leftover, second), nil)
	want(t, os.Rename(leftover, next), nil)

	for _, target := range []string{first, second, second, first} {
		want(t, driver.Point(link, target), nil)
		leads(t, link, target)
		gone(t, next)

		want(t, driver.Point(leftover, second), nil)
		want(t, os.Rename(leftover, next), nil)
	}

	// Moving a junction left the folders that it led to alone.
	want(t, driver.Point(link, first), nil)
	want(t, driver.Point(link, second), nil)
	want(t, os.Remove(link), nil)

	for _, folder := range []string{first, second} {
		content, err := os.ReadFile(filepath.Join(folder, "name"))
		if err != nil || string(content) != filepath.Base(folder) {
			t.Errorf("%s has %q: %v", folder, content, err)
		}
	}
}

// A file and a folder stay where they are, at the link and beside it.
func TestPointKeepsWhatIsInTheWay(t *testing.T) {
	t.Parallel()

	driver := programs.New()

	for name, put := range map[string]func(path string) (kept string, err error){
		"file": func(path string) (string, error) {
			return path, os.WriteFile(path, []byte(theirs), 0o600)
		},
		"folder": func(path string) (string, error) {
			kept := filepath.Join(path, "file")

			return kept, errors.Join(os.Mkdir(path, 0o700), os.WriteFile(kept, []byte(theirs), 0o600))
		},
		"empty folder": func(path string) (string, error) {
			return "", os.Mkdir(path, 0o700)
		},
	} {
		for _, beside := range []string{"", ".next"} {
			for _, linked := range []bool{false, true} {
				if linked && beside == "" {
					continue // The link has that place.
				}

				link, first, second := versions(t)
				if linked {
					want(t, driver.Point(link, first), nil)
				}

				path := link + beside
				kept, err := put(path)
				want(t, err, nil)
				want(t, driver.Point(link, second), programs.ErrNotLink)

				info, err := os.Lstat(path)
				if err != nil || info == nil || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
					t.Errorf("%s at %q became a link, or is gone: %v", name, beside, err)
				}

				if kept != "" {
					content, err := os.ReadFile(kept)
					if err != nil || string(content) != theirs {
						t.Errorf("%s has %q: %v", kept, content, err)
					}
				}

				switch {
				case linked:
					leads(t, link, first)
				case beside != "":
					gone(t, link)
				}
			}
		}
	}
}

// A reader opens a file through the link for as long as another goroutine moves it.
func TestPointNeverLeavesTheLinkMissing(t *testing.T) {
	t.Parallel()

	driver := programs.New()
	link, first, second := versions(t)
	want(t, driver.Point(link, first), nil)

	const moves = 500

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
		content, err := os.ReadFile(filepath.Join(link, "name"))
		if err != nil || string(content) != "1" && string(content) != "2" {
			t.Fatalf("while it moves, a reader gets %q: %v", content, err)
		}
	}

	want(t, <-moved, nil)
}

func TestPointFails(t *testing.T) {
	t.Parallel()

	driver := programs.New()
	link, first, _ := versions(t)

	// The folder of the link is missing.
	want(t, driver.Point(filepath.Join(link, "current"), first), os.ErrNotExist)

	// The target is too long for a junction, and nothing stays behind.
	err := driver.Point(link, first+strings.Repeat(`\x`, 10_000))
	if err == nil {
		t.Error("made a junction with a target that doesn't fit")
	}

	gone(t, link)
	gone(t, link+".next")
	want(t, driver.Point(link, first), nil)
	want(t, driver.Sync(filepath.Dir(link)), nil)
}

func TestLocksHoldFolders(t *testing.T) {
	t.Parallel()

	programstest.LocksHoldFolders(t, programs.New(), filepath.Join(t.TempDir(), "v1"))
}

// Point moves junctions alone, so IsLink takes no symbolic link either.
func TestIsLink(t *testing.T) {
	t.Parallel()

	driver := programs.New()
	link, first, _ := versions(t)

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

	err := os.Symlink(first, link)
	if errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) {
		t.Skip("this account can't make a symbolic link")
	}

	want(t, err, nil)
	check(false, programs.ErrNotLink)
	want(t, driver.Point(link, first), programs.ErrNotLink)
}

func TestExplain(t *testing.T) {
	t.Parallel()

	driver := programs.New()
	want(t, driver.Explain(nil), nil)

	other := &os.PathError{Op: "fork/exec", Path: "afakt", Err: windows.ERROR_ACCESS_DENIED}
	got := driver.Explain(other)
	if !errors.Is(got, other) || got.Error() != other.Error() {
		t.Errorf("another error became %v", got)
	}

	// ERROR_UNTRUSTED_MOUNT_POINT, as a start through a junction returns it.
	refused := &os.PathError{Op: "fork/exec", Path: "afakt", Err: windows.Errno(448)}

	// An install leaves two junctions, and the message names both.
	got = driver.Explain(refused)
	if !errors.Is(got, refused) ||
		!strings.Contains(got.Error(), `the junctions "current" and "updater"`) ||
		!strings.Contains(got.Error(), "from an administrator's session") {
		t.Errorf("a refused junction: %v", got)
	}
}

func want(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Fatalf("got the error %v, want %v", got, want)
	}
}
