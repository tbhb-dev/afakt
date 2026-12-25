// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/releasetest"
	source "go.tbhb.dev/afakt/internal/bootstrap/afaktup"
	"go.tbhb.dev/afakt/internal/cmd/afaktup/afaktup"
)

// run checks a command of afaktup, with the releases of site and a home folder
// that the caller has set. A failure writes want to standard error, and any other
// exit status writes it to standard output. The other stream stays empty. If not,
// the test ends, because each step builds on the ones before. It returns what
// the command wrote.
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

	if got != code || !strings.Contains(written.String(), want) || empty.Len() != 0 {
		t.Fatalf("%q: exit %d, %q, %q; want %d, %q", args, got, &stdout, &stderr, code, want)
	}

	return written.String()
}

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

	err = errors.Join(err, os.Symlink(target, filepath.Join(root, "current")),
		os.Symlink(target, filepath.Join(root, "updater")))
	if err != nil {
		t.Fatal(err)
	}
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

	files := map[string]string{"afakt": "a program", "LICENSE": "a text"}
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

// A list from 30 hours ago stands for a clock that is 30 hours fast.
//
//nolint:paralleltest // It sets HOME.
func TestCheckShowsBothTimesOfAnExpiredList(t *testing.T) {
	site := releasetest.New(t)
	site.Age = 30 * time.Hour

	setHome(t, t.TempDir())
	site.Publish(t, nil, false)

	form := regexp.MustCompile(`\(valid until (\S+Z), computer clock (\S+Z); check the clock`)

	for _, mode := range []string{"--plain", "--json"} {
		got := run(t, site, 1, "the release list has expired", "check", mode)
		t.Logf("afaktup check %s: %s", mode, got)

		times := form.FindStringSubmatch(got)
		if times == nil {
			t.Fatalf("%s: no two times in %q", mode, got)
		}

		until, untilErr := time.Parse(time.RFC3339, times[1])
		clock, clockErr := time.Parse(time.RFC3339, times[2])

		// A timestamp lasts one day, so this one ended 6 hours ago.
		late := clock.Sub(until) - 6*time.Hour
		if untilErr != nil || clockErr != nil || late < 0 || late > time.Minute ||
			time.Since(clock).Abs() > time.Minute {
			t.Fatalf("%s: wrong times in %q", mode, got)
		}
	}
}
