// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundle_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/program"
)

// An installed afaktup runs every program of a release with --version before it
// uses the release, and refuses the release if one fails. So each new program
// answers from the packed archive with the release's version, and needs no home
// folder, setting, server, or terminal for that. Installed, it also holds that
// version, apart from the workload proxy. Windows runs only this test of the
// bundle in CI, so it's checked here.
func TestNewProgramsOfArchive(t *testing.T) {
	t.Parallel()

	path := packHost(t, t.TempDir())

	archive, err := os.Open(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = archive.Close() }()

	// The place where afaktup puts a version.
	release := strings.TrimSpace(run(t, built(t, afakt), "--version"))
	folder := filepath.Join(t.TempDir(), program.Versions, release)

	err = errors.Join(os.Mkdir(filepath.Dir(folder), 0o750), installation.Unpack(archive, folder))
	if err != nil {
		t.Fatal(err)
	}

	logSizes(t, path, folder)

	// The installer requires this answer of afakt to be the release's version.
	version := answer(t, filepath.Join(folder, executable(afakt, host)))
	if strings.TrimSpace(version) == "" {
		t.Fatal("afakt gives no version")
	}

	for _, name := range next() {
		got := answer(t, filepath.Join(folder, executable(name, host)))
		t.Logf("%s: %s --version prints %q", host, executable(name, host), got)

		if got != version {
			t.Errorf("%s prints %q, and afakt prints %q", name, got, version)
		}
	}

	lock, err := files.TryLock(filepath.Join(folder, program.InUse), files.Exclusive)
	if err != nil || lock == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	defer func() { _ = lock.Unlock() }()

	for _, name := range next() {
		checkHold(t, name, filepath.Join(folder, executable(name, host)), version)
	}
}

// answer runs program with --version, without input and with an empty environment,
// apart from the variable that Windows needs to start a program. It requires the
// exit status 0, and returns what the program printed.
func answer(t *testing.T, program string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	var stderr strings.Builder

	command := archived(ctx, program, "--version")
	command.Env = []string{"SystemRoot=" + os.Getenv("SystemRoot")}
	command.Dir, command.Stderr = t.TempDir(), &stderr

	out, err := command.Output()
	if err != nil {
		t.Fatalf("%s --version: %v\n%s", program, err, stderr.String())
	}

	return string(out)
}

// logSizes records the size of the archive, and of what it unpacks to.
func logSizes(t *testing.T, archive, folder string) {
	t.Helper()

	packed, err := os.Stat(archive)
	if err != nil || packed == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}

	var unpacked int64

	for _, entry := range entries {
		info, err := entry.Info()
		if err != nil || info == nil {
			t.Fatal(err)

			return // For the nil analyzer.
		}

		unpacked += info.Size()
	}

	t.Logf("%s: the archive has %d bytes, and unpacks to %d bytes", host, packed.Size(), unpacked)
}
