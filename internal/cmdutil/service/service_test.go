// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package service_test

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmdutil/cmdutiltest"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/config"
)

const (
	version    = "v1.2.3"
	password   = "made-up-value"
	credential = "postgres://u:" + password + "@db"
)

type result struct {
	status         int
	stdout, stderr string
	cfg            config.Config
}

// start runs afakt-server with a service that ends at once with err.
func start(t *testing.T, env map[string]string, err error, args ...string) result {
	t.Helper()

	var (
		got            result
		stdout, stderr strings.Builder
	)

	lookup := func(key string) (string, bool) {
		value, ok := env[key]
		if key == "AFAKT_NO_USER_CONFIG" {
			return "true", true
		}

		return value, ok
	}
	streams := service.Streams{Stdout: &stdout, Stderr: &stderr, LookupEnv: lookup}
	run := func(_ context.Context, _ *slog.Logger, cfg config.Config) error {
		got.cfg = cfg

		return errors.Join(err, cfg.Server.Validate())
	}

	// Unlike the other one, it leaves no configuration.
	try := func(context.Context, *slog.Logger, config.Config) error { return err }

	got.status = service.Main(t.Context(), service.Server, version, args, streams,
		service.ConfiguredServer(version, streams, run, try))
	got.stdout, got.stderr = stdout.String(), stderr.String()

	return got
}

func TestOptions(t *testing.T) {
	t.Parallel()

	env := make(map[string]string)
	if got := start(t, env, nil); got.status != 0 || got.cfg.Port != service.ServerPort ||
		got.cfg.Version != version {
		t.Errorf("without options: %+v", got)
	}

	env["AFAKT_SERVER_PORT"], env["AFAKT_NATS_URL"] = "41", "nats://variable"
	if got := start(t, env, nil); got.cfg.Port != 41 || got.cfg.NATSURL != "nats://variable" {
		t.Errorf("with variables: %+v", got)
	}

	got := start(t, env, nil, "--port=42", "--nats-url=nats://option")
	if got.cfg.Port != 42 || got.cfg.NATSURL != "nats://option" {
		t.Errorf("with options: %+v", got)
	}
}

func TestTry(t *testing.T) {
	t.Parallel()

	if start(t, nil, nil, "--try").cfg.Port != 0 ||
		start(t, nil, nil, "--try=false").cfg.Port == 0 {
		t.Error("--try doesn't choose between the two")
	}
}

// The server refuses the address in the file, but only after it has read the rest.
func TestFile(t *testing.T) {
	t.Parallel()

	const content = "port=40\nnats_url='nats://file'\nserver.api_address='::'"

	file := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(file, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	env := map[string]string{"AFAKT_CONFIG": file}

	got := start(t, env, nil)
	if got.cfg.Port != 40 || got.cfg.NATSURL != "nats://file" || got.status != 1 ||
		!strings.HasPrefix(got.stderr, "error: failure: unauthenticated-bind:") {
		t.Errorf("with a file: %+v", got)
	}

	env["AFAKT_SERVER_PORT"] = "41"

	got = start(t, env, nil, "--nats-url=nats://option")
	if got.cfg.Port != 41 || got.cfg.NATSURL != "nats://option" {
		t.Errorf("with more than a file: %+v", got)
	}
}

var errConnect = errors.New("cannot connect to " + credential)

func TestOutput(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args           string
		status         int
		stdout, stderr string
	}{
		{"--version", 0, "v1.2.3\n", ""},
		{"--help", 0, "afakt-server [flags]", ""},
		{"--help", 0, "--postgres-url (AFAKT_POSTGRES_URL)", ""},
		{"extra", 1, "", `error: usage: unknown command "extra" for "afakt-server"`},
		{"--port=65536", 1, "", "error: usage: --port must be a port in 0..65535"},
		{"__complete --", 1, "", "error: usage: shell completion is unavailable"},
		{"--port=0 __completeNoDesc x", 1, "", "error: usage: shell completion is unavailable"},
		{"--postgres-url=" + credential, 1, "", "AFAKT_POSTGRES_PASSWORD_FILE"},
		{"--unknown=" + credential, 1, "", "error: usage: "},
		{credential, 1, "", "error: usage: "},
		{"", 1, "", "error: failure: invalid flag or value"},
	} {
		got := start(t, nil, errConnect, strings.Fields(test.args)...)
		if got.status != test.status || !strings.Contains(got.stdout, test.stdout) ||
			!strings.Contains(got.stderr, test.stderr) ||
			(got.stderr == "") != (test.stderr == "") ||
			strings.Contains(got.stdout+got.stderr, password) {
			t.Errorf("%q: %+v", test.args, got)
		}
	}
}

func TestTree(t *testing.T) {
	t.Parallel()

	cmdutiltest.CheckTree(t, service.NewCmdStart("afakt-server", service.Server, nil))
}

func TestArgs(t *testing.T) {
	t.Parallel()

	want := []string{"--nats-url=", "--port=0"}

	got := service.Args(map[string]string{"port": "0", "nats-url": ""})
	if !slices.Equal(got, want) {
		t.Errorf("Args returned %q, want %q", got, want)
	}
}
