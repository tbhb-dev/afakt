// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
)

const isWindows = runtime.GOOS == "windows"

type exitError interface {
	error
	ExitCode() int
}

type reporter interface {
	Fatalf(format string, args ...any)
}

type serviceLog struct {
	Service   string `json:"service"`
	Address   string `json:"address"`
	Source    string `json:"source"`
	Temporal  string `json:"temporal"`
	Namespace string `json:"namespace"`
	Result    string `json:"result"`
}

//go:embed testdata/script/*.txt
var scripts embed.FS

func TestScripts(t *testing.T) {
	t.Parallel()

	binary, err := filepath.Abs(buildBinary(t))
	if err != nil {
		t.Fatal(err)
	}

	fixtures, err := fs.Sub(scripts, "testdata/script")
	if err != nil {
		t.Fatal(err)
	}

	var params testscript.Params

	params.Dir = t.TempDir()

	err = os.CopyFS(params.Dir, fixtures)
	if err != nil {
		t.Fatal(err)
	}

	params.Cmds = map[string]func(*testscript.TestScript, bool, []string){
		"afakt": func(script *testscript.TestScript, neg bool, args []string) {
			err := script.Exec(binary, args...)
			if neg {
				exit, ok := errors.AsType[exitError](err)
				if !ok || exit.ExitCode() != 1 {
					script.Fatalf("want exit 1, got %v", err)
				}
			} else if err != nil {
				script.Fatalf("afakt: %v", err)
			}
		},
		"healthy": func(script *testscript.TestScript, neg bool, args []string) {
			if neg || len(args) == 0 {
				script.Fatalf("usage: healthy service [start]")
			}

			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()

			_, _, stop := startService(ctx, script, binary, args, nil)
			stop()
		},
	}
	testscript.Run(t, params)
}

func TestBinary(t *testing.T) {
	t.Parallel()

	if isWindows {
		t.Skip("Windows cannot send SIGTERM")
	}

	binary := buildBinary(t)

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	entry, serverLogs, stopServer := startService(ctx, t, binary, []string{"server"}, nil)
	defer stopServer()

	_, _, stopWorker := startService(ctx, t, binary, []string{"worker"}, []string{
		"AFAKT_TEMPORAL_ADDRESS=" + entry.Temporal,
		"AFAKT_TEMPORAL_NAMESPACE=" + entry.Namespace,
	})
	defer stopWorker()

	var completion serviceLog

	err := serverLogs.Decode(&completion)
	if err != nil {
		t.Fatal(err)
	}

	if completion.Result != "hello" {
		t.Fatalf("unexpected echo completion: %+v", completion)
	}
}

func startService(
	ctx context.Context,
	report reporter,
	binary string,
	args, env []string,
) (serviceLog, *json.Decoder, func()) {
	args = append(args, "--port=0", "--no-user-config")
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 -- Test binary.

	cmd.Env = append([]string{"AFAKT_CONFIG="}, env...)

	logs, err := cmd.StderrPipe()
	if err != nil {
		report.Fatalf("logs: %v", err)
	}

	err = cmd.Start()
	if err != nil {
		report.Fatalf("start: %v", err)
	}

	decoder := json.NewDecoder(logs)
	entry := checkHealth(ctx, report, args[0], decoder)

	return entry, decoder, func() {
		if isWindows {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()

			return
		}

		err := cmd.Process.Signal(syscall.SIGTERM)
		if err != nil {
			report.Fatalf("signal: %v", err)
		}

		err = cmd.Wait()
		if err != nil {
			report.Fatalf("exit: %v", err)
		}
	}
}

func checkHealth(
	ctx context.Context,
	report reporter,
	service string,
	logs *json.Decoder,
) serviceLog {
	var entry serviceLog

	for entry.Address == "" {
		err := logs.Decode(&entry)
		if err != nil {
			report.Fatalf("%s startup: %v", service, err)
		}
	}

	if entry.Service != service || entry.Source != "--port" {
		report.Fatalf("unexpected config %v", entry)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"http://"+entry.Address+"/healthz",
		nil,
	)
	if err != nil {
		report.Fatalf("request: %v", err)
	}

	var client http.Client

	resp, err := client.Do(req)
	if err != nil {
		report.Fatalf("health: %v", err)

		return entry
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		report.Fatalf("%s health: %s", service, resp.Status)
	}

	return entry
}

func buildBinary(t *testing.T) string {
	t.Helper()

	binary := os.Getenv("AFAKT_TEST_BINARY")

	// Windows Bazel tests can have a runfiles manifest without a symlink tree.
	if manifest := os.Getenv("RUNFILES_MANIFEST_FILE"); binary != "" && manifest != "" {
		return manifestBinary(t, manifest, binary)
	}

	if binary == "" {
		binary = filepath.Join(t.TempDir(), "afakt")
		if isWindows {
			binary += ".exe"
		}

		build := exec.CommandContext(
			t.Context(),
			"go",
			"build",
			"-o",
			binary,
			".",
		) // #nosec G204 -- Output goes to the test directory.

		output, err := build.CombinedOutput()
		if err != nil {
			t.Fatalf("build: %v: %s", err, output)
		}
	}

	return binary
}

func manifestBinary(t *testing.T, manifest, binary string) string {
	t.Helper()

	data, err := os.ReadFile(manifest) // #nosec G304 G703 -- Bazel supplies this path.
	if err != nil {
		t.Fatal(err)
	}

	key := os.Getenv("TEST_WORKSPACE") + "/" + filepath.ToSlash(binary) + " "
	for line := range strings.Lines(string(data)) {
		if target, ok := strings.CutPrefix(strings.TrimSpace(line), key); ok {
			return filepath.FromSlash(target)
		}
	}

	t.Fatalf("missing %s in %s", binary, manifest)

	return ""
}
