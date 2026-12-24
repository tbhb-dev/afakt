// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/cmdutiltest"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/support/faults"
)

const (
	help            = "--help"
	server          = "server"
	worker          = "worker"
	serverPortEnv   = "AFAKT_SERVER_PORT"
	noUserConfigEnv = "AFAKT_NO_USER_CONFIG"
)

func TestPages(t *testing.T) {
	t.Parallel()

	var deps factory.Factory

	cmdutiltest.CheckPages(t, root.NewCmdRoot(deps),
		"../../../../docs/src/content/docs/manual/reference/commands/afakt")
}

func TestDiagnostics(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte("[server]\napi_address='::'"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	var deps factory.Factory

	var got config.Config

	deps.Version = "v1.2.3"
	deps.LookupEnv = func(key string) (string, bool) { return path, key == "AFAKT_CONFIG" }
	deps.ServerRun = func(_ context.Context, _ *slog.Logger, cfg config.Config) error {
		got = cfg

		return cfg.Server.Validate()
	}

	var out strings.Builder

	deps.Stdout, deps.Stderr = &out, &out

	if root.Execute(t.Context(), root.NewCmdRoot(deps), []string{server, "start"}) != 1 ||
		got.Port != 8080 || !strings.HasPrefix(out.String(), "error: failure: unauthenticated-bind:") {
		t.Fatalf("start: %s", out.String())
	}

	path = ""

	checkFlags(t, deps, &got)
}

func checkFlags(t *testing.T, deps factory.Factory, got *config.Config) {
	t.Helper()

	cmd := root.NewCmdRoot(deps)
	cmdutiltest.CheckTree(t, cmd)

	cmd.SetArgs(strings.Fields("server start --no-user-config --port=42 --nats-url=nats://bus " +
		"--postgres-url=postgres://db --temporal-address=host --temporal-namespace=test"))

	err := cmd.ExecuteContext(t.Context())
	if err != nil || got.Port != 42 || got.PostgresURL != "postgres://db" ||
		got.NATSURL != "nats://bus" || got.TemporalAddress != "host" || got.TemporalNamespace != "test" ||
		got.Version != deps.Version {
		t.Fatalf("start: %+v, %v", got, err)
	}
}

func lookup(env map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	}
}

func TestRedaction(t *testing.T) {
	t.Parallel()

	marker := t.Name()
	value := "postgres://u:" + marker + "@db"

	check := func(args, env, want string) {
		t.Helper()

		var stdout, stderr strings.Builder

		var deps factory.Factory

		deps.Stdout, deps.Stderr, deps.Version = &stdout, &stderr, "dev"
		settings := map[string]string{serverPortEnv: "0"}
		settings[env] = value
		deps.LookupEnv = lookup(settings)
		deps.ServerRun = func(context.Context, *slog.Logger, config.Config) error { return nil }
		deps.WorkerRun = deps.ServerRun

		status := root.Execute(t.Context(), root.NewCmdRoot(deps), strings.Fields(args))
		if strings.Contains(stdout.String()+stderr.String(), marker) ||
			(want != "" && (status != 1 || stdout.Len() != 0 ||
				!strings.HasPrefix(stderr.String(), "error: usage: ") || !strings.Contains(stderr.String(), want))) {
			t.Errorf("%s %s: exit %d, stdout %q, stderr %q", env, args, status, &stdout, &stderr)
		}
	}

	for _, path := range []string{
		"", "server ", "server start ", "server healthcheck ", "worker ", "worker start ", "version ", "--version ",
	} {
		check(path+value, "", "usage:")
		check(path+"-- "+value, "", "usage:")

		for _, name := range []string{
			"postgres-url", "nats-url", "temporal-address", "temporal-namespace",
			"port", "no-user-config", "unknown",
		} {
			check(path+"-"+name+"="+value, "", "usage:")
			check(path+"--"+name+"="+value, "", "")
			check(path+"--"+name+" "+value, "", "")
		}

		for _, env := range []string{
			"AFAKT_CONFIG", serverPortEnv, noUserConfigEnv, "AFAKT_POSTGRES_URL", "AFAKT_NATS_URL",
			"AFAKT_TEMPORAL_ADDRESS", "AFAKT_TEMPORAL_NAMESPACE", "AFAKT_POSTGRES_PASSWORD_FILE", "AFAKT_NATS_CREDENTIALS_FILE",
		} {
			check(path, env, "")
		}
	}

	checkErrors(check, marker, value)
}

func checkErrors(check func(string, string, string), marker, value string) {
	for _, request := range []string{"__complete", "__completeNoDesc"} {
		check(request+" "+value+" suffix", "", "usage: shell completion is unavailable")
		check("--help=true "+request+" "+value, "", "usage: shell completion is unavailable")
	}

	for _, args := range []string{
		"unknown", "worker stop", "server --port=65536", "worker start --bad",
		"--version extra", "--version=x", "--version=" + value,
	} {
		check(args, "", "usage:")
	}

	const postgresHint = "AFAKT_POSTGRES_PASSWORD_FILE"

	for _, start := range []string{"server --", "worker --", "server start --", "worker start --"} {
		check(start+"postgres-url="+value, "", postgresHint)
		check(start+"nats-url=nats://user:"+marker+"@bus", "", "AFAKT_NATS_CREDENTIALS_FILE")
		check(start+"nats-url=nats://"+marker+"@bus", "", "AFAKT_NATS_CREDENTIALS_FILE")
		check(start+"postgres-url="+value+" --postgres-url=", "", postgresHint)
		check(start+"postgres-url=postgres://db?%70assword="+marker, "", postgresHint)
		check(start+"nats-url=nats://"+marker+"@bus --nats-url=", "", "AFAKT_NATS_CREDENTIALS_FILE")
	}
}

var (
	errAt       = errors.New("postgres://u:" + uncodedMarker + "@db")
	errQuestion = errors.New("what?")
	errNumber   = errors.New("item #1")
	errRefused  = errors.New("connection refused")
)

const uncodedMarker = "made-up-value"

func TestCodedErrors(t *testing.T) {
	t.Parallel()

	const message = "Ask @someone? See #1."

	coded := cmdutil.NewCodeError("server-unreachable", message)
	wrapped := fmt.Errorf("%w: %w", errAt, coded)
	asJSON := cmdutil.OutputMode{Format: cmdutil.ModeJSON, Agent: false}

	const line = "error: server-unreachable: " + message + "\n"

	const object = `{"code":"server-unreachable","exit_code":1,"hint":"","message":"` + message +
		`","schema_version":"v1"}` + "\n"

	refused := faults.Wrap(faults.ImageRegistryUnreachable, "ghcr.io", errRefused)
	image := fmt.Errorf("fetch ghcr.io/a@sha256:0123: %w", fmt.Errorf("resolve: %w", refused))

	twice := faults.Wrap(faults.ImageDownloadSlow, "vm", image)
	outer := faults.Wrap(faults.ImageRegistryUnreachable, "ghcr.io", coded)

	const named = "error: image-registry-unreachable: ghcr.io: connection refused\n"

	const redacted = "error: failure: invalid flag or value\n"

	const redactedObject = `{"code":"failure","exit_code":1,"hint":"","message":"invalid flag or value",` +
		`"schema_version":"v1"}` + "\n"

	for _, item := range []struct {
		err  error
		want string
	}{
		{coded, line},
		{wrapped, line},
		{image, named},
		{twice, named},
		{errors.Join(errAt, image, twice), named},
		{outer, "error: image-registry-unreachable: ghcr.io: " + message + "\n"},
		{&cmdutil.ModeError{Err: coded, Mode: asJSON}, object},
		{&cmdutil.ModeError{Err: wrapped, Mode: asJSON}, object},
		{errAt, redacted},
		{errQuestion, redacted},
		{errNumber, redacted},
		{&cmdutil.ModeError{Err: errAt, Mode: asJSON}, redactedObject},
	} {
		var stderr strings.Builder

		var deps factory.Factory

		deps.Stdout, deps.Stderr = &stderr, &stderr
		deps.LookupEnv = lookup(map[string]string{noUserConfigEnv: "1"})
		deps.ServerRun = func(context.Context, *slog.Logger, config.Config) error { return item.err }

		status := root.Execute(t.Context(), root.NewCmdRoot(deps), []string{server})
		got := stderr.String()

		if status != 1 || got != item.want || strings.Contains(got, uncodedMarker) {
			t.Errorf("Execute with %q returned %d, %q, want %q", item.err, status, got, item.want)
		}
	}
}

func TestHealthcheck(t *testing.T) {
	t.Parallel()

	for status, want := range map[int]int{http.StatusOK: 0, http.StatusServiceUnavailable: 1} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			t.Parallel()

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.RequestURI != "/readyz" {
					t.Errorf("unexpected probe: %s %s", r.Method, r.RequestURI)
				}

				w.WriteHeader(status)
			})

			srv := httptest.NewServer(handler)
			defer srv.Close()

			var out strings.Builder

			var deps factory.Factory

			deps.Stdout, deps.Stderr = &out, &out
			port := strings.TrimPrefix(srv.URL, "http://127.0.0.1:")
			settings := map[string]string{serverPortEnv: port, noUserConfigEnv: "true"}
			deps.LookupEnv = lookup(settings)

			args := []string{server, "healthcheck"}

			got := root.Execute(t.Context(), root.NewCmdRoot(deps), args)
			if got != want || out.Len() != 0 {
				t.Fatalf("exit %d, want %d, output %q", got, want, out.String())
			}
		})
	}
}

func TestHelp(t *testing.T) {
	t.Parallel()

	for _, args := range []string{"", help, "server --help", "worker --help"} {
		var stdout, stderr strings.Builder

		var deps factory.Factory

		deps.Stdout, deps.Stderr, deps.Version = &stdout, &stderr, "dev"

		code := root.Execute(t.Context(), root.NewCmdRoot(deps), strings.Fields(args))
		if code != 0 || stderr.Len() != 0 || !strings.Contains(stdout.String(), "Usage:") ||
			strings.Contains(stdout.String(), "healthcheck") {
			t.Fatalf("%q: %s %s", args, &stdout, &stderr)
		}

		want := []string{"config", server, worker, "version"}
		if strings.Contains(args, " ") {
			want = []string{
				"start", "--port", "--no-user-config", "--postgres-url (AFAKT_POSTGRES_URL)",
				"--nats-url (AFAKT_NATS_URL)", "--temporal-address (AFAKT_TEMPORAL_ADDRESS)",
				"--temporal-namespace (AFAKT_TEMPORAL_NAMESPACE)",
			}
		}

		for _, text := range want {
			if !strings.Contains(stdout.String(), text) {
				t.Errorf("%q missing %q: %s", args, text, &stdout)
			}
		}
	}
}

func TestPrecedence(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	const file = `port=42
temporal_address="file"
temporal_namespace="file"
postgres_url="postgres://file"
nats_url="nats://file"`

	err := os.WriteFile(path, []byte(file), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	for _, service := range []string{server, "server start", worker, "worker start"} {
		checkPrecedence(t, service, path)
	}
}

func checkPrecedence(t *testing.T, service, path string) {
	t.Helper()

	env := map[string]string{noUserConfigEnv: "true"}

	var deps factory.Factory

	deps.LookupEnv = lookup(env)

	var got config.Config

	run := func(_ context.Context, _ *slog.Logger, cfg config.Config) error {
		got = cfg

		return nil
	}

	port := uint16(8080)

	if strings.HasPrefix(service, worker) {
		deps.WorkerRun, port = run, 8081
	} else {
		deps.ServerRun = run
	}

	check := func(flags, source string, want uint16) {
		t.Helper()

		args := strings.Fields(service + " " + flags)

		var addresses config.Addresses

		if source != "" {
			addresses.TemporalAddress, addresses.TemporalNamespace = source, source
			addresses.PostgresURL, addresses.NATSURL = "postgres://"+source, "nats://"+source
		}

		if root.Execute(t.Context(), root.NewCmdRoot(deps), args) != 0 || got.Port != want ||
			got.Addresses != addresses {
			t.Fatalf("%v: got %+v, want %s port %d", args, got, source, want)
		}
	}
	check("", "", port)

	env["AFAKT_CONFIG"] = path

	check("", "file", 42)

	env[serverPortEnv], env["AFAKT_TEMPORAL_ADDRESS"], env["AFAKT_TEMPORAL_NAMESPACE"] = "43", "env", "env"
	env["AFAKT_POSTGRES_URL"], env["AFAKT_NATS_URL"] = "postgres://env", "nats://env"

	check("", "env", 43)
	check("--port=0 --temporal-address=flag --temporal-namespace=flag "+
		"--postgres-url=postgres://flag --nats-url=nats://flag", "flag", 0)
}
