// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Damage a disk under its private names.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestPrepareDisksTogether(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	var group sync.WaitGroup

	failures := make([]error, 8)

	for i := range failures {
		group.Go(func() { failures[i] = PrepareDisks(dir) })
	}

	group.Wait()

	made := errors.Join(failures...)
	for _, name := range []string{"scratch", workspaceDisk} {
		info, err := os.Stat(filepath.Join(dir, name))
		if made != nil || err != nil || info == nil ||
			info.Size() != diskSize || info.Mode().Perm() != privateFile {
			t.Fatalf("%s: %v, %v", name, info, err)
		}
	}
}

// A disk that is neither an ext4 file system nor empty and marked new is
// refused, and left as it was.
func TestDamagedDiskRefused(t *testing.T) {
	t.Parallel()

	data := bytes.Repeat([]byte("x"), 4096)

	for name, test := range map[string]struct {
		data   []byte
		marked bool
	}{
		"data":             {data, false},
		"marked data":      {data, true},
		"marked late data": {append(make([]byte, 3<<20), 'x'), true},
		"unmarked zeros":   {make([]byte, 4096), false},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, workspaceDisk)

		err := os.WriteFile(path, test.data, privateFile)
		if test.marked {
			err = errors.Join(err, os.WriteFile(path+newMark, nil, privateFile))
		}

		err = errors.Join(err, PrepareDisks(dir))
		if !errors.Is(err, errDamaged) {
			t.Fatalf("%s: %v", name, err)
		}

		//nolint:gosec // The disk is inside the test temporary directory.
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(after, test.data) {
			t.Fatalf("%s changed: %v", name, err)
		}
	}
}

// writeLate puts data into the last megabyte of a disk.
func writeLate(t *testing.T, path string) {
	t.Helper()

	//nolint:gosec // The disk is inside the test temporary directory.
	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	_, err = file.WriteAt([]byte("x"), diskSize-1<<19)

	err = errors.Join(err, file.Close())
	if err != nil {
		t.Fatal(err)
	}
}

// The guest formats the scratch disk, so data in its last megabyte counts too.
func TestScratchWithDataRefused(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, scratchDisk)

	err := PrepareDisks(dir)
	if err != nil {
		t.Fatal(err)
	}

	got, err := scratchArgument(path)
	if err != nil || got != " afakt.scratch.blank=1" {
		t.Fatalf("an empty disk: %q, %v", got, err)
	}

	writeLate(t, path)

	got, err = scratchArgument(path)
	if got != "" || !errors.Is(err, errScratch) {
		t.Fatalf("a disk with data: %q, %v", got, err)
	}

	got, err = scratchArgument(filepath.Join(dir, "absent"))
	if got != "" || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no disk: %q, %v", got, err)
	}
}

func TestPackArgument(t *testing.T) {
	t.Parallel()

	var resources workload.Resources

	plain := packArgument(resources)
	resources.Docker = true

	docker := packArgument(resources)
	if plain != " afakt.packs=fuse" || docker != " afakt.packs=fuse,docker" {
		t.Fatalf("%q, with Docker %q", plain, docker)
	}
}

// Only a local workload with a blank disk marked new gets the script, linked or
// not.
func TestFirstBootGate(t *testing.T) {
	t.Parallel()

	var plan boot

	plan.Assets = t.TempDir()
	path, moved := filepath.Join(plan.Assets, workspaceDisk), filepath.Join(t.TempDir(), "disk")
	made := errors.Join(PrepareDisks(plan.Assets), os.Rename(path, moved),
		os.Rename(path+newMark, moved+newMark), os.Symlink(moved, path), PrepareDisks(plan.Assets))
	local, localErr := plan.firstBoot("panic=1", path)

	used := filepath.Join(t.TempDir(), "used")
	wrote := os.WriteFile(used, append(make([]byte, 3<<20), 'x'), privateFile)
	written, writtenErr := plan.firstBoot("", used)
	_, missingErr := plan.firstBoot("", used+"-missing")

	plan.Managed = true
	managed, managedErr := plan.firstBoot("", path)
	plan.Managed = false
	removed := os.Remove(moved + newMark)
	unmarked, unmarkedErr := plan.firstBoot("", path)

	err := errors.Join(made, localErr, wrote, writtenErr, managedErr, removed, unmarkedErr)
	// The script runs again after a restart, and nobody can answer on a console.
	if err != nil || local != "panic=1"+supervisor.FirstBoot ||
		!strings.Contains(local, "mkfs.ext4 -qF -J size=64 ") {
		t.Fatal(err, local)
	}

	if written != "" || managed != "" || unmarked != "" {
		t.Fatal(written != "", managed != "", unmarked != "")
	}

	if !errors.Is(missingErr, os.ErrNotExist) {
		t.Fatal(missingErr)
	}
}

func TestCommandLinePrintable(t *testing.T) {
	t.Parallel()

	_, script, _ := strings.Cut(supervisor.FirstBoot, ` sh -c "`)
	check := exec.CommandContext(t.Context(), "/bin/sh", "-n")
	check.Stdin = strings.NewReader(strings.TrimSuffix(script, `"`))

	out, err := check.CombinedOutput()
	if err != nil || script == "" {
		t.Fatalf("first boot script: %v, %s", err, out)
	}

	var plan boot

	plan.Assets = t.TempDir()

	err = PrepareDisks(plan.Assets)
	if err != nil {
		t.Fatal(err)
	}

	disk := filepath.Join(plan.Assets, workspaceDisk)

	rapid.Check(t, func(draw *rapid.T) {
		size := rapid.Int64Range(diskSize, scratchSize)
		scratch, work := size.Draw(draw, "scratch"), size.Draw(draw, "work")

		var resources workload.Resources

		resources.Docker = rapid.Bool().Draw(draw, "docker")
		args := fmt.Sprintf("panic=1 afakt.scratch=%d afakt.work=%d", scratch, work)
		line, err := plan.firstBoot(args+packArgument(resources), disk)

		if err != nil || !strings.HasSuffix(line, supervisor.FirstBoot) ||
			strings.ContainsFunc(line, func(r rune) bool { return r < ' ' || r > '~' }) {
			draw.Fatalf("kernel command line: %q, %v", line, err)
		}
	})
}
