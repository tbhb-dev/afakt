// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt_test exercises the linked afakt binary.
package afakt_test

import (
	"bufio"
	"cmp"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// Bazel stamps the test and the binary with the same build label.
var version = "dev"

//go:embed testdata/*.txt
var scripts embed.FS

func TestScripts(t *testing.T) {
	t.Parallel()

	params, binary := testkit.CommandScripts(t, "afakt", os.Getenv("AFAKT_TEST_BINARY"), scripts)
	params.Setup = func(env *testscript.Env) error {
		env.Setenv("AFAKT_NO_USER_CONFIG", "true")

		service := new(serviceProcess)
		env.Values["service"] = service
		env.Defer(service.stop)

		label := cmp.Or(version, "dev") + "\n"

		return os.WriteFile(filepath.Join(env.WorkDir, "label"), []byte(label), 0o600)
	}

	params.Cmds["healthy"] = func(script *testscript.TestScript, neg bool, args []string) {
		if len(args) == 0 {
			script.Fatalf("usage: healthy service [start] [flags]")
		}

		service := scriptService(script)
		service.start(t.Context(), script, binary, args, neg)
	}
	params.Cmds["stopservice"] = func(script *testscript.TestScript, neg bool, args []string) {
		if neg || len(args) != 0 {
			script.Fatalf("usage: stopservice")
		}

		service := scriptService(script)
		service.stop()
	}

	testscript.Run(t, params)
}

func scriptService(script *testscript.TestScript) *serviceProcess {
	service, ok := script.Value("service").(*serviceProcess)
	if !ok {
		script.Fatalf("missing service process")
	}

	return service
}

type serviceProcess struct {
	cmd    *exec.Cmd
	cancel context.CancelFunc
}

func (s *serviceProcess) stop() {
	if s.cancel != nil {
		s.cancel()
		_ = s.cmd.Wait()
		s.cancel = nil
	}
}

func (s *serviceProcess) start(
	ctx context.Context,
	script *testscript.TestScript,
	binary string,
	args []string,
	neg bool,
) {
	s.stop()

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)

	args = append(args, "--port=0", "--no-user-config")
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 G702 -- Test binary.
	cmd.Dir = script.MkAbs(".")
	cmd.Env = []string{"AFAKT_CONFIG=" + script.Getenv("AFAKT_CONFIG")}

	logs, err := cmd.StderrPipe()
	if err != nil {
		cancel()
		script.Fatalf("logs: %v", err)
	}

	err = cmd.Start()
	if err != nil {
		cancel()
		script.Fatalf("start: %v", err)
	}

	s.cmd, s.cancel = cmd, cancel

	if neg {
		s.checkRejected(script, logs)

		return
	}

	checkHealth(ctx, script, args[0], logs)
}

func checkHealth(
	ctx context.Context,
	script *testscript.TestScript,
	service string,
	logs io.Reader,
) {
	var entry struct {
		Service string `json:"service"`
		Source  string `json:"source"`
		Address string `json:"address"`
	}

	decoder := json.NewDecoder(logs)
	for entry.Address == "" {
		err := decoder.Decode(&entry)
		if err != nil {
			script.Fatalf("%s startup: %v", service, err)
		}
	}

	if entry.Service != service || entry.Source != "--port" {
		script.Fatalf("unexpected config %+v", entry)
	}

	_, port, err := net.SplitHostPort(entry.Address)
	if err != nil {
		script.Fatalf("listen address: %v", err)
	}

	script.Setenv("AFAKT_PORT", port)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		"http://"+entry.Address+"/healthz",
		nil,
	)
	if err != nil {
		script.Fatalf("request: %v", err)
	}

	var client http.Client

	resp, err := client.Do(req)
	if err != nil {
		script.Fatalf("health: %v", err)

		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		script.Fatalf("%s health: %s", service, resp.Status)
	}
}

func (s *serviceProcess) checkRejected(script *testscript.TestScript, logs io.Reader) {
	scanner := bufio.NewScanner(logs)
	for scanner.Scan() {
		if json.Valid(scanner.Bytes()) {
			script.Fatalf("expected usage error, got startup log: %s", scanner.Text())
		}

		_, _ = fmt.Fprintln(script.Stderr(), scanner.Text())
	}

	err := scanner.Err()
	if err != nil {
		script.Fatalf("read startup logs: %v", err)
	}

	err = s.cmd.Wait()

	s.cancel()
	s.cancel = nil

	if err == nil || s.cmd.ProcessState.ExitCode() != 1 {
		script.Fatalf("want exit 1, got %v", err)
	}
}
