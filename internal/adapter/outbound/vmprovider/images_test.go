// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private supervisor launch record.

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const fixtureImage = "fixture"

//nolint:paralleltest // Sets PATH for the fake registry client.
func TestCachedArchiveVerification(t *testing.T) {
	dir, digest := cachedArchiveFixture(t)
	plan := fixturePlan(dir)

	first := t.TempDir()

	err := prepareAssets(t.Context(), first, plan, imagesScript)
	if err != nil {
		t.Fatalf("valid cached archive rejected: %v", err)
	}

	_, err = plan.finished(first)
	if err != nil {
		t.Fatal(err)
	}

	used, err := os.ReadFile(filepath.Join(first, "vm-image")) //nolint:gosec // A test folder.
	if err != nil || string(used) != digest+"\n" {
		t.Fatalf("recorded image %q: %v", used, err)
	}

	corruptCache(t, dir)

	second := t.TempDir()
	log := filepath.Join(second, "log")

	err = prepareAssets(t.Context(), second, plan, "exec 2>'"+log+"'\n"+imagesScript)
	if err == nil || !strings.Contains(err.Error(), "VM archive failed verification for "+digest) {
		t.Fatalf("changed cached archive: %v", err)
	}

	diagnostic, err := os.ReadFile(log) //nolint:gosec // Inside the test directory.
	if err != nil || !strings.Contains(string(diagnostic), digest) {
		t.Fatalf("verification error omits %s: %s %v", digest, diagnostic, err)
	}

	checkNoFolder(t, second)
	checkNoRecord(t, second)
}

// A create works without the record of its image, so a write of it that fails
// doesn't fail the create.
//
//nolint:paralleltest // Sets PATH for the fake registry client.
func TestImageRecordNotWritten(t *testing.T) {
	dir, _ := cachedArchiveFixture(t)
	plan := fixturePlan(dir)
	workload := t.TempDir()

	// No write can replace a folder that has a file.
	err := os.MkdirAll(filepath.Join(workload, imageRecord, "file"), privateDir)
	if err == nil {
		err = prepareAssets(t.Context(), workload, plan, imagesScript)
	}

	if err != nil {
		t.Fatal(err)
	}

	// The script's own write fails too.
	err = prepareAssets(t.Context(), t.TempDir(), plan, "ln -s none/such vm-image\n"+imagesScript)
	if err != nil {
		t.Fatal(err)
	}
}

//nolint:paralleltest // Sets PATH for the fake registry client.
func TestHalfWrittenFolder(t *testing.T) {
	dir, _ := cachedArchiveFixture(t)
	plan := fixturePlan(dir)
	workload := t.TempDir()

	// A failed preparation leaves neither a final folder nor a partial one.
	err := prepareAssets(t.Context(), workload, plan, "touch kernel initrd base; exit 1")
	if err == nil {
		t.Fatal("failed fetch accepted")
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

	err = prepareAssets(t.Context(), workload, plan, imagesScript)
	if err != nil {
		t.Fatal(err)
	}

	checkMissingFiles(t, plan, workload)
}

// The supervisor boots nothing from a folder that lacks a file.
func TestSupervisorRefusesIncompleteFolder(t *testing.T) {
	dir, _ := cachedArchiveFixture(t)
	plan := fixturePlan(dir)
	workload := t.TempDir()

	err := prepareAssets(t.Context(), workload, plan, imagesScript)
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

//nolint:paralleltest // Sets PATH for the fake registry client.
func TestConcurrentPrepare(t *testing.T) {
	dir, _ := cachedArchiveFixture(t)
	plan := fixturePlan(dir)
	shared := t.TempDir()

	// The same final folder, then separate folders that share one cache.
	for _, workloads := range [][]string{{shared, shared}, {t.TempDir(), t.TempDir()}} {
		prepareTogether(t, plan, workloads)
	}
}

func prepareTogether(t *testing.T, plan boot, workloads []string) {
	t.Helper()

	results := make(chan error, len(workloads))

	for _, workload := range workloads {
		go func() {
			results <- prepareAssets(t.Context(), workload, plan, imagesScript)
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
		if err != nil || len(entries) != 2 { // The boot folder and vm-image.
			t.Fatalf("leftover folders: %v, %v", entries, err)
		}
	}
}

func checkMissingFiles(t *testing.T, plan boot, workload string) {
	t.Helper()

	for _, name := range []string{"kernel", "initrd", "base", "scratch", "workspace.ext4"} {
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

func fixturePlan(dir string) boot {
	var plan boot

	plan.Managed = true
	plan.Assets = filepath.Join(dir, "assets")
	plan.Spec.ImageRef = fixtureImage

	return plan
}

// A changed archive with a matching inner checksum must fail before boot.
func corruptCache(t *testing.T, dir string) {
	t.Helper()

	change := exec.CommandContext(t.Context(), "/bin/bash", "-ec", `
printf 'changed\n' > base
shasum -a 256 architecture base kernel initrd > SHA256SUMS
tar -cf archive.tar architecture base kernel initrd SHA256SUMS
cache=(../assets/*.tar)
mv archive.tar "${cache[0]}"
`)
	change.Dir = filepath.Join(dir, "fixture")

	output, err := change.CombinedOutput()
	if err != nil {
		t.Fatalf("change fixture: %v: %s", err, output)
	}
}

func checkNoFolder(t *testing.T, workload string) {
	t.Helper()

	folders, err := filepath.Glob(filepath.Join(workload, bootDir+"*"))
	if err != nil || len(folders) != 0 {
		t.Fatalf("failed preparation left folders: %v, %v", folders, err)
	}
}

func checkNoRecord(t *testing.T, workload string) {
	t.Helper()

	_, err := os.Lstat(filepath.Join(workload, imageRecord))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed preparation recorded an image: %v", err)
	}
}

func cachedArchiveFixture(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()

	// Create a registry manifest and its cached archive without network access.
	setup := exec.CommandContext(t.Context(), "/bin/bash", "-ec", `
mkdir assets fixture bin
touch assets/scratch assets/workspace.ext4
mkdir -p assets/workspaces assets/oci/blobs
cd fixture
printf '%s\n' "$1" > architecture
touch base kernel initrd
shasum -a 256 architecture base kernel initrd > SHA256SUMS
tar -cf archive.tar architecture base kernel initrd SHA256SUMS
layer=$(shasum -a 256 archive.tar)
printf '{"layers":[{"mediaType":"application/vnd.afakt.vm.v1.tar","digest":"sha256:%s"}]}' \
  "${layer%% *}" > manifest.json
digest=$(shasum -a 256 manifest.json)
cp archive.tar "../$1.tar"
mv archive.tar "../assets/$1-${digest%% *}.tar"

cat > ../bin/oras <<'EOF'
#!/bin/bash
set -euo pipefail
case "$1" in
resolve)
  digest=$(shasum -a 256 "$VM_MANIFEST")
  printf 'sha256:%s\n' "${digest%% *}"
  ;;
manifest)
  test "$2" = fetch
  test "$3" = --output
  cp "$VM_MANIFEST" "$4"
  ;;
pull)
  cp "${VM_MANIFEST%/*/*}"/*.tar .
  ;;
*) exit 1 ;;
esac
EOF
chmod 700 ../bin/oras
printf 'sha256:%s' "${digest%% *}"
`, "fixture", runtime.GOARCH)
	setup.Dir = dir

	output, err := setup.CombinedOutput()
	if err != nil {
		t.Fatalf("create fixture: %v: %s", err, output)
	}

	t.Setenv("VM_MANIFEST", filepath.Join(dir, "fixture", "manifest.json"))
	t.Setenv("PATH", filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))

	return dir, string(output)
}

// A registry client's output can carry a credential, so only the script's own
// reason reaches the error.
func TestFetchErrorReason(t *testing.T) {
	bin := t.TempDir()

	client := "#!/bin/sh\necho 'https://user:hunter2@registry.invalid?token=hunter2' >&2\nexit 1\n"
	//nolint:gosec // A stand-in registry client in the test directory.
	err := os.WriteFile(filepath.Join(bin, "oras"), []byte(client), 0o700)
	// Without the client the error has the same reason, so check the write.
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PATH", bin)

	plan := fixturePlan(bin)

	err = prepareAssets(t.Context(), t.TempDir(), plan, imagesScript)
	if err == nil || !strings.Contains(err.Error(), "VM manifest resolve failed") ||
		strings.Contains(err.Error(), "hunter2") {
		t.Fatalf("fetch error: %v", err)
	}

	long := "printf -v pad '%2000s'; echo \"${pad// /x}\" >" + reasonFile + "; exit 1"

	err = prepareAssets(t.Context(), t.TempDir(), plan, long)
	if err == nil || strings.Count(err.Error(), "x") < reasonLimit ||
		len(err.Error()) > reasonLimit+100 {
		t.Fatalf("unbounded reason: %v", err)
	}
}

// A failed pull precedes disk creation. Retrying the same launch must be safe.
func TestFetchRetry(t *testing.T) {
	dir := t.TempDir()

	var plan boot

	plan.Managed = true

	// With no registry client available the embedded pull must fail.
	t.Setenv("PATH", t.TempDir())

	err := prepareAssets(t.Context(), dir, plan, imagesScript)
	if err == nil {
		t.Fatal("failed fetch accepted")
	}

	checkNoFolder(t, dir)

	err = prepareAssets(t.Context(), dir, plan, "echo resolved")
	if err != nil {
		t.Fatal(err)
	}
}

func TestFetchDeadline(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	var plan boot

	plan.Managed = true

	start := time.Now()

	err := prepareAssets(ctx, dir, plan, "sleep 10 & wait")
	if err == nil || ctx.Err() == nil {
		t.Fatalf("expected fetch timeout, got %v", err)
	}

	checkNoFolder(t, dir)

	if time.Since(start) > 5*time.Second || fetchLimit+time.Second >= time.Minute {
		t.Fatal("fetch exceeded provisioning budget")
	}
}
