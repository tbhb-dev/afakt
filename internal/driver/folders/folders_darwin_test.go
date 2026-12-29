// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package folders_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	_ "embed"

	"go.tbhb.dev/afakt/internal/driver/folders"
)

const (
	macUserDir  = "Library/Application Support/dev.afakt"
	relativeDir = "relative"
	socketLimit = 103
)

func environment(home string) folders.Lookup {
	return func(name string) (string, bool) { return home, name == "HOME" && home != "" }
}

func TestResolve(t *testing.T) {
	t.Parallel()

	const home, moved = "/home", "/moved"

	run := "/" + macUserDir + "/run"
	fits := "/" + strings.Repeat("h", socketLimit-1-len(run+"/server.sock"))

	// Only the environment moves the database, and nothing moves the socket.
	for _, test := range []struct{ home, file, override, store, socket string }{
		{home, "", "", home + run, home + run},
		{home, "/file", "", home + run, home + run},
		{home, relativeDir, moved, moved + "/run", home + run},
		{home, "", relativeDir, relativeDir + "/run", home + run},
		{fits, "", "", fits + run, fits + run},
		{fits + "h", "", "", fits + "h" + run, ""},
		{"", "", "", "", ""},
		{"", "/file", "", "", ""},
	} {
		// Only an absolute folder gets the socket for supervisors.
		link := map[bool]string{true: test.store + "/link.sock"}[filepath.IsAbs(test.store)]
		socket := map[bool]string{true: test.socket + "/server.sock"}[test.socket != ""]

		assets := folders.Assets{File: test.file, Env: test.override}

		got, err := folders.Resolver{}.Resolve(environment(test.home), assets, false)
		if err != nil || got.Store != test.store || got.Link != link || got.Socket != socket {
			t.Errorf("%+v: got %+v, %v", test, got, err)
		}
	}
}

// Local workloads keep their sockets in the temporary directory.
func TestLocal(t *testing.T) {
	t.Chdir(t.TempDir())

	workdir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	home := t.TempDir()
	support, own := filepath.Join(home, macUserDir), filepath.Join(workdir, "own")

	for _, test := range []struct{ file, override, assets, state, logs, link string }{
		{"", "", support, support + "/state", home + "/Library/Logs/dev.afakt", support},
		{own, "", own, own + "/local", "", support},
		{"file", own, own, own + "/local", "", own},
		{"own", "", own, own + "/local", "", support},
	} {
		assets := folders.Assets{File: test.file, Env: test.override}
		got, err := folders.Resolver{}.Local(t.Context(), environment(home), assets)
		paths := [...]string{got.Assets, got.State, got.Logs, got.Link, got.Cache}
		want := [...]string{
			test.assets, test.state, test.logs, test.link + "/run/link.sock",
			home + "/Library/Caches/dev.afakt",
		}

		if err != nil || paths != want {
			t.Errorf("%+v: got %+v, %v", test, got, err)
		}

		logs := ""
		if test.logs != "" {
			logs = test.logs + "/managed"
		}

		if got.Managed != filepath.Dir(test.state)+"/managed" || got.ManagedLogs != logs {
			t.Errorf("%+v: managed folders %q and %q", test, got.Managed, got.ManagedLogs)
		}

		if !filepath.IsAbs(got.Runtime) || got.Runtime == support+"/run" {
			t.Errorf("%+v: runtime folder %q", test, got.Runtime)
		}
	}
}

// Even with a folder of the operator's own, local workloads need a home.
func TestLocalNeedsAbsoluteHome(t *testing.T) {
	t.Parallel()

	for _, home := range []string{"", relativeDir} {
		assets := folders.Assets{File: "", Env: "/own"}

		_, err := folders.Resolver{}.Local(t.Context(), environment(home), assets)
		if !errors.Is(err, os.ErrInvalid) {
			t.Errorf("home %q: %v", home, err)
		}
	}
}

//go:embed testdata/matrix_darwin.txt
var matrix string

func TestFolderMatrix(t *testing.T) {
	t.Chdir(t.TempDir())

	temp, err := exec.CommandContext(t.Context(), "/usr/bin/getconf", "DARWIN_USER_TEMP_DIR").
		Output()
	if err != nil {
		t.Fatal(err)
	}

	checkMatrix(t, matrix, "/", map[string]string{
		filepath.Clean(strings.TrimSpace(string(temp))): "$TEMP",
	})
}
