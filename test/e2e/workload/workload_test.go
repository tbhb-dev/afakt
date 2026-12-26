// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestLocalRun(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp") // Keep hypervisor socket paths short.

	dir := t.TempDir()

	stage, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stage.Close() }()

	t.Cleanup(func() {
		if t.Failed() {
			logWorkloads(t, dir)
		}
	})

	for name, source := range map[string]string{
		"afakt":            "AFAKT_TEST_CLI",
		"afakt-workload":   "AFAKT_TEST_SUPERVISOR",
		"cloud-hypervisor": "AFAKT_TEST_HYPERVISOR",
	} {
		//nolint:gosec // Bazel passes a trusted runfile to the test.
		data, err := os.ReadFile(os.Getenv(source))
		if err == nil {
			err = stage.WriteFile(name, data, 0o700)
		}

		if err != nil {
			t.Fatalf("stage %s: %v", name, err)
		}
	}

	env := []string{
		"HOME=" + dir, "XDG_CACHE_HOME=" + dir + "/c",
		"XDG_DATA_HOME=" + dir + "/d", "AFAKT_CONFIG=" + os.DevNull,
	}

	cli := filepath.Join(dir, "afakt")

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
