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

	"go.tbhb.dev/afakt/internal/domain/workload"
)

func summary(view workload.LocalView) string {
	var out strings.Builder

	code := "-"
	if view.ExitCode != nil {
		code = strconv.Itoa(*view.ExitCode)
	}

	fmt.Fprintf(&out, "%s %s %s@%s %s %v", view.State, code, view.Image, view.ImageDigest,
		view.VMImage, view.Command)

	for _, disk := range view.Disks {
		fmt.Fprintf(&out, " %s:%d:%t", disk.Name, disk.SizeBytes, disk.UsedBytes > 0)
	}

	for _, bad := range view.Damaged {
		fmt.Fprintf(&out, " !%s", bad.Record)
	}

	return out.String()
}

// runningFolder writes the folder of a held workload, and returns a function that
// writes one of its files.
func runningFolder(t *testing.T, dir string) func(name, data string) {
	t.Helper()

	write := func(name, data string) {
		err := errors.Join(
			os.MkdirAll(filepath.Join(dir, bootDir), privateDir),
			os.WriteFile(filepath.Join(dir, name), []byte(data), privateFile),
		)
		if err != nil {
			t.Fatal(err)
		}
	}

	var record boot

	record.Spec.ImageRef = "alpine"
	record.Spec.Command = []string{"true"}
	record.Spec.Labels = map[string]string{idLabel: "one"}

	err := writeBoot(dir, record)
	if err != nil {
		t.Fatal(err)
	}

	write("boot/image", "alpine@sha256:abc\n")
	write("boot/vm-image", "vm@sha256:def\n")
	write("work", "data")

	return write
}

func TestView(t *testing.T) {
	t.Parallel()

	provider, end := localFolder(t)
	dir := provider.Folder("one")
	write := runningFolder(t, dir)

	err := keepRefs(dir)
	if err != nil {
		t.Fatal(err)
	}

	const images = " alpine@sha256:abc vm@sha256:def [true] work:4:true"

	for _, step := range []struct {
		want string
		next func()
	}{
		{"running -" + images, func() { write(exitedRecord, "7") }},
		{"exited 7" + images, func() { write(exitedRecord, "seven") }},
		{"exited -" + images + " !exited", end},
		// The supervisor's end can take its boot assets away.
		{"lost -" + images, func() {
			err := os.RemoveAll(filepath.Join(dir, bootDir))
			if err != nil {
				t.Fatal(err)
			}
		}},
		{"lost -" + images, func() { write("spec", "{") }},
		{"lost - alpine@sha256:abc vm@sha256:def [] work:4:true !spec", func() {}},
	} {
		view, err := provider.View("one")
		if got := summary(view); err != nil || got != step.want {
			t.Fatalf("view: %q, want %q, %v", got, step.want, err)
		}

		step.next()
	}

	_, err = provider.View("missing")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unknown ID: %v", err)
	}
}
