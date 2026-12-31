// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation_test

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/installation"
	update "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/app"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
	"go.tbhb.dev/afakt/internal/platform/program"
)

// Tells the errortype analyzer how LinkError is used.
var _ error = (*os.LinkError)(nil)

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

func has(t *testing.T, inst installation.Installation, version string) bool {
	t.Helper()

	found, err := inst.Has(t.Context(), version)
	check(t, err)

	return found
}

// install returns an installation with these versions, in a folder of its own.
func install(t *testing.T, versions ...string) installation.Installation {
	t.Helper()

	home := t.TempDir()
	inst := installation.New(programs.Folders{
		Root: filepath.Join(home, "root"), Commands: filepath.Join(home, "bin"),
	}, programs.New())

	for _, version := range versions {
		folder := inst.Folder(version)
		write(t, filepath.Join(folder, exe(mainProgram)), version)
		check(t, atomicfile.Create(filepath.Join(folder, program.InUse)))
	}

	return inst
}

func use(t *testing.T, inst installation.Installation, link release.Program, version string) {
	t.Helper()
	check(t, inst.Use(t.Context(), link, version))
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

	use(t, inst, release.Updater, updater)
	use(t, inst, release.Current, current)
	write(t, inst.Folder("a file"), "")
	write(t, filepath.Join(staging, "bundle"), "half")
	check(t, os.Remove(filepath.Join(inst.Folder(damaged), program.InUse)))

	held, err := files.TryLock(filepath.Join(inst.Folder(running), program.InUse), files.Shared)
	if err != nil || held == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	clean := func(want ...string) {
		t.Helper()

		// The only error is about the version without its lock file.
		err := inst.Clean(t.Context(), next)
		if !errors.Is(err, os.ErrNotExist) || strings.Contains(err.Error(), "\n") ||
			!strings.Contains(err.Error(), strconv.Quote(inst.Folder(damaged))) ||
			!strings.Contains(err.Error(), "afaktup install") {
			t.Errorf("a version without its lock file: %v", err)
		}

		left := slices.DeleteFunc(slices.Clone(all), func(version string) bool {
			return !has(t, inst, version)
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

// Linux and macOS move nothing out of a folder that's closed to writes. Windows
// renames no folder with an open file below it, as when a program takes its lock
// while afaktup tries again. Either way, the version stays for the next cleanup.
func TestCleanReportsWhatItCannotMove(t *testing.T) {
	t.Parallel()

	inst := install(t, "v1")
	folder := inst.Folder("v1")

	root, err := os.OpenRoot(folder)
	check(t, err)

	defer func() { _ = root.Close() }()

	open, err := root.Open(exe(mainProgram))
	check(t, err)

	defer func() { _ = open.Close() }()

	// Search rights stay, so the lock can still be found.
	closed := os.FileMode(0o500)
	check(t, os.Chmod(filepath.Dir(folder), closed))
	t.Cleanup(func() { check(t, files.MakePrivate(filepath.Dir(folder))) })

	err = inst.Clean(t.Context(), "")
	if err == nil && !has(t, inst, "v1") {
		t.Skip("the test user can move a folder without permission")
	}

	// Linux and macOS refuse for want of rights. Windows has its own error for a
	// file that somebody else has open, so this only asks for the failed move.
	if _, moving := errors.AsType[*os.LinkError](err); !moving || !has(t, inst, "v1") {
		t.Errorf("a version that can't move: %v", err)
	}

	lock, err := files.TryLock(filepath.Join(folder, program.InUse), files.Exclusive)
	if err != nil || lock.Unlock() != nil {
		t.Errorf("the cleanup kept its lock: %v", err)
	}
}

func TestCleanWithoutLinks(t *testing.T) {
	t.Parallel()

	inst := install(t)
	check(t, inst.Clean(t.Context(), ""))

	// Without knowing the current version, it removes none.
	inst = install(t, "v1")
	write(t, filepath.Join(inst.Root, string(release.Current)), "a file")

	err := inst.Clean(t.Context(), "")
	if err == nil || !has(t, inst, "v1") || has(t, inst, "") {
		t.Errorf("with a file in the place of a link: %v", err)
	}
}

func TestCleanKeepsVersionAfterMove(t *testing.T) {
	t.Parallel()

	inst := install(t, "v1", "v2")
	use(t, inst, release.Current, "v1")

	moved := filepath.Join(t.TempDir(), "moved")
	check(t, os.Rename(inst.Root, moved))
	inst.Root = moved

	check(t, inst.Clean(t.Context(), ""))

	if !has(t, inst, "v1") || has(t, inst, "v2") {
		t.Error("cleanup must keep the named version and remove the unused one")
	}
}

func TestStaging(t *testing.T) {
	t.Parallel()

	inst := install(t)

	for range 2 {
		stage, err := inst.Stage(t.Context())
		if err != nil || stage == nil {
			t.Fatal(err)

			return // For the nil analyzer.
		}

		folder := filepath.Dir(stage.Path())
		if left := list(t, folder); len(left) != 0 {
			t.Errorf("left %v", left)
		}

		err = stage.Add(t.Context(), "v1")
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("added a bundle that isn't there: %v", err)
		}

		write(t, stage.Path(), "half")
		write(t, filepath.Join(folder, "unpacked", "afakt"), "half")

		if stage.Add(t.Context(), "v1") == nil || has(t, inst, "v1") {
			t.Error("added half a bundle")
		}
	}
}

func TestStageAddsABundle(t *testing.T) {
	t.Parallel()

	inst := install(t)

	stage, err := inst.Stage(t.Context())
	if err != nil || stage == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	write(t, stage.Path(), string(compress(t, pack(t, tar.FormatUSTAR, bundle()))))
	check(t, stage.Add(t.Context(), "v1"))
	stage.Clear(t.Context())

	_, err = os.Stat(filepath.Dir(stage.Path()))
	if !errors.Is(err, os.ErrNotExist) || !has(t, inst, "v1") {
		t.Errorf("after a whole bundle: %v", err)
	}
}

func TestLinkCommands(t *testing.T) {
	t.Parallel()

	inst := install(t, "v1", "v2")
	write(t, filepath.Join(inst.Commands, "afakt.next"), "theirs")

	// The second time, the links to the commands are there and stay.
	for _, version := range []string{"v1", "v2"} {
		use(t, inst, release.Current, version)
		check(t, inst.Link(t.Context(), release.Current))

		current, err := inst.Linked(release.Current)
		updater, updaterErr := inst.Linked(release.Updater)
		check(t, errors.Join(err, updaterErr))

		got, want := list(t, inst.Commands), []string{
			"L " + exe(mainProgram) + " " +
				filepath.Join(inst.Root, "current", exe(mainProgram)) + " " + version,
			"- afakt.next  theirs",
		}
		if !slices.Equal(got, want) || inst.Foreign(t.Context()) != nil ||
			current != version || updater != "" {
			t.Errorf("current %q, updater %q, commands %q, want %q", current, updater, got, want)
		}
	}

	use(t, inst, release.Updater, "v2")
	check(t, inst.Link(t.Context(), release.Updater))

	target, err := os.Readlink(filepath.Join(inst.Commands, exe(updater)))
	if err != nil || target != filepath.Join(inst.Root, string(release.Updater), exe(updater)) {
		t.Errorf("afaktup leads to %q: %v", target, err)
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
			use(t, inst, release.Current, "v1")

			path := filepath.Join(inst.Commands, exe(command))
			write(t, path+".next", "theirs")
			check(t, put(path))

			before := list(t, inst.Commands)
			err := inst.Link(t.Context(), release.Current)
			after, foreign := list(t, inst.Commands), inst.Foreign(t.Context())

			// The other command is missing, and gets no link.
			if !errors.Is(err, installation.ErrForeign) || !slices.Equal(foreign, []string{path}) ||
				!slices.Equal(before, after) {
				t.Errorf("%s: %q became %q, foreign %v: %v", name, before, after, foreign, err)
			}
		}
	}
}

var errExplained = errors.New("explained")

// explaining marks the errors that the driver gets to explain.
type explaining struct{ programs.Driver }

func (explaining) Explain(err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%w: %w", errExplained, err)
}

// inPlace returns an installation with version v1, whose commands are in the link
// to the current version, as on Windows.
func inPlace(t *testing.T) installation.Installation {
	t.Helper()

	root := filepath.Join(t.TempDir(), "root")
	inst := installation.New(programs.Folders{
		Root: root, Commands: filepath.Join(root, string(release.Current)),
	}, explaining{programs.New()})

	return inst
}

// There's no command to link there, so Link starts afakt as a person does.
func TestCommandsInPlace(t *testing.T) {
	t.Parallel()

	inst, player := inPlace(t), newPlayer(t)
	player.put(t, inst.Folder("v1"), mainProgram, says("v1"))
	player.put(t, inst.Folder("v2"), mainProgram, ends(3, "no memory"))

	if found := inst.Foreign(t.Context()); found != nil {
		t.Errorf("before the first version: %v", found)
	}

	use(t, inst, release.Current, "v1")
	before := list(t, inst.Folder("v1"))
	check(t, inst.Link(t.Context(), release.Current))
	check(t, inst.Link(t.Context(), release.Updater))

	after, foreign := list(t, inst.Commands), inst.Foreign(t.Context())
	if !slices.Equal(before, after) || foreign != nil {
		t.Errorf("the commands went from %q to %q", before, after)
	}

	use(t, inst, release.Current, "v2")

	// The updater's command is no start of afakt.
	check(t, inst.Link(t.Context(), release.Updater))

	err := inst.Link(t.Context(), release.Current)
	if err == nil || !errors.Is(err, errExplained) ||
		!strings.Contains(err.Error(), "start afakt through its link") ||
		!strings.Contains(err.Error(), filepath.Join(inst.Commands, exe(mainProgram))) {
		t.Errorf("a start that fails: %v", err)
	}
}

func TestCommandsInPlaceKeepsForeignEntries(t *testing.T) {
	t.Parallel()

	for name, put := range map[string]func(path string) error{
		"their file": func(path string) error {
			return os.WriteFile(path, []byte("theirs"), fileMode)
		},
		"their folder": func(path string) error { return os.Mkdir(path, folderMode) },
	} {
		inst := inPlace(t)
		check(t, errors.Join(os.MkdirAll(inst.Root, folderMode), put(inst.Commands)))

		err := inst.Link(t.Context(), release.Current)
		if !errors.Is(err, installation.ErrForeign) ||
			!slices.Equal(inst.Foreign(t.Context()), []string{inst.Commands}) {
			t.Errorf("%s: %v, foreign %v", name, err, inst.Foreign(t.Context()))
		}
	}
}

// refusing says that Point wouldn't move what has the name, as Windows' driver
// says of a symbolic link.
type refusing struct{ programs.Driver }

func (refusing) IsLink(string) (bool, error) { return false, programs.ErrNotLink }

// A link that a reader can follow is still in the way if the driver can't move it.
func TestCommandsInPlaceAsksTheDriver(t *testing.T) {
	t.Parallel()

	folders := inPlace(t).Folders
	inst := installation.New(folders, refusing{programs.New()})
	check(t, errors.Join(os.MkdirAll(inst.Root, folderMode),
		programs.New().Point(inst.Commands, t.TempDir())))

	if got := inst.Foreign(t.Context()); !slices.Equal(got, []string{inst.Commands}) {
		t.Errorf("foreign %v, want %q", got, inst.Commands)
	}
}

// The system can refuse to follow the link, too, when afaktup looks where it leads.
func TestLinkedHereExplains(t *testing.T) {
	t.Parallel()

	inst := inPlace(t)
	folder := inst.Folder("v1")
	check(t, os.MkdirAll(filepath.Dir(folder), folderMode))
	// The version is a link to itself, which no system follows.
	check(t, programs.New().Point(folder, folder))
	use(t, inst, release.Current, "v1")

	_, err := inst.LinkedHere(t.Context(), release.Current)
	if !errors.Is(err, errExplained) {
		t.Errorf("a link that can't be followed: %v", err)
	}
}

func TestLinkedHere(t *testing.T) {
	t.Parallel()

	const local, remote = "local", "remote"

	for _, test := range []struct {
		name, target, want string
		folders            []string
	}{
		{"same folder", local, "v1", []string{local}},
		{"missing link", "", "", []string{local}},
		{"missing target", remote, "", []string{local}},
		{"missing version", remote, "", []string{remote}},
		{"moved", remote, "", []string{local, remote}},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			inst := install(t, "v2")
			use(t, inst, release.Current, "v1")

			link := filepath.Join(inst.Root, string(release.Current))
			paths := map[string]string{
				local:  inst.Folder("v1"),
				remote: filepath.Join(t.TempDir(), "v1"),
			}
			check(t, os.Remove(link))

			for _, folder := range test.folders {
				check(t, os.Mkdir(paths[folder], folderMode))
			}

			if test.target != "" {
				check(t, os.Symlink(paths[test.target], link))
			}

			got, err := inst.LinkedHere(t.Context(), release.Current)
			if err != nil || got != test.want {
				t.Errorf("linked %q, want %q: %v", got, test.want, err)
			}
		})
	}
}

func TestLinkedHereReportsPermissionErrors(t *testing.T) {
	t.Parallel()

	t.Run("target", func(t *testing.T) {
		t.Parallel()

		inst := install(t, "v2")
		use(t, inst, release.Current, "v1")

		link := filepath.Join(inst.Root, string(release.Current))
		folder := filepath.Join(t.TempDir(), "v1")
		check(t, os.Mkdir(folder, folderMode))
		check(t, errors.Join(os.Remove(link), os.Symlink(folder, link)))
		denySearch(t, filepath.Dir(folder), link)

		got, err := inst.LinkedHere(t.Context(), release.Current)
		if got != "" || !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), link) {
			t.Errorf("linked %q: %v, want permission error for %s", got, err, link)
		}
	})

	t.Run("version", func(t *testing.T) {
		t.Parallel()

		inst := install(t, "v1")
		use(t, inst, release.Current, "v1")

		link := filepath.Join(inst.Root, string(release.Current))
		missing := filepath.Join(t.TempDir(), "v1")
		check(t, errors.Join(os.Remove(link), os.Symlink(missing, link)))

		folder := inst.Folder("v1")
		denySearch(t, filepath.Dir(folder), folder)

		got, err := inst.LinkedHere(t.Context(), release.Current)
		if got != "" || !errors.Is(err, os.ErrPermission) ||
			!strings.Contains(err.Error(), folder) {
			t.Errorf("linked %q: %v, want permission error for %s", got, err, folder)
		}

		found, err := inst.Has(t.Context(), "v1")
		if found || !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), folder) {
			t.Errorf("Has reports %t: %v, want permission error for %s", found, err, folder)
		}
	})
}

func denySearch(t *testing.T, parent, path string) {
	t.Helper()

	check(t, os.Chmod(parent, fileMode))
	t.Cleanup(func() { check(t, files.MakePrivate(parent)) })

	_, err := os.Stat(path)
	if err == nil {
		t.Skip("the test user can search a folder without permission")
	}
}

// waits counts the notices about a wait. Any other notice panics.
type waits struct {
	update.Notices

	times int
}

func (w *waits) Waiting(context.Context) { w.times++ }

func TestLockWaits(t *testing.T) {
	t.Parallel()

	inst := install(t)

	synctest.Test(t, func(t *testing.T) {
		const limit = 300 * time.Millisecond

		var waited waits

		lock, err := inst.Lock(t.Context(), &waited)
		if err != nil || lock == nil || waited.times != 0 {
			t.Fatalf("a free lock: %v, waited %d times", err, waited.times)

			return // For the nil analyzer.
		}

		ctx, cancel := context.WithTimeout(t.Context(), limit)
		defer cancel()

		_, err = inst.Lock(ctx, &waited)
		if !errors.Is(err, context.DeadlineExceeded) || waited.times != 1 {
			t.Errorf("until its limit: %v, waited %d times", err, waited.times)
		}

		start := time.Now()

		time.AfterFunc(limit, func() { lock.Unlock(t.Context()) })

		next, err := inst.Lock(t.Context(), &waited)
		check(t, err)

		took := time.Since(start)

		next.Unlock(t.Context())

		if took < limit || took > 2*limit || waited.times != 2 {
			t.Errorf("got the lock after %v, waited %d times", took, waited.times)
		}
	})
}
