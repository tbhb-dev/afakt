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

func TestManagedCachedArchiveVerification(t *testing.T) {
	dir, digest := cachedArchiveFixture(t)
	assets := filepath.Join(dir, "assets")

	var plan boot

	plan.Managed = true
	plan.Assets = assets
	plan.Spec.ImageRef = "fixture"

	t.Chdir(filepath.Join(dir, "valid"))

	err := plan.stageImages(t.Context(), imagesScript)
	if err != nil {
		t.Fatalf("valid cached archive rejected: %v", err)
	}

	// A changed archive with a matching inner checksum must fail before boot.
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

	t.Chdir(filepath.Join(dir, "changed"))

	plan.Assets = assets

	err = plan.stageImages(t.Context(), "exec 2>../verification.log\n"+imagesScript)
	if err == nil {
		t.Fatal("changed cached archive accepted")
	}

	diagnostic, err := os.ReadFile("verification.log")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(diagnostic), digest) {
		t.Fatalf("verification error omits %s: %s", digest, diagnostic)
	}

	_, err = os.Stat("managed")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed verification left marker: %v", err)
	}
}

func cachedArchiveFixture(t *testing.T) (string, string) {
	t.Helper()

	dir := t.TempDir()

	// Create a registry manifest and its cached archive without network access.
	setup := exec.CommandContext(t.Context(), "/bin/bash", "-ec", `
mkdir assets fixture bin valid changed
cd fixture
printf '%s\n' "$1" > architecture
touch base kernel initrd
shasum -a 256 architecture base kernel initrd > SHA256SUMS
tar -cf archive.tar architecture base kernel initrd SHA256SUMS
layer=$(shasum -a 256 archive.tar)
printf '{"layers":[{"mediaType":"application/vnd.afakt.vm.v1.tar","digest":"sha256:%s"}]}' \
  "${layer%% *}" > manifest.json
digest=$(shasum -a 256 manifest.json)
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

// A failed pull precedes disk creation. Retrying the same launch must be safe.
func TestManagedFetchRetry(t *testing.T) {
	t.Chdir(t.TempDir())

	var plan boot

	plan.Managed = true

	// With no registry client available the embedded pull must fail.
	t.Setenv("PATH", t.TempDir())

	err := plan.stageImages(t.Context(), imagesScript)
	if err == nil {
		t.Fatal("failed fetch accepted")
	}

	_, err = os.Stat("managed")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("failed fetch left marker: %v", err)
	}

	err = os.RemoveAll(bootDir)
	if err != nil {
		t.Fatal(err)
	}

	err = plan.stageImages(t.Context(), "test ! -e ../managed && echo resolved")
	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat("managed")
	if err != nil {
		t.Fatal(err)
	}
}

func TestFetchDeadline(t *testing.T) {
	t.Chdir(t.TempDir())

	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()

	var plan boot

	plan.Managed = true

	start := time.Now()

	err := plan.stageImages(ctx, "sleep 10 & wait")
	if err == nil || ctx.Err() == nil {
		t.Fatalf("expected fetch timeout, got %v", err)
	}

	_, err = os.Stat("managed")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("timed out fetch left marker: %v", err)
	}

	if time.Since(start) > 5*time.Second || fetchLimit+time.Second >= time.Minute {
		t.Fatal("fetch exceeded provisioning budget")
	}
}
