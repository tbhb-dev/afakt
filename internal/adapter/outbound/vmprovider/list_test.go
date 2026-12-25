// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Write the private folder records.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/driver/files/host"
)

func TestList(t *testing.T) {
	t.Parallel()

	provider, end := localFolder(t)
	past := time.Now().Add(-time.Hour)

	var record boot

	record.Spec.ImageRef = "alpine@sha256:abc"
	record.Spec.Labels = map[string]string{idLabel: "older"}
	older, debris := provider.Folder("older"), provider.Folder("debris")
	// "older" lost its supervisor, "starting" is being made and "debris" never was.
	err := errors.Join(
		os.Mkdir(older, privateDir),
		writeBoot(older, record),
		os.Chtimes(filepath.Join(older, "spec"), past, past),
		os.Mkdir(provider.Folder("starting"), privateDir),
		os.Mkdir(debris, privateDir),
		os.Chtimes(debris, past, past),
	)
	if err != nil {
		t.Fatal(err)
	}

	// "one" is running, then its command ends, then its supervisor does. The later
	// listings show that the earlier ones removed nothing.
	for _, step := range []struct {
		want string
		next func()
	}{
		{"one running -", func() {
			path := filepath.Join(provider.Folder("one"), exitedRecord)

			err := os.WriteFile(path, []byte("7"), privateFile)
			if err != nil {
				t.Fatal(err)
			}
		}},
		{"one exited 7", end},
		{"one exited 7", func() {}},
	} {
		found, skipped, err := provider.List()

		got := summarize(found)
		checkView(t, provider, got)

		want := step.want + " ;older lost - alpine;"
		if err != nil || got != want || len(skipped) != 1 || skipped[0].Dir != debris {
			t.Fatalf("list: %q, %+v, %v", got, skipped, err)
		}

		step.next()
	}

	checkOlder(t, provider)
}

// checkOlder views "older" without an exit record. Then it holds it, and gives it
// a record that can't be read.
func checkOlder(t *testing.T, provider Provider) {
	t.Helper()

	view, err := provider.View("older")
	if err != nil || view.State != workload.LocalLost || view.ExitCode != nil {
		t.Fatalf("view without a saved status: %+v, %v", view, err)
	}

	// Only an ended main process leaves an exit record, even a damaged one.
	dir := provider.Folder("older")
	path := filepath.Join(dir, ownerLock)
	createErr := files.Create(path)

	lock, lockErr := host.New().TryLock(path, files.Exclusive)
	if lockErr == nil {
		defer func() { _ = lock.Close() }()
	}

	err = errors.Join(createErr, lockErr,
		os.WriteFile(filepath.Join(dir, exitedRecord), []byte("?"), privateFile))
	view, viewErr := provider.View("older")

	err = errors.Join(err, viewErr)
	if err != nil || view.State != workload.LocalExited || len(view.Damaged) != 1 {
		t.Fatalf("damaged exit record: %+v, %v", view, err)
	}

	// A lock that can't be opened, here a link to itself, leaves the state unknown.
	err = errors.Join(os.Remove(path), os.Symlink(path, path))

	view, viewErr = provider.View("older")
	if errors.Join(err, viewErr) != nil || view.State != workload.LocalUnknown {
		t.Fatalf("damaged owner lock: %+v, %v, %v", view, err, viewErr)
	}
}

// summarize writes one part for each workload.
func summarize(found []workload.Local) string {
	var out strings.Builder

	for _, item := range found {
		code := "-"
		if item.ExitCode != nil {
			code = strconv.Itoa(*item.ExitCode)
		}

		fmt.Fprintf(&out, "%s %s %s %s;", item.ID, item.State, code, item.Image)
	}

	return out.String()
}

// checkView holds View to the state that List gives for "one".
func checkView(t *testing.T, provider Provider, listed string) {
	t.Helper()

	view, err := provider.View("one")
	if err != nil || !strings.HasPrefix(listed, summarize([]workload.Local{view.Local})) {
		t.Fatalf("view: %+v, %v", view, err)
	}
}
