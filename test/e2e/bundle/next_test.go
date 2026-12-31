// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package bundle_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
)

// An installed afaktup runs every program of a release with --version before it
// uses the release, and refuses the release if one fails. So each new program
// answers from the packed archive with the release's version, and needs no home
// folder, setting, server, or terminal for that.
func TestNewProgramsOfArchive(t *testing.T) {
	t.Parallel()

	path := packHost(t, t.TempDir())

	archive, err := os.Open(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = archive.Close() }()

	folder := filepath.Join(t.TempDir(), "release")

	err = installation.Unpack(archive, folder)
	if err != nil {
		t.Fatal(err)
	}

	logSizes(t, path, folder)

	// The installer requires this answer of afakt to be the release's version.
	version := answer(t, filepath.Join(folder, executable("afakt", host)))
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
}

// answer runs program with --version, without input and with an empty environment,
// apart from the variable that Windows needs to start a program. It requires the
// exit status 0, and returns what the program printed.
func answer(t *testing.T, program string) string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	var stderr strings.Builder

	//nolint:gosec // A program of the archive.
	command := exec.CommandContext(ctx, program, "--version")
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
