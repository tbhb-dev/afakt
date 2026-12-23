// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor launch record.

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmimage/vmimagetest"
)

const fixtureImage = "fixture"

// fixtureRegistry is a registry inside the test with an assets folder that uses
// it.
type fixtureRegistry struct {
	*vmimagetest.Registry

	assets, cache string
	from          source
}

func newFixtureRegistry(t *testing.T) *fixtureRegistry {
	t.Helper()

	var reg fixtureRegistry

	reg.Registry, reg.assets = vmimagetest.New(t), filepath.Join(t.TempDir(), "assets")
	reg.from.prefix = reg.Host() + "/test/afakt"
	reg.from.fetcher.Transport = reg.Transport()
	reg.cache = filepath.Join(t.TempDir(), "cache")

	for _, path := range []string{"workspaces", "oci/blobs"} {
		err := os.MkdirAll(filepath.Join(reg.assets, path), privateDir)
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{scratchDisk, "workspace.ext4"} {
		err := os.WriteFile(filepath.Join(reg.assets, name), nil, privateFile)
		if err != nil {
			t.Fatal(err)
		}
	}

	reg.publish(t, runtime.GOARCH)

	return &reg
}

// publish tags a VM archive that claims to be built for arch, and returns the
// digest of its manifest.
func (reg *fixtureRegistry) publish(t *testing.T, arch string) string {
	t.Helper()

	manifest, _ := reg.Archive(
		t,
		"test/afakt-vm-base-"+runtime.GOARCH,
		vmimagetest.Tar(t, vmimagetest.VMFiles(arch)),
	)

	return manifest.Digest.String()
}

func (reg *fixtureRegistry) plan() boot {
	var plan boot

	plan.Managed = true
	plan.Assets, plan.Cache = reg.assets, reg.cache
	plan.Spec.ImageRef = fixtureImage

	return plan
}

// The built-in images come from the registry once, then from the cache.
func TestPrepareBuiltInImage(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	manifest, layer := reg.Image(t, "test/afakt-base-ubuntu", runtime.GOARCH)
	vm := reg.from.prefix + "-vm-base-" + runtime.GOARCH + "@" + reg.publish(t, runtime.GOARCH)
	plan := reg.plan()
	plan.Spec.ImageRef = "ubuntu"

	for range 2 {
		workload := t.TempDir()

		err := prepareAssets(t.Context(), workload, plan, reg.from)
		if err != nil {
			t.Fatal(err)
		}

		ready, err := plan.finished(workload)
		if err != nil || ready.Spec.ImageRef != "ubuntu@"+manifest.Digest.String() {
			t.Fatalf("image: %q, %v", ready.Spec.ImageRef, err)
		}

		record, err := os.ReadFile(filepath.Join(ready.Assets, vmImageFile))
		if err != nil || string(record) != vm {
			t.Fatalf("VM image record: %q, %v", record, err)
		}

		_, err = os.Stat(filepath.Join(ready.Assets, "oci/blobs/sha256", layer.Digest.Encoded()))
		if err != nil {
			t.Fatal(err)
		}
	}

	// The VM manifest and archive, then the index, manifest, config and layer.
	if got := reg.Downloads(); len(got) != 6 {
		t.Fatalf("downloads: %v", got)
	}
}

func TestHalfWrittenFolder(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	plan := reg.plan()
	workload := t.TempDir()

	// A failed preparation leaves neither a final folder nor a partial one.
	reg.publish(t, "other")

	err := prepareAssets(t.Context(), workload, plan, reg.from)
	if err == nil || !strings.Contains(err.Error(), "failed verification") {
		t.Fatalf("failed fetch accepted: %v", err)
	}

	checkNoFolder(t, workload)

	// A dead caller's partial folder is never what the supervisor reads.
	err = os.Mkdir(filepath.Join(workload, bootDir+"-dead"), privateDir)
	if err != nil {
		t.Fatal(err)
	}

	_, err = plan.finished(workload)
	if !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), "not finished") {
		t.Fatalf("partial folder accepted: %v", err)
	}

	reg.publish(t, runtime.GOARCH)

	err = prepareAssets(t.Context(), workload, plan, reg.from)
	if err != nil {
		t.Fatal(err)
	}

	checkMissingFiles(t, plan, workload)
}

// The supervisor boots nothing from a folder that lacks a file.
func TestSupervisorRefusesIncompleteFolder(t *testing.T) {
	reg := newFixtureRegistry(t)
	plan := reg.plan()
	workload := t.TempDir()

	err := prepareAssets(t.Context(), workload, plan, reg.from)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Remove(filepath.Join(workload, bootDir, "initrd"))
	if err != nil {
		t.Fatal(err)
	}

	t.Chdir(workload)

	_, err = plan.stageImages()
	if err == nil || !strings.Contains(err.Error(), "is missing initrd") {
		t.Fatalf("incomplete folder accepted: %v", err)
	}

	_, err = os.Stat("managed")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("refused folder left marker: %v", err)
	}
}

func TestConcurrentPrepare(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	shared := t.TempDir()

	// The same final folder, then separate folders that share one cache.
	for _, workloads := range [][]string{{shared, shared}, {t.TempDir(), t.TempDir()}} {
		prepareTogether(t, reg, workloads)
	}
}

func prepareTogether(t *testing.T, reg *fixtureRegistry, workloads []string) {
	t.Helper()

	plan := reg.plan()
	results := make(chan error, len(workloads))

	for _, workload := range workloads {
		go func() {
			results <- prepareAssets(t.Context(), workload, plan, reg.from)
		}()
	}

	for range workloads {
		err := <-results
		if err != nil {
			t.Fatal(err)
		}
	}

	for _, workload := range workloads {
		_, err := plan.finished(workload)
		if err != nil {
			t.Fatal(err)
		}

		entries, err := os.ReadDir(workload)
		if err != nil || len(entries) != 1 {
			t.Fatalf("leftover folders: %v, %v", entries, err)
		}
	}
}

func checkMissingFiles(t *testing.T, plan boot, workload string) {
	t.Helper()

	for _, name := range []string{"kernel", "initrd", "base", scratchDisk, "workspace.ext4"} {
		path := filepath.Join(workload, bootDir, name)

		err := os.Rename(path, path+".gone")
		if err != nil {
			t.Fatal(err)
		}

		_, err = plan.finished(workload)
		if err == nil || !strings.Contains(err.Error(), "is missing "+name) {
			t.Fatalf("folder without %s: %v", name, err)
		}

		err = os.Rename(path+".gone", path)
		if err != nil {
			t.Fatal(err)
		}
	}
}

func checkNoFolder(t *testing.T, workload string) {
	t.Helper()

	folders, err := filepath.Glob(filepath.Join(workload, bootDir+"*"))
	if err != nil || len(folders) != 0 {
		t.Fatalf("failed preparation left folders: %v, %v", folders, err)
	}
}

// The caller's context ends a fetch at once.
func TestFetchDeadline(t *testing.T) {
	t.Parallel()

	reg := newFixtureRegistry(t)
	reg.Intercept = func(_ http.ResponseWriter, r *http.Request, _ []byte) bool {
		<-r.Context().Done()

		return true
	}

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	dir := t.TempDir()
	start := time.Now()

	err := prepareAssets(ctx, dir, reg.plan(), reg.from)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 5*time.Second {
		t.Fatalf("expected fetch timeout, got %v", err)
	}

	checkNoFolder(t, dir)
}
