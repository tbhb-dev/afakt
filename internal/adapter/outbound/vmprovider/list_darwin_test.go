// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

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

	// "one" is running, then its command ends, then it loses its supervisor. The
	// later listings show that the earlier ones removed nothing.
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
		{"one lost -", func() {}},
	} {
		found, skipped, err := provider.List()

		var got strings.Builder

		for _, item := range found {
			code := "-"
			if item.ExitCode != nil {
				code = strconv.Itoa(*item.ExitCode)
			}

			fmt.Fprintf(&got, "%s %s %s %s;", item.ID, item.State, code, item.Image)
		}

		want := step.want + " ;older lost - alpine;"
		if err != nil || got.String() != want || len(skipped) != 1 || skipped[0].Dir != debris {
			t.Fatalf("list: %q, %+v, %v", got.String(), skipped, err)
		}

		step.next()
	}
}
