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
	"go.tbhb.dev/afakt/internal/driver/service/host"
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

	return startService(t, service.Server, env, err, args...)
}

// startService runs the standalone command's configuration path.
func startService(
	t *testing.T, name string, env map[string]string, err error, args ...string,
) result {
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

		if name == service.Server {
			return errors.Join(err, cfg.Server.Validate())
		}

		return err
	}

	handle := service.Configured(service.WorkerPort, version, streams, run)

	if name == service.Server {
		// Unlike the other one, it leaves no configuration.
		try := func(context.Context, *slog.Logger, config.Config) error { return err }
		handle = service.ConfiguredServer(version, streams, run, try)
	}

	got.status = service.Main(t.Context(), name, version, args, streams, handle)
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

func TestWorkerPrecedence(t *testing.T) {
	t.Parallel()

	const content = `port=42
temporal_address="file"
temporal_namespace="file"
postgres_url="postgres://file"
nats_url="nats://file"`

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte(content), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	env := make(map[string]string)
	check := func(source string, port uint16, flags ...string) {
		t.Helper()

		var want config.Addresses
		if source != "" {
			want.TemporalAddress, want.TemporalNamespace = source, source
			want.PostgresURL, want.NATSURL = "postgres://"+source, "nats://"+source
		}

		got := startService(t, service.Worker, env, nil, flags...)
		if got.status != 0 || got.cfg.Port != port || got.cfg.Addresses != want {
			t.Fatalf("%v: got %+v, want %s port %d", flags, got, source, port)
		}
	}

	check("", service.WorkerPort)

	env["AFAKT_CONFIG"] = path

	check("file", 42)

	env["AFAKT_SERVER_PORT"], env["AFAKT_TEMPORAL_ADDRESS"], env["AFAKT_TEMPORAL_NAMESPACE"] = "43", "env", "env"
	env["AFAKT_POSTGRES_URL"], env["AFAKT_NATS_URL"] = "postgres://env", "nats://env"

	check("env", 43)
	check("flag", 0, "--port=0", "--temporal-address=flag", "--temporal-namespace=flag",
		"--postgres-url=postgres://flag", "--nats-url=nats://flag")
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

func TestWorkerNameFlag(t *testing.T) {
	t.Parallel()

	got := startService(t, service.Worker, nil, nil,
		"--name=alpha", "--temporal-address=127.0.0.1:7233", "--temporal-namespace=ns")
	switch {
	case host.NamedWorkerRefusal != "":
		if got.status != 1 || got.cfg.WorkerName != "" ||
			!strings.Contains(got.stderr, "named workers need macOS for now") {
			t.Fatalf("named worker should be refused: %+v", got)
		}
	case got.status != 0 || got.cfg.WorkerName != "alpha":
		t.Fatalf("named worker: %+v", got)
	}

	help := startService(t, service.Worker, nil, nil, "--help")
	if help.status != 0 || strings.Contains(help.stdout, "AFAKT_TEMPORAL_ADDRESS), ignored") ||
		!strings.Contains(help.stdout, "--name") {
		t.Fatalf("worker help: %s", help.stdout)
	}

	if bad := startService(t, service.Server, nil, nil, "--name=alpha"); bad.status != 1 {
		t.Fatalf("server accepted --name: %+v", bad)
	}
}

func TestArgs(t *testing.T) {
	t.Parallel()

	want := []string{"--nats-url=", "--port=0"}

	got := service.Args(map[string]string{"port": "0", "nats-url": ""})
	if !slices.Equal(got, want) {
		t.Errorf("Args returned %q, want %q", got, want)
	}
}
