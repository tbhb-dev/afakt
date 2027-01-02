// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package installation_test

import (
	"errors"
	"path/filepath"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/afaktdistrib/internal/adapters/installation"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/programs"
)

type stubPrograms struct {
	folders  programs.Folders
	err      error
	platform string
	ext      string
	pointed  [2]string
	synced   string
}

func (s *stubPrograms) Folders(programs.Lookup) (programs.Folders, error) {
	return s.folders, s.err
}

func (s *stubPrograms) Platform() string              { return s.platform }
func (s *stubPrograms) Executable(name string) string { return name + s.ext }

func (s *stubPrograms) Point(link, target string) error {
	s.pointed = [2]string{link, target}

	return nil
}

func (s *stubPrograms) IsLink(string) (bool, error) { return false, nil }
func (s *stubPrograms) LocksHoldFolders() bool      { return false }
func (s *stubPrograms) Explain(err error) error     { return err }

func (s *stubPrograms) Sync(folder string) error {
	s.synced = folder

	return nil
}

type nextFolderCase struct {
	name      string
	base      programs.Folders
	wantRoot  string
	wantBin   string
	returnErr error
}

func checkNextFolderCase(t *testing.T, testCase nextFolderCase) {
	t.Helper()

	stub := &stubPrograms{
		folders:  testCase.base,
		err:      testCase.returnErr,
		platform: "linux_amd64",
		ext:      ".exe",
		pointed:  [2]string{},
		synced:   "",
	}
	driver := installation.NextDriver(stub)

	got, err := driver.Folders(func(string) (string, bool) { return "", false })
	if !errors.Is(err, testCase.returnErr) {
		t.Fatalf("Folders error = %v, want %v", err, testCase.returnErr)
	}

	if testCase.returnErr != nil {
		return
	}

	want := programs.Folders{
		Root:     filepath.FromSlash(testCase.wantRoot),
		Commands: filepath.FromSlash(testCase.wantBin),
	}
	if got != want {
		t.Fatalf("Folders = %+v, want %+v", got, want)
	}

	if got.Root == testCase.base.Root || got.Commands == testCase.base.Commands {
		t.Fatalf("Folders %+v shares a path with base %+v", got, testCase.base)
	}

	if driver.Platform() != "linux_amd64" || driver.Executable("afakt") != "afakt.exe" {
		t.Fatalf(
			"metadata not delegated: %q, %q",
			driver.Platform(),
			driver.Executable("afakt"),
		)
	}

	check(t, driver.Point("a", "b"))
	check(t, driver.Sync("dir"))

	if stub.pointed != [2]string{"a", "b"} || stub.synced != "dir" {
		t.Fatalf("operations not delegated: pointed=%v synced=%q", stub.pointed, stub.synced)
	}
}

func TestNextDriverIsolatesFolders(t *testing.T) {
	t.Parallel()

	none := programs.Folders{Root: "", Commands: ""}

	for _, test := range []nextFolderCase{
		{
			name: "linux default",
			base: programs.Folders{
				Root:     "/home/u/.local/share/afaktup",
				Commands: "/home/u/.local/bin",
			},
			wantRoot:  "/home/u/.local/share/afaktup-next",
			wantBin:   "/home/u/.local/share/afaktup-next/bin",
			returnErr: nil,
		},
		{
			name:      "linux custom xdg",
			base:      programs.Folders{Root: "/data/afaktup", Commands: "/home/u/.local/bin"},
			wantRoot:  "/data/afaktup-next",
			wantBin:   "/data/afaktup-next/bin",
			returnErr: nil,
		},
		{
			name: "macos",
			base: programs.Folders{
				Root:     "/Users/u/Library/Application Support/dev.afaktup",
				Commands: "/Users/u/.local/bin",
			},
			wantRoot:  "/Users/u/Library/Application Support/dev.afaktup-next",
			wantBin:   "/Users/u/Library/Application Support/dev.afaktup-next/bin",
			returnErr: nil,
		},
		{
			name: "commands inside the root",
			base: programs.Folders{
				Root: "/local/Programs/afakt", Commands: "/local/Programs/afakt/current",
			},
			wantRoot:  "/local/Programs/afakt-next",
			wantBin:   "/local/Programs/afakt-next/current",
			returnErr: nil,
		},
		{
			name:      "missing home",
			base:      none,
			wantRoot:  "",
			wantBin:   "",
			returnErr: programs.ErrNoHome,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			checkNextFolderCase(t, test)
		})
	}
}

func TestNextDriverAgainstHostDriver(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	lookup := func(name string) (string, bool) {
		if name == "HOME" || name == "LOCALAPPDATA" {
			return home, true
		}

		return "", false
	}

	base := programs.New()
	present, err := base.Folders(lookup)
	check(t, err)

	next, err := installation.NextDriver(base).Folders(lookup)
	check(t, err)

	if next.Root == present.Root || next.Commands == present.Commands {
		t.Fatalf("next %+v shares a folder with present %+v", next, present)
	}

	inside := "bin"
	if filepath.Dir(present.Commands) == present.Root {
		inside = filepath.Base(present.Commands)
	}

	if want := filepath.Join(next.Root, inside); next.Commands != want {
		t.Fatalf("next.Commands = %q, want %q", next.Commands, want)
	}
}
