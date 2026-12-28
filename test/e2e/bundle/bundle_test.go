// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package bundle_test unpacks what the release packer writes for each platform.
package bundle_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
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

	processhost "go.tbhb.dev/afakt/internal/driver/process/host"
)

// macOS is the platform whose programs carry a code signature.
const macOS = "darwin_arm64"

const host = runtime.GOOS + "_" + runtime.GOARCH

func programs() []string {
	return []string{"afakt", "afakt-server", "afakt-worker", "afakt-workload", "afaktup"}
}

func platforms() []string {
	return []string{"linux_amd64", "linux_arm64", macOS, "windows_amd64"}
}

// virtualizes tells whether the build gives program the entitlement for virtual
// machines.
func virtualizes(program string) bool { return program == "afakt" || program == "afakt-workload" }

// A code signature and its entitlements live in the file, so packing must keep
// every byte. Only macOS can sign one and ask.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	source := t.TempDir()
	license := filepath.Join(source, "LICENSE")
	write(t, license, "license")

	inputs := map[string]map[string]string{}

	for _, platform := range platforms() {
		inputs[platform] = stage(t, source, platform)
	}

	first, second := pack(t, source, license), pack(t, source, license)

	for _, platform := range platforms() {
		name := "afakt-" + platform + ".tar.gz"
		archive := read(t, filepath.Join(first, name))

		if !bytes.Equal(archive, read(t, filepath.Join(second, name))) {
			t.Errorf("%s differs between two packs of the same inputs", name)
		}

		got := unpack(t, archive)
		if !maps.Equal(got, inputs[platform]) {
			t.Errorf("%s has other names, modes or bytes than its inputs", name)
		}

		if platform == host && signs(t) {
			verifySignatures(t, got)
		}
	}
}

// stage lays out one platform's binaries as the build jobs upload them, with no
// mode bits, and returns what its bundle must hold. On macOS the macOS programs
// are copies of this test, signed as the release's build signs them: a
// program that starts no virtual machine has the linker's signature alone.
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

	if strings.HasPrefix(platform, "linux_") {
		hypervisor := filepath.Join(source, "cloud-hypervisor")
		write(t, filepath.Join(hypervisor, "cloud-hypervisor-"+platform), platform)
		members["cloud-hypervisor"] = "755 " + platform

		for _, name := range []string{"LICENSE-cloud-hypervisor-Apache-2.0", "LICENSE-cloud-hypervisor-BSD-3-Clause"} {
			write(t, filepath.Join(hypervisor, name), name)
			members[name] = "644 " + name
		}
	}

	for _, program := range programs() {
		file := filepath.Join(source, program, program+"-"+platform+suffix)

		if platform == host && signs(t) {
			write(t, file, string(read(t, self)))

			if virtualizes(program) {
				run(t, "sh", os.Getenv("BUNDLE_SIGNER"), file, "--sign-only")
			}
		} else {
			write(t, file, program+" for "+platform)
		}

		members[program+suffix] = "755 " + string(read(t, file))
	}

	return members
}

// signs tells whether this system can sign a program and check its signature.
func signs(t *testing.T) bool {
	t.Helper()

	_, err := processhost.Signed(t.Context(), "", "") // Every file meets an empty requirement.

	return !errors.Is(err, errors.ErrUnsupported)
}

func verifySignatures(t *testing.T, members map[string]string) {
	t.Helper()

	dir := t.TempDir()

	for _, program := range programs() {
		file := filepath.Join(dir, program)
		write(t, file, strings.TrimPrefix(members[program], "755 "))
		run(t, "codesign", "--verify", "--strict", file)

		shown := run(t, "codesign", "--display", "--entitlements", "-", "--xml", file)

		entitled := strings.Contains(shown, "<key>com.apple.security.virtualization</key>")
		if entitled != virtualizes(program) {
			t.Errorf("entitlements of %s after unpacking: %s", program, shown)
		}
	}
}

func pack(t *testing.T, source, license string) string {
	t.Helper()

	out := t.TempDir()
	run(t, os.Getenv("BUNDLE_PACKER"), source, license, out)

	return out
}

// packHost uses built inputs for the host archive and stages the other
// platforms so the release packer can produce its full set of archives.
func packHost(t *testing.T, source string) string {
	t.Helper()

	for _, platform := range platforms() {
		stage(t, source, platform)
	}

	for _, name := range programs() {
		run(t, "cp", built(name), filepath.Join(source, name, name+"-"+host))
	}

	for input := range strings.FieldsSeq(os.Getenv("RELEASE_CLOUD_HYPERVISOR")) {
		run(t, "cp", input, filepath.Join(source, "cloud-hypervisor", filepath.Base(input)))
	}

	return filepath.Join(pack(t, source, os.Getenv("BUNDLE_LICENSE")), "afakt-"+host+".tar.gz")
}

// unpack reads an archive with the standard library and requires fixed headers.
func unpack(t *testing.T, archive []byte) map[string]string {
	t.Helper()

	zipped, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil || zipped == nil {
		t.Fatal(err)

		return nil
	}

	checkGzipHeader(t, zipped.Header)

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

		checkTarHeader(t, header)

		content, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}

		members[header.Name] = fmt.Sprintf("%o %s", header.Mode, content)
	}
}

func checkGzipHeader(t *testing.T, header gzip.Header) {
	t.Helper()

	if !header.ModTime.IsZero() || header.Name != "" {
		t.Errorf("gzip header has a timestamp or a name: %+v", header)
	}
}

func checkTarHeader(t *testing.T, header *tar.Header) {
	t.Helper()

	if header.Uid != 0 || header.Gid != 0 || header.Uname != "" || header.Gname != "" ||
		!header.ModTime.Equal(time.Unix(0, 0)) {
		t.Errorf("header of %s is not fixed: %+v", header.Name, header)
	}
}

func run(t *testing.T, name string, args ...string) string {
	t.Helper()

	//nolint:gosec // The packer, the signer and codesign, on the test's own files.
	out, err := exec.CommandContext(t.Context(), name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}

	return string(out)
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
