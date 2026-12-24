// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Share the cached archive fixture.

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// A wrong digest fails the launch before the supervisor, and so any guest,
// starts.
func TestWrongDigestStopsLaunch(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	reg.Intercept = wrongContent

	started := filepath.Join(t.TempDir(), "started")
	provider := standInProvider(t, reg, "touch '"+started+"'")

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	guest, err := provider.Launch(t.Context(), spec)
	if guest != nil || err == nil || !strings.Contains(err.Error(), "doesn't match its digest") {
		t.Fatalf("launched from wrong content: %v", err)
	}

	_, err = os.Stat(started)
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("supervisor started: %v", err)
	}

	entries, err := os.ReadDir(provider.State)
	if err != nil || len(entries) != 0 {
		t.Fatalf("leftover state: %v, %v", entries, err)
	}
}

// A failed fetch leaves a managed workload free to launch again: it has no disk
// yet.
func TestFailedFetchManagedRetry(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	reg.Intercept = wrongContent

	started := filepath.Join(t.TempDir(), "started")
	provider := standInProvider(t, reg, "test -f boot/image && touch '"+started+"'")

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage
	spec.Labels = map[string]string{"afakt.workload": t.Name()}
	spec.Owner = workload.Owner{WorkloadID: t.Name(), Generation: 1}

	guest, err := provider.Launch(t.Context(), spec)
	if guest != nil || err == nil {
		t.Fatalf("launched from wrong content: %v", err)
	}

	for _, name := range []string{"managed", bootDir + "*"} {
		found, err := filepath.Glob(filepath.Join(provider.State, "*", name))
		if err != nil || len(found) != 0 {
			t.Fatalf("failed launch left %s: %v, %v", name, found, err)
		}
	}

	reg.Intercept = nil

	// The stand-in exits at once, so the launch stops after it starts.
	_, err = provider.Launch(t.Context(), spec)
	if !errors.Is(err, workload.ErrStopped) {
		t.Fatalf("retry: %v", err)
	}

	_, err = os.Stat(started)
	if err != nil {
		t.Fatalf("retry started no supervisor with images: %v", err)
	}
}

// The caller gets the reason from the log, also after run --rm deleted that with
// the folder. It isn't [workload.ErrStopped], which makes `create` guess.
func TestLaunchGivesReason(t *testing.T) {
	t.Parallel()

	const reason = `the workload ended: container did not start: "mkdir /srv/app: no such file or directory"`

	provider := standInProvider(t, newFixtureRegistry(t),
		"echo '2026/12/24 01:02:03 serve: "+reason+"' >&2; rm -r \"$PWD\"; exit 1")

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	_, err := provider.Launch(t.Context(), spec)
	if err == nil || !strings.HasPrefix(err.Error(), reason+": its log is ") ||
		errors.Is(err, workload.ErrStopped) {
		t.Fatalf("launch: %v", err)
	}
}

// launchFailing launches a local workload whose registry fails some requests
// first. It returns what the supervisor saw in the log, and which logs are left.
func launchFailing(t *testing.T, failures int) (string, []os.DirEntry, error) {
	t.Helper()

	reg, dir := newFixtureRegistry(t), t.TempDir()
	seen := filepath.Join(t.TempDir(), "seen")
	provider := standInProvider(t, reg, "echo supervisor; cp '"+dir+"'/*.log '"+seen+"'")
	provider.Logs = dir

	reg.Intercept = func(writer http.ResponseWriter, _ *http.Request, _ []byte) bool {
		failures--
		if failures >= 0 {
			writer.WriteHeader(http.StatusServiceUnavailable)
		}

		return failures >= 0
	}

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	_, err := provider.Launch(t.Context(), spec)
	left, _ := os.ReadDir(dir)
	data, _ := os.ReadFile(seen) //nolint:gosec // Inside the test directory.

	return string(data), left, err
}

// The log of a local workload starts with the faults of its launch. A launch that
// fails leaves no log.
func TestLaunchLog(t *testing.T) {
	t.Parallel()

	// The stand-in ends at once, but it started, so the fetch worked.
	log, _, err := launchFailing(t, 1)
	if strings.Count(log, `"fault":"image-registry-unreachable"`) != 2 ||
		!strings.Contains(log, `"state":"ended"`) || !strings.HasSuffix(log, "}\nsupervisor\n") {
		t.Errorf("log %q, %v", log, err)
	}

	log, left, err := launchFailing(t, 3)

	fault, _ := faults.Of(err)
	if fault != faults.ImageRegistryUnreachable || len(left) != 0 || log != "" {
		t.Errorf("failed launch: %v, logs %v, %q", err, left, log)
	}
}

// wrongContent answers for every blob with bytes of the right length.
func wrongContent(writer http.ResponseWriter, r *http.Request, content []byte) bool {
	if !strings.Contains(r.URL.Path, "/blobs/") {
		return false
	}

	writer.Header().Set("Content-Length", strconv.Itoa(len(content)))
	_, _ = writer.Write(bytes.Repeat([]byte("x"), len(content)))

	return true
}

func TestSupervisorEnvironment(t *testing.T) {
	dir := t.TempDir()
	seen := filepath.Join(dir, "environment")
	provider := standInProvider(t, newFixtureRegistry(t), "/usr/bin/env >'"+seen+"'")

	t.Setenv("GITHUB_TOKEN", "registry-secret")
	t.Setenv("HOME", dir)

	var spec workload.WorkloadSpec

	spec.ImageRef = fixtureImage

	_, err := provider.Launch(t.Context(), spec)
	if !errors.Is(err, workload.ErrStopped) {
		t.Fatalf("launch: %v", err)
	}

	//nolint:gosec // Inside the test directory.
	env, err := os.ReadFile(seen)
	if err != nil || !strings.Contains(string(env), "HOME="+dir+"\n") ||
		strings.Contains(string(env), "registry-secret") {
		t.Fatalf("supervisor environment: %v\n%s", err, env)
	}
}

// standInProvider replaces the supervisor with a shell script.
func standInProvider(t *testing.T, reg *fixtureRegistry, script string) Provider {
	t.Helper()

	dir := t.TempDir()
	binary := filepath.Join(dir, "supervisor")

	//nolint:gosec // A stand-in supervisor in the test directory.
	err := os.WriteFile(binary, []byte("#!/bin/sh\n"+script+"\n"), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	var provider Provider

	provider.Binary, provider.Assets, provider.State = binary, reg.assets, filepath.Join(dir, "run")
	provider.Cache, provider.images = reg.cache, reg.from

	return provider
}
