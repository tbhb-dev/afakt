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
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// macOS is the platform whose programs carry a code signature.
const macOS = "darwin_arm64"

// The two names that a person types.
const afakt, updater = "afakt", "afaktup"

const host = runtime.GOOS + "_" + runtime.GOARCH

// present are the programs that people use today.
func present() []string {
	return []string{afakt, "afakt-server", "afakt-worker", "afakt-workload", updater}
}

// next are the new programs, which ship beside the present ones until they replace
// them.
func next() []string {
	return []string{
		"af-next", "afakt-next", "afakt-server-next", "afakt-worker-next", "afakt-workload-next",
		"afakt-workload-proxy-next", "afaktup-next",
	}
}

func programs() []string { return append(present(), next()...) }

func platforms() []string {
	return []string{"linux_amd64", "linux_arm64", macOS, "windows_amd64"}
}

// virtualizes tells whether the build gives program the entitlement for virtual
// machines.
func virtualizes(program string) bool {
	return slices.Contains([]string{afakt, "afakt-workload", "afakt-workload-next"}, program)
}

// executable is the file of program in the release for platform.
func executable(program, platform string) string {
	if strings.HasPrefix(platform, "windows_") {
		return program + ".exe"
	}

	return program
}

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

		if platform == host && signs() {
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
		file := filepath.Join(source, program, executable(program+"-"+platform, platform))

		if platform == host && signs() {
			write(t, file, string(read(t, self)))

			if virtualizes(program) {
				run(t, "sh", os.Getenv("BUNDLE_SIGNER"), file, "--sign-only")
			}
		} else {
			write(t, file, program+" for "+platform)
		}

		members[executable(program, platform)] = "755 " + string(read(t, file))
	}

	return members
}

// signs tells whether this system can sign a program and check its signature.
func signs() bool { return runtime.GOOS == "darwin" }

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

	// Windows has no launcher for the packer, so there its interpreter runs it.
	if file := os.Getenv("BUNDLE_PYTHON_PATH"); file != "" {
		python := strings.TrimSpace(string(read(t, runfile(t, file))))
		run(t, runfile(t, python), "-I", runfile(t, os.Getenv("BUNDLE_SCRIPT")),
			source, license, out)
	} else {
		run(t, os.Getenv("BUNDLE_PACKER"), source, license, out)
	}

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
		file := filepath.Join(source, name, executable(name+"-"+host, host))
		write(t, file, string(read(t, built(t, name))))
	}

	for input := range strings.FieldsSeq(os.Getenv("RELEASE_CLOUD_HYPERVISOR")) {
		write(
			t,
			filepath.Join(source, "cloud-hypervisor", filepath.Base(input)),
			string(read(t, input)),
		)
	}

	license := runfile(t, os.Getenv("BUNDLE_LICENSE"))

	return filepath.Join(pack(t, source, license), "afakt-"+host+".tar.gz")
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

	content, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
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

// runfile is the path of a file that Bazel supplies to this test. name comes from
// $(rootpath), so it starts with "./" for a file at the repository's root, and with
// "../" for one of another repository, which testkit.Runfile doesn't find.
func runfile(t *testing.T, name string) string {
	t.Helper()

	name = path.Clean(name)
	other, outside := strings.CutPrefix(name, "../")

	manifest := os.Getenv("RUNFILES_MANIFEST_FILE")
	if !outside || manifest == "" {
		return testkit.Runfile(t, name)
	}

	for line := range strings.Lines(string(read(t, manifest))) {
		if target, ok := strings.CutPrefix(strings.TrimSpace(line), other+" "); ok {
			return filepath.FromSlash(target)
		}
	}

	t.Fatalf("missing %s in %s", other, manifest)

	return ""
}
