// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"pgregory.net/rapid"

	_ "embed"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

const (
	homeEnv     = "HOME"
	dataEnv     = "XDG_DATA_HOME"
	stateEnv    = "XDG_STATE_HOME"
	cacheEnv    = "XDG_CACHE_HOME"
	runtimeEnv  = "XDG_RUNTIME_DIR"
	relativeDir = "relative"
	ownDir      = "/own"
	socketLimit = 107
)

func environment(env map[string]string) folders.Lookup {
	return func(name string) (string, bool) {
		value, ok := env[name]

		return value, ok
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()

	const homeState = "/home/user/.local/state/afakt"

	env := map[string]string{
		homeEnv: "/home/user", dataEnv: relativeDir, stateEnv: relativeDir,
		cacheEnv: relativeDir, runtimeEnv: relativeDir,
	}

	want := folders.Folders{
		SystemConfig: "", UserConfig: "", ServiceState: "", ServiceLogs: "",
		Managed: "", ManagedLogs: "", // Only Local sets these.
		Assets: "/home/user/.local/share/afakt/workloads",
		State:  homeState, Logs: homeState,
		Cache: "/home/user/.cache/afakt", Store: homeState, Socket: "",
		Link:    "/home/user/.local/state/afakt/link.sock",
		Runtime: "/home/user/.local/state/afakt/run",
	}
	check := func(name, file, override string) {
		t.Helper()

		assets := folders.Assets{File: file, Env: override}

		got, err := folders.Resolver{}.Resolve(environment(env), assets, false)
		if err != nil || got != want {
			t.Errorf("%s: got %+v, %v, want %+v", name, got, err, want)
		}
	}

	check("relative paths", "", "")

	env[dataEnv], env[stateEnv] = "/data", "/state"
	env[cacheEnv], env[runtimeEnv] = "/cache", "/runtime"

	want.Assets, want.State, want.Logs = "/data/afakt/workloads", "/state/afakt", "/state/afakt"
	want.Cache, want.Runtime = "/cache/afakt", "/runtime/afakt"
	want.Store, want.Link = want.State, "/state/afakt/link.sock"

	check("absolute paths", "", "")

	env["STATE_DIRECTORY"] = "/unit/state:/other"
	env["LOGS_DIRECTORY"], env["RUNTIME_DIRECTORY"] = "/unit/logs", "/unit/run"

	want.State, want.Store, want.Logs, want.Runtime = "/unit/state", "/unit/state", "/unit/logs", "/unit/run"
	want.Link = "/unit/state/link.sock"

	check("unit", "", "")

	want.Assets, want.Store = "/file", "/file/run"

	check("assets from a file", "/file", "")

	want.Assets, want.Store = "/override", "/override/run"
	want.Link = "/override/run/link.sock"

	check("environment", "/file", "/override")
}

// An empty or relative folder would put a workload's disks, keys or sockets into
// the working directory.
func TestLocal(t *testing.T) {
	t.Parallel()

	workdir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	rapid.Check(t, func(trial *rapid.T) {
		env := map[string]string{}
		for _, name := range []string{homeEnv, dataEnv, stateEnv, cacheEnv, runtimeEnv} {
			env[name] = rapid.SampledFrom([]string{"", relativeDir, "/" + name}).Draw(trial, name)
		}

		override := rapid.SampledFrom([]string{"", relativeDir, ownDir}).Draw(trial, "override")
		// The loader refuses a relative folder from a file.
		file := rapid.SampledFrom([]string{"", "/file"}).Draw(trial, "file")
		assets := folders.Assets{File: file, Env: override}
		own := map[string]string{
			"": file, relativeDir: filepath.Join(workdir, relativeDir), ownDir: ownDir,
		}[override]

		got, err := folders.Resolver{}.Local(t.Context(), environment(env), assets)
		if errors.Is(err, os.ErrInvalid) && !filepath.IsAbs(env[homeEnv]) {
			return
		}

		absolute := !slices.ContainsFunc([]string{got.Assets, got.State, got.Cache, got.Runtime},
			func(path string) bool { return !filepath.IsAbs(path) })
		if err != nil || !absolute {
			trial.Fatalf("%v, %+v: got %+v, %v, want absolute folders", env, assets, got, err)
		}

		checkLocalState(trial, got, own)

		server, _ := folders.Resolver{}.Resolve(environment(env), assets, false)
		checkLocalLink(trial, got.Link, server, override)

		placed := []string{got.Assets, got.State, got.Logs}
		if own != "" && !slices.Equal(placed, []string{own, own + "/local", ""}) {
			trial.Errorf("%v, %+v: got %+v, want the state in %q", env, assets, got, own)
		}
	})
}

func checkLocalState(trial *rapid.T, got folders.Folders, own string) {
	logs := ""
	if got.Logs != "" {
		logs = filepath.Join(got.Logs, "managed")
	}

	// The workloads from the server have folders of their own.
	if got.Managed != filepath.Join(filepath.Dir(got.State), "managed") ||
		got.ManagedLogs != logs || got.Managed == got.State {
		trial.Errorf(
			"managed state %q and logs %q beside %q",
			got.Managed,
			got.ManagedLogs,
			got.State,
		)
	}

	if own == "" && got.State != filepath.Join(filepath.Dir(got.Assets), "local") {
		trial.Errorf("state %q is not beside assets %q", got.State, got.Assets)
	}

	for _, other := range []string{got.Runtime, got.Logs, got.Cache, got.Link} {
		rel, err := filepath.Rel(got.State, other)
		if err == nil && filepath.IsLocal(rel) {
			trial.Errorf("state %q contains %q", got.State, other)
		}
	}
}

func checkLocalLink(trial *rapid.T, link string, server folders.Folders, override string) {
	var wantLink string

	switch {
	case filepath.IsAbs(override):
		wantLink = filepath.Join(override, "run", "link.sock")
	case override == "" && filepath.IsAbs(server.State):
		wantLink = filepath.Join(server.State, "link.sock")
	}

	if link != wantLink || server.Link != wantLink {
		trial.Errorf(
			"local link %q, server link %q, want both %q",
			link,
			server.Link,
			wantLink,
		)
	}
}

//go:embed testdata/matrix_linux.txt
var matrix string

func TestFolderMatrix(t *testing.T) {
	t.Chdir(t.TempDir())

	checkMatrix(t, matrix, "/", nil)
}
