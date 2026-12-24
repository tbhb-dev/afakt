// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt_test exercises the linked afakt binary.
package afakt_test

import (
	"bytes"
	"cmp"
	"context"
	"embed"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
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

		err := service.makeHome(env)
		if err != nil {
			return err
		}

		env.Defer(service.kill)

		label := cmp.Or(version, "dev") + "\n"

		return os.WriteFile(filepath.Join(env.WorkDir, "label"), []byte(label), 0o600)
	}

	params.Cmds["healthy"] = func(script *testscript.TestScript, neg bool, args []string) {
		if neg || len(args) == 0 {
			script.Fatalf("usage: healthy service [start] [flags]")
		}

		service := scriptService(script)
		service.start(t.Context(), script, binary, args)
	}
	params.Cmds["stopservice"] = func(script *testscript.TestScript, neg bool, args []string) {
		if neg || len(args) != 0 {
			script.Fatalf("usage: stopservice")
		}

		service := scriptService(script)
		service.stop(t, script)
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
	home   string
	ended  <-chan error // Gets the result of reading the rest of the log.
	stderr *bytes.Buffer
}

// makeHome gives the server a home. On a Mac, the server keeps its database and
// socket there. A socket's path has a limit, and the script's folder is too long.
func (s *serviceProcess) makeHome(env *testscript.Env) error {
	parent := "/tmp"
	if runtime.GOOS == "windows" {
		parent = env.WorkDir
	}

	home, err := os.MkdirTemp(parent, "afakt")
	if err != nil {
		return fmt.Errorf("home: %w", err)
	}

	s.home = home

	env.Defer(func() { _ = os.RemoveAll(home) })

	return nil
}

func (s *serviceProcess) kill() {
	if s.cancel != nil {
		s.cancel()
		_ = s.cmd.Wait()
		s.cancel = nil
	}
}

func (s *serviceProcess) stop(t *testing.T, script *testscript.TestScript) {
	t.Helper()

	if s.cancel == nil {
		script.Fatalf("no running service")
	}

	if runtime.GOOS == "windows" {
		t.Log("Skipped SIGTERM check because Windows cannot send SIGTERM to a child process.")
		s.kill()

		return
	}

	err := s.cmd.Process.Signal(syscall.SIGTERM)
	if err != nil {
		s.cancel()
	}

	// The server stopped in 1.1 s idle, 1.8 s on two busy cores and 3.9 s on one.
	// Allow at least three times the slowest shutdown for busy CI runners.
	const shutdownTimeout = 12 * time.Second

	timer := time.AfterFunc(shutdownTimeout, s.cancel)
	readErr := <-s.ended
	waitErr := s.cmd.Wait()
	timedOut := !timer.Stop()

	s.cancel()
	s.cancel = nil

	switch {
	case err != nil:
		script.Fatalf("SIGTERM: %v\n%s", err, s.stderr.String())
	case timedOut:
		script.Fatalf("still running %s after SIGTERM\n%s", shutdownTimeout, s.stderr.String())
	case waitErr != nil:
		script.Fatalf("want exit 0 after SIGTERM, got %v\n%s", waitErr, s.stderr.String())
	case readErr != nil:
		script.Fatalf("read stderr: %v\n%s", readErr, s.stderr.String())
	}
}

func (s *serviceProcess) start(
	ctx context.Context,
	script *testscript.TestScript,
	binary string,
	args []string,
) {
	if s.cancel != nil {
		script.Fatalf("stop the running service first")
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)

	args = append(args, "--port=0", "--no-user-config")
	cmd := exec.CommandContext(ctx, binary, args...) // #nosec G204 G702 -- Test binary.
	cmd.Dir = script.MkAbs(".")
	cmd.Env = []string{
		"AFAKT_CONFIG=" + script.Getenv("AFAKT_CONFIG"),
		"HOME=" + s.home,
	}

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

	s.cmd, s.cancel, s.stderr = cmd, cancel, new(bytes.Buffer)

	entry, ended, err := testkit.AwaitTCP(io.TeeReader(logs, s.stderr))
	if err != nil {
		script.Fatalf("%s startup: %v", args[0], err)
	}

	s.ended = ended

	checkHealth(ctx, script, args[0], entry)
}

func checkHealth(
	ctx context.Context,
	script *testscript.TestScript,
	service string,
	entry testkit.ServiceLog,
) {
	if entry.Service != service || entry.Source != "--port" {
		script.Fatalf("unexpected config %+v", entry)
	}

	_, port, err := net.SplitHostPort(entry.Address)
	if err != nil {
		script.Fatalf("listen address: %v", err)
	}

	script.Setenv("AFAKT_SERVER_PORT", port)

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
