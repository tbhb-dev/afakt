// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundle_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/domain/release"
	driverprograms "go.tbhb.dev/afakt/internal/driver/programs"
	programshost "go.tbhb.dev/afakt/internal/driver/programs/host"
)

// Every executable in the Linux release must pass the installer's trial.
func TestActivationOfLinuxArchive(t *testing.T) {
	t.Parallel()

	if host != "linux_amd64" {
		t.Skip("the linux_amd64 release needs a Linux x86-64 host")
	}

	version := strings.TrimSpace(run(t, built(t, afakt), "--version"))
	root := t.TempDir()
	folders := driverprograms.Folders{Root: root, Commands: filepath.Join(root, "bin")}
	inst := installation.New(folders, programshost.Driver{})
	folder := inst.Folder(version)

	err := os.MkdirAll(filepath.Dir(folder), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	path := packHost(t, t.TempDir())

	archive, err := os.Open(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = archive.Close() }()

	err = installation.Unpack(archive, folder)
	if err != nil {
		t.Fatal(err)
	}

	err = inst.Try(t.Context(), release.Current, version)
	if err != nil {
		t.Fatal(err)
	}

	checkCommands(t, inst, folders.Commands, version)

	// Require the executable even though the installer permits bundles without it.
	t.Log(strings.TrimSpace(run(t, filepath.Join(folder, "cloud-hypervisor"), "--version")))
}

// checkCommands links what afaktup links. The other programs of the release, the
// new ones among them, get no command.
func checkCommands(t *testing.T, inst installation.Installation, commands, version string) {
	t.Helper()

	for _, link := range []release.Program{release.Current, release.Updater} {
		err := errors.Join(inst.Use(t.Context(), link, version), inst.Link(t.Context(), link))
		if err != nil {
			t.Fatal(err)
		}
	}

	entries, err := os.ReadDir(commands)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	if want := []string{afakt, updater}; !slices.Equal(names, want) {
		t.Errorf("commands %q, want %q", names, want)
	}
}
