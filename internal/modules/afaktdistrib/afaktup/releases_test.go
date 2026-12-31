// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktdistribtest"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/afaktup"
	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/installation"
	release "go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

func run(t *testing.T, site *afaktdistribtest.Site, code int, want string, args ...string) string {
	t.Helper()

	var (
		stdout, stderr strings.Builder
		deps           afaktup.Deps
	)

	deps.Process.Version = "v1.2.3"
	deps.List, deps.Root = site.List, site.Root
	deps.Transport, deps.Verifier = site.Transport(), afaktdistribtest.Verifier{}

	got := prepareCLI(deps, args, &stdout, &stderr)(t.Context())

	written, empty := &stdout, &stderr
	if code == 1 {
		written, empty = empty, written
	}

	versionOnly := code == 0 &&
		(slices.Contains(args, "install") || slices.Contains(args, "update"))
	matches := strings.Contains(written.String(), want)

	if versionOnly {
		matches = stdout.String() == want
	}

	if got != code || !matches || empty.Len() != 0 && !versionOnly {
		t.Fatalf("%q: exit %d, %q, %q; want %d, %q", args, got, &stdout, &stderr, code, want)
	}

	if versionOnly {
		return stderr.String()
	}

	return written.String()
}

func must(t *testing.T, errs ...error) {
	t.Helper()

	err := errors.Join(errs...)
	if err != nil {
		t.Fatal(err)
	}
}

const afakt = "afakt"

// command returns the path of a command's link, which each system puts elsewhere.
func command(t *testing.T, name string) string {
	t.Helper()

	folders, err := installation.NextDriver(programs.New()).Folders(os.LookupEnv)
	must(t, err)

	return filepath.Join(folders.Commands, name)
}

func setHome(t *testing.T, home string) {
	t.Helper()

	for _, name := range []string{"HOME", "XDG_DATA_HOME"} {
		t.Setenv(name, home)
	}
}

func bundle(version string) map[string]string {
	files := map[string]string{"LICENSE": "a text"}
	for _, name := range []string{afakt, "afakt-server", "afakt-workload"} {
		files[name] = "#!/bin/sh\n# " + name + "\necho " + version + "\n"
	}

	files["afaktup"] = "#!/bin/sh\n# afaktup\n" +
		`echo '{"schema_version":"v1","current":"","updater":"","newest":"` + version +
		`","update":true}'` + "\nexit 100\n"

	return files
}

func installs(t *testing.T, site *afaktdistribtest.Site, home, version string) (string, string) {
	t.Helper()

	told := run(t, site, 0, version+"\n", "install")
	program, err := filepath.EvalSymlinks(command(t, afakt))
	must(t, err)

	for file, want := range bundle(version) {
		//nolint:gosec // The test's own folder.
		got, err := os.ReadFile(filepath.Join(filepath.Dir(program), file))
		if err != nil || string(got) != want {
			t.Errorf("%s beside afakt: %q, %v", file, got, err)
		}
	}

	run(t, site, 0, "newest   "+version+"\n", "check", "--plain")

	return filepath.Dir(program), told
}

func emptyHome(t *testing.T, site *afaktdistribtest.Site) string {
	t.Helper()

	home := t.TempDir()

	setHome(t, "")
	run(t, site, 0, "v1.2.3\n", "version") // Only a command that needs the folder asks for it.
	run(t, site, 1, "no absolute home folder", "install")
	setHome(t, home)
	t.Setenv("PATH", "/usr/bin:/bin") // This computer may have its own afakt.

	return home
}

//nolint:paralleltest // It sets HOME.
func TestCheck(t *testing.T) {
	site := afaktdistribtest.New(t)
	emptyHome(t, site)
	run(t, site, 1, "could not download the release list", "check")
	run(t, site, 1, "wait for the switch", "service", "enable", "updater")

	first := site.Publish(t, bundle(site.Next()), false).Version
	run(t, site, 100, "afakt    not installed\nafaktup  not installed\nnewest   "+first+"\n",
		"check", "--plain")

	run(t, site, 0, first+"\n", "install")
	run(t, site, 0, "newest   "+first+"\n", "check", "--plain")

	second := site.Publish(t, nil, false).Version
	run(t, site, 100, "afaktup  "+first+"\nnewest   "+second+"\n", "check", "--plain")

	site.Publish(t, nil, true)
	run(t, site, 1, "wrong signature", "check")

	site.Version = "v999\ninvalid"
	site.Publish(t, nil, false)
	run(t, site, 1, `invalid release version: "v999\ninvalid"`, "install")

	synctest.Test(t, func(t *testing.T) { commandEndsAtLimit(t, site.Root) })
}

type silentList struct{}

func (silentList) RoundTrip(req *http.Request) (*http.Response, error) {
	<-req.Context().Done()

	return nil, errors.Join(req.Context().Err())
}

func commandEndsAtLimit(t *testing.T, root []byte) {
	t.Helper()

	var deps afaktup.Deps

	deps.List = "https://example.test"
	deps.Root = root
	deps.Transport = silentList{}
	deps.Limit = time.Second
	start := time.Now()

	var stderr strings.Builder

	code := prepareCLI(deps, []string{"check"}, io.Discard, &stderr)(t.Context())
	said := stderr.String()

	if elapsed := time.Since(start); elapsed != deps.Limit || code != 1 ||
		!strings.Contains(said, "afaktup stopped after ten minutes: ") ||
		!strings.Contains(said, "context deadline exceeded") {
		t.Fatalf("silent list: exit %d after %s, stderr %q", code, elapsed, said)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	time.AfterFunc(deps.Limit/2, cancel)
	stderr.Reset()

	code = prepareCLI(deps, []string{"check"}, io.Discard, &stderr)(ctx)
	if code != 2 || strings.Contains(stderr.String(), "ten minutes") {
		t.Fatalf("interrupted: exit %d, stderr %q", code, &stderr)
	}
}

//nolint:paralleltest // It sets HOME.
func TestInstallAndUpdate(t *testing.T) {
	site := afaktdistribtest.New(t)
	home := emptyHome(t, site)
	first := site.Publish(t, bundle(site.Next()), false).Version

	folder, _ := installs(t, site, home, first)
	must(t, os.WriteFile(filepath.Join(folder, afakt), nil, 0o600),
		os.Remove(filepath.Join(folder, "afakt-server")))
	installs(t, site, home, first)

	second := site.Publish(t, bundle(site.Next()), false).Version
	installs(t, site, home, second)

	moved := filepath.Join(t.TempDir(), "moved")
	must(t, os.Remove(filepath.Join(folder, "in-use")), os.Rename(home, moved))
	setHome(t, moved)
	must(t, os.RemoveAll(command(t, "")))

	folder, told := installs(t, site, moved, second)
	for _, want := range []string{"downloading " + second, "warning: keep", "isn't on PATH"} {
		if !strings.Contains(told, want) {
			t.Errorf("a person doesn't see %q: %q", want, told)
		}
	}

	updates(t, site, folder)
	slowDownloads(t, site)
}

func updates(t *testing.T, site *afaktdistribtest.Site, folder string) {
	t.Helper()

	root, err := os.OpenRoot(filepath.Dir(filepath.Dir(folder)))
	must(t, err)
	t.Cleanup(func() { must(t, root.Close()) })

	record := filepath.Join("state", "last-run.json")
	broken := site.Publish(t, bundle("another version"), false).Version

	for _, data := range []string{"{", `{"release":"` + broken + `","failures":-1}`} {
		must(t, root.WriteFile(record, []byte(data), 0o600))
		run(t, site, 1, "it gives another version", "update")
		run(t, site, 1, "tries again in", "update")
	}

	idle := site.Next()
	files := bundle(idle)
	files["afaktup"] = "#!/bin/sh\n"
	site.Publish(t, files, false)
	run(t, site, 1, "it didn't find and verify a release", "update")
	run(t, site, 100, "afakt    "+idle+"\nafaktup  "+broken+"\n", "check", "--plain")

	good := site.Publish(t, bundle(site.Next()), false).Version
	run(t, site, 0, good+"\n", "update")
	run(t, site, 0, "afaktup  "+good+"\n", "check", "--plain")

	damaged := site.Publish(t, bundle(site.Next()), false).Version
	must(t, root.Mkdir(filepath.Join("versions", damaged), 0o700))
	run(t, site, 1, "afakt of "+damaged+": it's missing or can't run", "update")

	var saved release.Record

	data, err := root.ReadFile(record)
	must(t, err, json.Unmarshal(data, &saved))
	saved.RetryAt = saved.LastRun
	data, err = json.Marshal(saved)
	must(t, err, root.WriteFile(record, data, 0o600))
	run(t, site, 0, damaged+"\n", "update")
	run(t, site, 0, "afaktup  "+damaged+"\n", "check", "--plain")
}

//nolint:paralleltest // It sets HOME.
func TestInstallKeepsWhatWorks(t *testing.T) {
	site := afaktdistribtest.New(t)
	home := emptyHome(t, site)
	first := site.Publish(t, bundle(site.Next()), false).Version

	installs(t, site, home, first)

	forged := site.Publish(t, bundle(site.Next()), true)
	run(t, site, 1, "wrong signature", "install")

	if slices.Contains(site.Downloads(), forged.Platforms["linux_amd64"].Digest) {
		t.Error("it downloaded a bundle with a wrong signature")
	}

	files := bundle(site.Next())
	delete(files, "afakt-workload")

	third := site.Publish(t, files, false).Version
	run(t, site, 1, "error: failure: install "+third+": afakt-workload of "+third, "install")

	run(t, site, 100, "afakt    "+first+"\nafaktup  "+third+"\n", "check", "--plain")

	files = bundle(site.Next())
	files["afaktup"] = "#!/bin/sh\nexit 0\n"

	fourth := site.Publish(t, files, false).Version
	run(t, site, 1, "error: failure: install "+fourth+": try afaktup check of "+fourth, "install")
	run(t, site, 100, "afakt    "+fourth+"\nafaktup  "+third+"\n", "check", "--plain")
}

//nolint:paralleltest // It sets HOME.
func TestCheckShowsBothTimesOfAnExpiredList(t *testing.T) {
	site := afaktdistribtest.New(t)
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

		late := clock.Sub(until) - 6*time.Hour
		if untilErr != nil || clockErr != nil || late < 0 || late > time.Minute ||
			time.Since(clock).Abs() > time.Minute {
			t.Fatalf("%s: wrong times in %q", mode, got)
		}
	}
}
