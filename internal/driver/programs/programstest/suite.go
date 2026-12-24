// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package programstest has the tests that the drivers for installed programs
// share on systems with symbolic links.
package programstest

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/driver/programs"
)

const (
	first, second = "versions/1", "versions/2"
	theirs        = "somebody's file"

	private = 0o600
)

// Links checks Point and Sync of a driver.
func Links(t *testing.T, driver programs.Driver) {
	t.Helper()

	for name, check := range map[string]func(*testing.T, programs.Driver, string){
		"replace":      replace,
		"stopped run":  stoppedRun,
		"never absent": neverAbsent,
		"file":         file,
		"file at next": fileAtNext,
		"other errors": otherErrors,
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
		leadsTo(t, link, target)
	}
}

func stoppedRun(t *testing.T, driver programs.Driver, link string) {
	t.Helper()

	want(t, os.Symlink(first, link), nil)
	want(t, os.Symlink("versions/0", link+".next"), nil)
	want(t, driver.Point(link, second), nil)
	leadsTo(t, link, second)

	_, err := os.Lstat(link + ".next")
	want(t, err, os.ErrNotExist)
}

// neverAbsent reads the link for as long as another goroutine moves it.
func neverAbsent(t *testing.T, driver programs.Driver, link string) {
	t.Helper()
	want(t, driver.Point(link, first), nil)

	const moves = 25

	moved := make(chan error, 1)

	go func() {
		var err error
		for range moves {
			err = errors.Join(err, driver.Point(link, second), driver.Point(link, first))
		}

		moved <- err
	}()

	for {
		select {
		case err := <-moved:
			want(t, err, nil)

			return
		default:
			got, err := os.Readlink(link)
			if err != nil || got != first && got != second {
				t.Fatalf("while it moves, the link leads to %q: %v", got, err)
			}
		}
	}
}

func file(t *testing.T, driver programs.Driver, link string) {
	t.Helper()

	want(t, os.WriteFile(link, []byte(theirs), private), nil)
	want(t, driver.Point(link, first), programs.ErrNotLink)
	untouched(t, link)
}

func fileAtNext(t *testing.T, driver programs.Driver, link string) {
	t.Helper()

	want(t, os.Symlink(first, link), nil)
	want(t, os.WriteFile(link+".next", []byte(theirs), private), nil)
	want(t, driver.Point(link, second), programs.ErrNotLink)
	untouched(t, link+".next")
	leadsTo(t, link, first)
}

func otherErrors(t *testing.T, driver programs.Driver, link string) {
	t.Helper()

	// The folder of the link is missing, and then it's a file.
	below := filepath.Join(link, "current")
	want(t, driver.Point(below, first), os.ErrNotExist)
	want(t, driver.Sync(link), os.ErrNotExist)
	want(t, os.WriteFile(link, []byte(theirs), private), nil)

	err := driver.Point(below, first)
	if err == nil || errors.Is(err, programs.ErrNotLink) || errors.Is(err, os.ErrNotExist) {
		t.Errorf("a file in the place of the folder: %v", err)
	}
}

func want(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Fatalf("got the error %v, want %v", got, want)
	}
}

func leadsTo(t *testing.T, link, target string) {
	t.Helper()

	got, err := os.Readlink(link)
	if err != nil || got != target {
		t.Errorf("the link leads to %q, want %q: %v", got, target, err)
	}
}

func untouched(t *testing.T, name string) {
	t.Helper()

	got, err := os.ReadFile(name) //nolint:gosec // The test's own file.
	if err != nil || string(got) != theirs {
		t.Errorf("the file has %q, want %q: %v", got, theirs, err)
	}
}
