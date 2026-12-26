// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/installation"
)

func TestLocalRun(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keep hypervisor socket paths short.

	dir := t.TempDir()

	t.Cleanup(func() {
		if t.Failed() {
			logWorkloads(t, dir)
		}
	})

	installed := unpackBundle(t, filepath.Join(dir, "bundle"))

	env := []string{
		"HOME=" + dir, "XDG_CACHE_HOME=" + dir + "/c",
		"XDG_DATA_HOME=" + dir + "/d", "AFAKT_CONFIG=" + os.DevNull,
	}

	cli := filepath.Join(installed, "afakt")

	standard := slices.Concat(
		env,
		[]string{"XDG_STATE_HOME=" + dir + "/s", "XDG_RUNTIME_DIR=" + dir + "/r"},
	)
	run(t, cli, standard, 0, "hi\n", "run", "--local", "--rm",
		"--image", "alpine:3.23", "--", "echo", "hi")
	checkEmpty(t, cli, standard, dir+"/d/afakt/local")

	// The default image must propagate a nonzero exit status even without an
	// XDG runtime directory or an existing fallback state directory.
	custom := slices.Concat(env, []string{"AFAKT_STORAGE_ASSETS=" + dir + "/a"})
	run(t, cli, custom, 7, "", "run", "--local", "--rm", "--", "sh", "-c", "exit 7")
	checkEmpty(t, cli, custom, dir+"/a/local")
	noEntries(t, dir+"/.local/state/afakt/run")

	// afakt-workload takes the hypervisor beside it, and says what's wrong with it.
	hypervisor := filepath.Join(installed, "cloud-hypervisor")
	alpine := []string{"run", "--local", "--rm", "--image", "alpine:3.23", "--", "true"}

	err := os.Chmod(hypervisor, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	refused(t, cli, standard, "check cloud-hypervisor beside afakt-workload", alpine...)

	err = os.Remove(hypervisor)
	if err != nil {
		t.Fatal(err)
	}

	refused(t, cli, standard,
		"cloud-hypervisor is missing beside afakt-workload: install the release again", alpine...)
	checkEmpty(t, cli, standard, dir+"/d/afakt/local")
}

// unpackBundle packs the real programs and hypervisor as a release does, and
// returns the folder that afaktup would install them in. What the test doesn't
// run stands in as an empty file.
func unpackBundle(t *testing.T, dir string) string {
	t.Helper()

	stage(t, dir)

	code, stdout, stderr := execute(t, os.Getenv("BUNDLE_PACKER"), os.Environ(),
		filepath.Join(dir, "out"), filepath.Join(dir, "LICENSE"), dir)
	if code != 0 {
		t.Fatalf("pack: status %d\n%s%s", code, stdout, stderr)
	}

	archive, err := os.OpenInRoot(dir, "afakt-linux_amd64.tar.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = archive.Close() }()

	installed := filepath.Join(dir, "installed")

	err = installation.Unpack(archive, installed)
	if err != nil {
		t.Fatal(err)
	}

	return installed
}

// stage lays out what the packer takes: each platform's programs as the release
// builds them, and the hypervisor with its texts.
func stage(t *testing.T, dir string) {
	t.Helper()

	files := map[string]string{"LICENSE": ""}

	for _, platform := range []string{"linux_amd64", "linux_arm64", "darwin_arm64"} {
		for _, program := range programs() {
			files["out/"+program+"/"+program+"-"+platform] = ""
		}
	}

	for _, program := range programs() {
		files["out/"+program+"/"+program+"-windows_amd64.exe"] = ""
	}

	const hypervisor = "out/cloud-hypervisor/cloud-hypervisor-"
	for _, text := range []string{"Apache-2.0", "BSD-3-Clause", "COPYRIGHT"} {
		files[hypervisor+"LICENSE-"+text] = ""
	}

	files["out/afakt/afakt-linux_amd64"] = os.Getenv("AFAKT_TEST_CLI")
	files["out/afakt-workload/afakt-workload-linux_amd64"] = os.Getenv("AFAKT_TEST_SUPERVISOR")
	files[hypervisor+"linux_amd64"] = os.Getenv("AFAKT_TEST_HYPERVISOR")

	err := os.MkdirAll(dir, 0o700)

	root, rootErr := os.OpenRoot(dir)

	err = errors.Join(err, rootErr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()

	for name, source := range files {
		var data []byte

		if source != "" {
			//nolint:gosec // Bazel passes a trusted runfile to the test.
			data, err = os.ReadFile(source)
		}

		err = errors.Join(err, root.MkdirAll(filepath.Dir(name), 0o700),
			root.WriteFile(name, data, 0o600))
		if err != nil {
			t.Fatalf("stage %s: %v", name, err)
		}
	}
}

func programs() []string {
	return []string{"afakt", "afakt-server", "afakt-worker", "afakt-workload", "afaktup"}
}

// execute runs a program that Bazel built, for two minutes at most.
func execute(t *testing.T, path string, env []string, args ...string) (int, string, string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	//nolint:gosec // The test runs its staged Bazel binary.
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Env = env
	cmd.WaitDelay = time.Second

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()

	code := cmd.ProcessState.ExitCode()
	if ctx.Err() != nil || (code == 0 && err != nil) {
		t.Fatalf("%s %q: %v, context %v\n%s", path, args, err, ctx.Err(), &stderr)
	}

	return code, stdout.String(), stderr.String()
}

func refused(t *testing.T, cli string, env []string, want string, args ...string) {
	t.Helper()

	code, stdout, stderr := execute(t, cli, env, append([]string{"workload"}, args...)...)
	if code == 0 || !strings.Contains(stderr, want) {
		t.Fatalf("afakt workload %q: status %d, stdout %q, want %q in\n%s",
			args, code, stdout, want, stderr)
	}

	t.Logf("afakt workload %q: status %d\n%s", args, code, stderr)
}

func logWorkloads(t *testing.T, dir string) {
	t.Helper()

	for _, pattern := range []string{"s/afakt/*.log", "a/local/*.log", "a/local/*/supervisor.log"} {
		paths, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, path := range paths {
			data, err := os.ReadFile(filepath.Clean(path))
			t.Logf("%s: %v\n%s", filepath.Base(path), err, data)
		}
	}
}

func checkEmpty(t *testing.T, cli string, env []string, state string) {
	t.Helper()

	run(
		t,
		cli,
		env,
		0,
		"{\"schema_version\":\"v1\",\"workloads\":[]}\n",
		"list",
		"--local",
		"--json",
	)
	noEntries(t, state)
}

func noEntries(t *testing.T, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Fatalf("directory %s: %v, %v", dir, entries, err)
	}
}

func run(t *testing.T, cli string, env []string, status int, stdout string, args ...string) {
	t.Helper()

	code, out, log := execute(t, cli, env, append([]string{"workload"}, args...)...)
	if code != status || out != stdout {
		t.Fatalf("afakt workload %q: status %d, stdout %q\nstderr:\n%s", args, code, out, log)
	}
}
