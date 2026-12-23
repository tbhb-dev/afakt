// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package bundle_test unpacks what the release packer writes for each platform.
package bundle_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// macOS is the platform whose programs carry a code signature.
const macOS = "darwin_arm64"

const codesign = "codesign"

var errEntitlement = errors.New("no virtualization entitlement")

// A code signature and its entitlements live in the file, so packing must keep
// every byte. Only macOS can sign one and ask.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	source := t.TempDir()
	license := filepath.Join(source, "LICENSE")
	write(t, license, "license")

	platforms := []string{"linux_amd64", "linux_arm64", macOS, "windows_amd64"}
	inputs := map[string]map[string]string{}

	for _, platform := range platforms {
		inputs[platform] = stage(t, source, platform)
	}

	first, second := pack(t, source, license), pack(t, source, license)

	for _, platform := range platforms {
		name := "afakt-" + platform + ".tar.gz"
		archive := read(t, filepath.Join(first, name))

		if !bytes.Equal(archive, read(t, filepath.Join(second, name))) {
			t.Errorf("%s differs between two packs of the same inputs", name)
		}

		got := unpack(t, archive)
		if !maps.Equal(got, inputs[platform]) {
			t.Errorf("%s has other names, modes or bytes than its inputs", name)
		}

		if runtime.GOOS == "darwin" && platform == macOS {
			verifySignatures(t, got)
		}
	}
}

// stage lays out one platform's binaries as the build jobs upload them, with no
// mode bits, and returns what its bundle must hold. On macOS the macOS programs
// are copies of this test, signed as releases are.
func stage(t *testing.T, source, platform string) map[string]string {
	t.Helper()

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	suffix := ""
	if platform == "windows_amd64" {
		suffix = ".exe"
	}

	members := map[string]string{"LICENSE": "644 license"}

	for _, program := range []string{"afakt", "afakt-workload"} {
		file := filepath.Join(source, program, program+"-"+platform+suffix)

		if runtime.GOOS == "darwin" && platform == macOS {
			write(t, file, string(read(t, self)))
			run(t, "sh", os.Getenv("BUNDLE_SIGNER"), file, "--sign-only")
		} else {
			write(t, file, program+" for "+platform)
		}

		members[program+suffix] = "755 " + string(read(t, file))
	}

	return members
}

func verifySignatures(t *testing.T, members map[string]string) {
	t.Helper()

	dir := t.TempDir()

	for _, program := range []string{"afakt", "afakt-workload"} {
		path := filepath.Join(dir, program)
		write(t, path, strings.TrimPrefix(members[program], "755 "))

		err := checkSignature(t.Context(), path)
		if err != nil {
			t.Errorf("%s after unpacking: %v", program, err)
		}
	}
}

// checkSignature says why a program isn't signed as a release signs both of
// them. Apple's linker already signs an arm64 program, so a valid signature
// alone doesn't show that anything signed it. The entitlement does.
func checkSignature(ctx context.Context, path string) error {
	//nolint:gosec // codesign, on the test's own files.
	out, err := exec.CommandContext(ctx, codesign, "--verify", "--strict", path).CombinedOutput()
	if err != nil {
		return fmt.Errorf("signature: %w: %s", err, out)
	}

	//nolint:gosec // codesign, on the test's own files.
	plist, err := exec.CommandContext(ctx, codesign, "--display", "--entitlements", "-", "--xml", path).
		Output()
	if err != nil {
		return fmt.Errorf("entitlements: %w", err)
	}

	// The dots are part of the key, not a path into the list.
	key := `com\.apple\.security\.virtualization`
	extract := exec.CommandContext(ctx, "plutil", "-extract", key, "raw", "-expect", "bool", "-")
	extract.Stdin = bytes.NewReader(plist)

	value, err := extract.CombinedOutput()
	if err != nil || strings.TrimSpace(string(value)) != "true" {
		return fmt.Errorf("%w: %s", errEntitlement, value)
	}

	return nil
}

func pack(t *testing.T, source, license string) string {
	t.Helper()

	out := t.TempDir()
	run(t, os.Getenv("BUNDLE_PACKER"), source, license, out)

	return out
}

// unpack reads an archive with the standard library and requires fixed headers.
func unpack(t *testing.T, archive []byte) map[string]string {
	t.Helper()

	zipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}

	members := map[string]string{}

	for reader := tar.NewReader(zipped); ; {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return members
		}

		if err != nil || header == nil {
			t.Fatal(err)

			return members
		}

		if header.Uid != 0 || header.Gid != 0 || !header.ModTime.Equal(time.Unix(0, 0)) {
			t.Errorf("header of %s is not fixed: %+v", header.Name, header)
		}

		content, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}

		members[header.Name] = fmt.Sprintf("%o %s", header.Mode, content)
	}
}

func run(t *testing.T, name string, args ...string) {
	t.Helper()

	//nolint:gosec // The packer, the signer and codesign, on the test's own files.
	out, err := exec.CommandContext(t.Context(), name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()

	content, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}

	return content
}

func write(t *testing.T, path, content string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err == nil {
		err = os.WriteFile(path, []byte(content), 0o600)
	}

	if err != nil {
		t.Fatal(err)
	}
}
