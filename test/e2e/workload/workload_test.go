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
// run stands in for itself.
func unpackBundle(t *testing.T, dir string) string {
	t.Helper()

	binaries, license := filepath.Join(dir, "out"), filepath.Join(dir, "LICENSE")
	files := map[string]string{license: ""}

	for _, platform := range []string{"linux_amd64", "linux_arm64", "darwin_arm64", "windows_amd64"} {
		suffix := ""
		if platform == "windows_amd64" {
			suffix = ".exe"
		}

		for _, program := range []string{
			"afakt", "afakt-server", "afakt-worker", "afakt-workload", "afaktup",
		} {
			files[filepath.Join(binaries, program, program+"-"+platform+suffix)] = ""
		}
	}

	for _, text := range []string{"Apache-2.0", "BSD-3-Clause", "COPYRIGHT"} {
		files[filepath.Join(binaries, "cloud-hypervisor", "cloud-hypervisor-LICENSE-"+text)] = ""
	}

	files[filepath.Join(binaries, "afakt", "afakt-linux_amd64")] = os.Getenv("AFAKT_TEST_CLI")
	files[filepath.Join(binaries, "afakt-workload", "afakt-workload-linux_amd64")] =
		os.Getenv("AFAKT_TEST_SUPERVISOR")
	files[filepath.Join(binaries, "cloud-hypervisor", "cloud-hypervisor-linux_amd64")] =
		os.Getenv("AFAKT_TEST_HYPERVISOR")

	for path, source := range files {
		var (
			data []byte
			err  error
		)

		if source != "" {
			data, err = os.ReadFile(filepath.Clean(source))
		}

		err = errors.Join(err, os.MkdirAll(filepath.Dir(path), 0o700),
			os.WriteFile(path, data, 0o600))
		if err != nil {
			t.Fatalf("stage %s: %v", path, err)
		}
	}

	//nolint:gosec // The packer that Bazel built, on the test's own files.
	out, err := exec.CommandContext(t.Context(), os.Getenv("BUNDLE_PACKER"),
		binaries, license, dir).CombinedOutput()
	if err != nil {
		t.Fatalf("pack: %v\n%s", err, out)
	}

	archive, err := os.Open(filepath.Join(dir, "afakt-linux_amd64.tar.gz"))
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

func refused(t *testing.T, cli string, env []string, want string, args ...string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	//nolint:gosec // The test runs its staged Bazel binary.
	cmd := exec.CommandContext(ctx, cli, append([]string{"workload"}, args...)...)
	cmd.Env = env
	cmd.WaitDelay = time.Second

	out, err := cmd.CombinedOutput()
	if err == nil || ctx.Err() != nil || !strings.Contains(string(out), want) {
		t.Fatalf("afakt workload %q: %v, context %v, want %q in\n%s",
			args, err, ctx.Err(), want, out)
	}

	t.Logf("afakt workload %q: %v\n%s", args, err, out)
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

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()

	//nolint:gosec // The test runs its staged Bazel binary.
	cmd := exec.CommandContext(ctx, cli, append([]string{"workload"}, args...)...)
	cmd.Env = env
	cmd.WaitDelay = time.Second

	var log bytes.Buffer

	cmd.Stderr = &log
	out, err := cmd.Output()

	code := cmd.ProcessState.ExitCode()
	if ctx.Err() != nil || code != status || (status == 0 && err != nil) || string(out) != stdout {
		t.Fatalf("afakt workload %q: status %d, stdout %q, error %v, context %v\nstderr:\n%s",
			args, code, out, err, ctx.Err(), &log)
	}
}
