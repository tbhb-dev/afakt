// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasetest"
	source "go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/afaktup"
)

// run checks a command of afaktup, with the releases of site and a home folder
// that the caller has set. A failure writes want to standard error, and any other
// exit status writes it to standard output. The other stream stays empty, apart from
// what install tells a person, which run returns. If not, the test ends, because each
// step builds on the ones before.
func run(t *testing.T, site *releasetest.Site, code int, want string, args ...string) string {
	t.Helper()

	var (
		stdout, stderr strings.Builder
		options        afaktup.Options
	)

	options.Version = "v1.2.3"
	options.Source = source.Source{
		List: site.List, Root: site.Root, Transport: site.Transport(), Verify: releasetest.Verify,
	}

	got := afaktup.Main(t.Context(), options, args, &stdout, &stderr)

	written, empty := &stdout, &stderr
	if code == 1 {
		written, empty = empty, written
	}

	told := code == 0 && slices.Contains(args, "install") && stdout.String() == want
	if got != code || !strings.Contains(written.String(), want) || empty.Len() != 0 && !told {
		t.Fatalf("%q: exit %d, %q, %q; want %d, %q", args, got, &stdout, &stderr, code, want)
	}

	return stderr.String()
}

// must ends a test that can't go on.
func must(t *testing.T, errs ...error) {
	t.Helper()

	err := errors.Join(errs...)
	if err != nil {
		t.Fatal(err)
	}
}

const afakt = "afakt"

// command is where a person finds a command of afaktup.
func command(home, name string) string { return filepath.Join(home, ".local", "bin", name) }

func setHome(t *testing.T, home string) {
	t.Helper()

	for _, name := range []string{"HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, home)
	}
}

// link makes version the installed one, in the folder below home where an earlier
// command left its state.
func link(t *testing.T, home, version string) {
	t.Helper()

	var root string

	err := filepath.WalkDir(home, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && entry.Name() == "state" {
			root = filepath.Dir(path)

			return fs.SkipAll
		}

		return err
	})

	target := filepath.Join("versions", version)

	must(t, err, os.MkdirAll(filepath.Join(root, target), 0o700),
		os.Symlink(target, filepath.Join(root, "current")),
		os.Symlink(target, filepath.Join(root, "updater")))
}

// On Windows, the folder doesn't come from the environment. The test then ends at
// its first step, before it publishes a release.
//
//nolint:paralleltest // It sets HOME.
func TestCheck(t *testing.T) {
	site, home := releasetest.New(t), t.TempDir()

	setHome(t, "")
	run(t, site, 1, "no absolute home folder", "check")
	setHome(t, home)
	run(t, site, 1, "could not download the release list", "check")

	files := map[string]string{afakt: "a program", "LICENSE": "a text"}
	first := site.Publish(t, files, false).Version
	run(t, site, 100, "afakt    not installed\nafaktup  not installed\nnewest   "+first+"\n",
		"check", "--plain")

	link(t, home, first)
	run(t, site, 0, "newest   "+first+"\n", "check", "--plain")

	second := site.Publish(t, nil, false).Version
	run(t, site, 100, "afaktup  "+first+"\nnewest   "+second+"\n", "check", "--plain")

	site.Publish(t, nil, true)
	run(t, site, 1, "wrong signature", "check")
}

// bundle has shell scripts as programs, so that no test starts a copy of itself.
func bundle(version string) map[string]string {
	files := map[string]string{"LICENSE": "a text"}
	for _, name := range []string{afakt, "afakt-server", "afakt-workload", "afaktup"} {
		files[name] = "#!/bin/sh\n# " + name + "\necho " + version + "\n"
	}

	return files
}

// installs checks that install prints version alone, and that the commands then lead
// to the files of version. It returns what install tells a person.
func installs(
	t *testing.T, site *releasetest.Site, home, version string, files map[string]string,
) string {
	t.Helper()

	told := run(t, site, 0, version+"\n", "install")

	for _, name := range []string{afakt, "afaktup"} {
		program, err := filepath.EvalSymlinks(command(home, name))
		must(t, err)

		for file, want := range files {
			//nolint:gosec // The test's own folder.
			got, err := os.ReadFile(filepath.Join(filepath.Dir(program), file))
			if err != nil || string(got) != want {
				t.Errorf("%s beside %s: %q, %v", file, name, got, err)
			}
		}
	}

	run(t, site, 0, "newest   "+version+"\n", "check", "--plain")

	return told
}

// emptyHome sets a new home folder. On Windows, the test ends here, before it can
// change the user's own installation, as in TestCheck.
func emptyHome(t *testing.T, site *releasetest.Site) string {
	t.Helper()

	home := t.TempDir()

	setHome(t, "")
	run(t, site, 1, "no absolute home folder", "install")
	setHome(t, home)
	t.Setenv("PATH", "/usr/bin:/bin") // This computer may have its own afakt.

	return home
}

//nolint:paralleltest // It sets HOME.
func TestInstall(t *testing.T) {
	site := releasetest.New(t)
	home := emptyHome(t, site)
	first := site.Next()
	files := bundle(first)
	site.Publish(t, files, false)

	told := installs(t, site, home, first, files)
	if !strings.Contains(told, "downloading "+first) || !strings.Contains(told, "isn't on PATH") {
		t.Errorf("a person doesn't see enough: %q", told)
	}

	// The same command repairs a program that's damaged, and one that's gone.
	program, err := filepath.EvalSymlinks(command(home, afakt))
	folder := filepath.Dir(program)
	must(t, err, os.WriteFile(program, nil, 0o600),
		os.Remove(filepath.Join(folder, "afakt-server")))
	installs(t, site, home, first, files)

	second := site.Next()
	files = bundle(second)
	site.Publish(t, files, false)
	installs(t, site, home, second, files)

	// An old version that can't go away doesn't fail an install.
	must(t, os.Remove(filepath.Join(folder, "in-use")))

	told = installs(t, site, home, second, files)
	if !strings.Contains(told, "warning: keep") {
		t.Errorf("a version without its lock file: %q", told)
	}

	// After a move of the home folder, every link leads to the old one.
	moved := filepath.Join(t.TempDir(), "moved")
	must(t, os.Rename(home, moved), os.RemoveAll(command(moved, "")))
	setHome(t, moved)
	installs(t, site, moved, second, files)
}

// A release that can't be used leaves the afakt that works.
//
//nolint:paralleltest // It sets HOME.
func TestInstallKeepsWhatWorks(t *testing.T) {
	site := releasetest.New(t)
	home := emptyHome(t, site)
	first := site.Next()
	site.Publish(t, bundle(first), false)

	// A file in the way stays, and stops the download.
	path := command(home, afakt)
	must(t, os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, nil, 0o600))
	run(t, site, 1, "Move them away, then run \"afaktup install\" again: "+path, "install")

	content, err := os.ReadFile(path) //nolint:gosec // The test's own folder.
	if err != nil || len(content) > 0 || len(site.Downloads()) > 0 {
		t.Fatalf("a file in the way: %q, %v, downloads %q", content, err, site.Downloads())
	}

	must(t, os.Remove(path))
	installs(t, site, home, first, bundle(first))

	forged := site.Publish(t, bundle(site.Next()), true)
	run(t, site, 1, "wrong signature", "install")

	if slices.Contains(site.Downloads(), forged.Platforms["linux_amd64"].Digest) {
		t.Error("it downloaded a bundle with a wrong signature")
	}

	incomplete := bundle(site.Next())
	delete(incomplete, "afakt-workload")

	third := site.Publish(t, incomplete, false).Version
	run(t, site, 1, "error: failure: install "+third+": afakt-workload of "+third, "install")

	// Only afaktup has moved.
	run(t, site, 100, "afakt    "+first+"\nafaktup  "+third+"\n", "check", "--plain")
}
