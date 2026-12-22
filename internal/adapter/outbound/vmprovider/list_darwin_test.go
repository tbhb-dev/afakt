// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Write the private folder records.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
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

	// The second listing shows that the first one removed nothing.
	for _, first := range []workload.LocalState{workload.LocalRunning, workload.LocalLost} {
		found, skipped, err := provider.List()

		var got strings.Builder

		for _, item := range found {
			fmt.Fprintf(&got, "%s %s %s;", item.ID, item.State, item.Image)
		}

		want := "one " + string(first) + " ;older lost alpine;"
		if err != nil || got.String() != want || len(skipped) != 1 || skipped[0].Dir != debris {
			t.Fatalf("list: %q, %+v, %v", got.String(), skipped, err)
		}

		end()
	}
}
