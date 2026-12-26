// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/driver/files"
	fileshost "go.tbhb.dev/afakt/internal/driver/files/host"
	"go.tbhb.dev/afakt/internal/driver/programs"
	"go.tbhb.dev/afakt/internal/driver/programs/host"
	"go.tbhb.dev/afakt/internal/support/program"
)

const (
	folderMode = 0o700
	fileMode   = 0o600
	updater    = "afaktup"
)

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// install returns an installation with these versions, in a folder of its own.
func install(t *testing.T, versions ...string) installation.Installation {
	t.Helper()

	home := t.TempDir()
	inst := installation.New(programs.Folders{
		Root: filepath.Join(home, "root"), Commands: filepath.Join(home, "bin"),
	}, host.Driver{})

	for _, version := range versions {
		folder := inst.Folder(version)
		write(t, filepath.Join(folder, "afakt"), version)
		check(t, files.Create(filepath.Join(folder, program.InUse)))
	}

	return inst
}

// use skips the test on a system whose driver makes no links yet.
func use(t *testing.T, inst installation.Installation, link, version string) {
	t.Helper()

	err := inst.Use(link, version)
	if errors.Is(err, errors.ErrUnsupported) {
		t.Skip(err)
	}

	check(t, err)
}

func write(t *testing.T, path, content string) {
	t.Helper()

	check(t, errors.Join(os.MkdirAll(filepath.Dir(path), folderMode),
		os.WriteFile(path, []byte(content), fileMode)))
}

// list describes each entry of folder: its type and name, where it leads as a link,
// and what a reader gets.
func list(t *testing.T, folder string) []string {
	t.Helper()

	entries, err := os.ReadDir(folder)
	check(t, err)

	found := make([]string, 0, len(entries))

	for _, entry := range entries {
		path := filepath.Join(folder, entry.Name())
		target, _ := os.Readlink(path)
		content, _ := os.ReadFile(path) //nolint:gosec // The test's own file.
		found = append(found, fmt.Sprintf("%v %s %s", entry, target, content))
	}

	return found
}

func TestCleanKeepsWhatIsUsed(t *testing.T) {
	t.Parallel()

	const running, updater, current, next, damaged = "v1", "v2", "v3", "v4", "v5"

	all := []string{running, updater, current, next, damaged, "v6", "v7"}
	inst := install(t, all...)
	staging := filepath.Join(inst.Root, "staging")

	use(t, inst, installation.Updater, updater)
	use(t, inst, installation.Current, current)
	write(t, inst.Folder("a file"), "")
	check(t, os.Remove(filepath.Join(inst.Folder(damaged), program.InUse)))

	held, err := fileshost.New().
		TryLock(filepath.Join(inst.Folder(running), program.InUse), files.Shared)
	if err != nil || held == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	clean := func(want ...string) {
		t.Helper()

		// The only error is about the version without its lock file.
		err := inst.Clean(next)
		if !errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), "\n") ||
			!strings.Contains(err.Error(), inst.Folder(damaged)) ||
			!strings.Contains(err.Error(), "afaktup install") {
			t.Errorf("a version without its lock file: %v", err)
		}

		left := slices.DeleteFunc(slices.Clone(all), func(version string) bool {
			return !inst.Has(version)
		})
		if moved := list(t, staging); !slices.Equal(left, want) || len(moved) != 0 {
			t.Errorf("left %v and in staging %v, want %v", left, moved, want)
		}
	}
	clean(running, updater, current, next, damaged)

	// A cleanup that stopped left an earlier copy of the version.
	write(t, filepath.Join(staging, program.Removed+running, "afakt"), "old")
	check(t, held.Unlock())
	clean(updater, current, next, damaged)
}

func TestCleanWithoutLinks(t *testing.T) {
	t.Parallel()

	inst := install(t)
	check(t, inst.Clean(""))

	// Without knowing the current version, it removes none.
	inst = install(t, "v1")
	write(t, filepath.Join(inst.Root, installation.Current), "a file")

	err := inst.Clean("")
	if err == nil || !inst.Has("v1") || inst.Has("") {
		t.Errorf("with a file in the place of a link: %v", err)
	}
}

func TestStaging(t *testing.T) {
	t.Parallel()

	inst := install(t)

	for range 2 {
		folder, err := inst.Staging()
		check(t, err)

		if left := list(t, folder); len(left) != 0 {
			t.Errorf("left %v", left)
		}

		write(t, filepath.Join(folder, "unpacked", "afakt"), "half")
	}
}

func TestLinkCommands(t *testing.T) {
	t.Parallel()

	inst := install(t, "v1", "v2")
	write(t, filepath.Join(inst.Commands, "afakt.next"), "theirs")

	// The second time, the links to the commands are there and stay.
	for _, version := range []string{"v1", "v2"} {
		use(t, inst, installation.Current, version)
		check(t, inst.LinkCommands())

		current, err := inst.Linked(installation.Current)
		updater, updaterErr := inst.Linked(installation.Updater)
		check(t, errors.Join(err, updaterErr))

		got, want := list(t, inst.Commands), []string{
			"L afakt " + filepath.Join(inst.Root, "current", "afakt") + " " + version,
			"- afakt.next  theirs",
			"L afaktup " + filepath.Join(inst.Root, "updater", "afaktup") + " ",
		}
		if !slices.Equal(got, want) || inst.Foreign() != nil ||
			current != version || updater != "" {
			t.Errorf("current %q, updater %q, commands %q, want %q", current, updater, got, want)
		}

		wantUpdater := filepath.Join(
			inst.Root, installation.Updater, host.Driver{}.Executable("afaktup"),
		)
		if got := inst.Command("afaktup"); got != wantUpdater || inst.Command("other") != "" {
			t.Errorf("Command(afaktup) = %q, want %q", got, wantUpdater)
		}
	}
}

func TestLinkCommandsKeepsForeignEntries(t *testing.T) {
	t.Parallel()

	for name, put := range map[string]func(path string) error{
		"file":   func(path string) error { return os.WriteFile(path, []byte("theirs"), fileMode) },
		"folder": func(path string) error { return os.Mkdir(path, folderMode) },
		"link":   func(path string) error { return os.Symlink("../other/afakt", path) },
	} {
		for _, command := range []string{"afakt", updater} {
			inst := install(t, "v1")
			use(t, inst, installation.Current, "v1")

			path := filepath.Join(inst.Commands, command)
			write(t, path+".next", "theirs")
			check(t, put(path))

			before := list(t, inst.Commands)
			err := inst.LinkCommands()
			after, foreign := list(t, inst.Commands), inst.Foreign()

			// The other command is missing, and gets no link.
			if !errors.Is(err, installation.ErrForeign) || !slices.Equal(foreign, []string{path}) ||
				!slices.Equal(before, after) {
				t.Errorf("%s: %q became %q, foreign %v: %v", name, before, after, foreign, err)
			}
		}
	}
}

func TestLockWaits(t *testing.T) {
	t.Parallel()

	inst := install(t)

	synctest.Test(t, func(t *testing.T) {
		const limit = 300 * time.Millisecond

		waited := 0
		waiting := func() { waited++ }

		release, err := inst.Lock(t.Context(), waiting)
		if err != nil || waited != 0 {
			t.Fatalf("a free lock: %v, waited %d times", err, waited)
		}

		ctx, cancel := context.WithTimeout(t.Context(), limit)
		defer cancel()

		_, err = inst.Lock(ctx, waiting)
		if !errors.Is(err, context.DeadlineExceeded) || waited != 1 {
			t.Errorf("until its limit: %v, waited %d times", err, waited)
		}

		start := time.Now()

		time.AfterFunc(limit, release)

		release, err = inst.Lock(t.Context(), waiting)
		check(t, err)

		took := time.Since(start)

		release()

		if took < limit || took > 2*limit || waited != 2 {
			t.Errorf("got the lock after %v, waited %d times", took, waited)
		}
	})
}
