// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/cmdutiltest"
	"go.tbhb.dev/afakt/internal/driver/service/host"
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

func TestStartServer(t *testing.T) {
	t.Parallel()

	var deps factory.Factory

	var got map[string]string

	// The server's program reads the configuration, and afakt doesn't.
	deps.LookupEnv = func(key string) (string, bool) {
		t.Errorf("afakt read %s", key)

		return "", false
	}
	deps.StartServer = func(_ *cobra.Command, options map[string]string) error {
		got = options

		return nil
	}

	cmd := root.NewCmdRoot(deps)
	cmdutiltest.CheckTree(t, cmd)

	for args, want := range map[string]map[string]string{
		server:         {},
		"server start": {},
		"server start --port=65536 --temporal-address=host --nats-url=": {
			"port": "65536", "temporal-address": "host", "nats-url": "",
		},
	} {
		if root.Execute(t.Context(), root.NewCmdRoot(deps), strings.Fields(args)) != 0 ||
			!maps.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", args, got, want)
		}
	}
}

func TestStartWorker(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		command := rapid.SampledFrom([]string{worker, "worker start"}).Draw(run, "command")
		args := strings.Fields(command)
		port := rapid.SampledFrom([]string{"0", "65536"}).Draw(run, "port")
		options := []string{
			"port=" + port, "no-user-config=false", "name=alpha", "temporal-address=host:7233",
			"temporal-namespace=work", "postgres-url=postgres://db", "nats-url=",
		}
		order := rapid.Permutation(options).Draw(run, "order")
		count := rapid.IntRange(0, len(order)).Draw(run, "option count")
		want := make(map[string]string, count)

		for _, option := range order[:count] {
			name, value, _ := strings.Cut(option, "=")
			want[name] = value

			args = append(args, "--"+option)
		}

		var deps factory.Factory

		calls, wantCalls := 0, 1
		wantStatus := 0

		invalid := rapid.Bool().Draw(run, "invalid flag")
		refused := host.NamedWorkerRefusal != "" && want["name"] != "" && !invalid
		if invalid {
			args = append(args, "--unknown")
		}

		if invalid || refused {
			wantCalls, wantStatus = 0, 1
		}

		var stderr strings.Builder

		deps.Stderr = &stderr
		deps.LookupEnv = func(key string) (string, bool) {
			run.Fatalf("afakt read %s", key)

			return "", false
		}
		deps.StartWorker = func(_ *cobra.Command, options map[string]string) error {
			calls++

			if !maps.Equal(options, want) {
				run.Fatalf("%v: got %v, want %v", args, options, want)
			}

			return nil
		}

		status := root.Execute(t.Context(), root.NewCmdRoot(deps), args)
		if calls != wantCalls || status != wantStatus {
			run.Fatalf("%v: got %d calls and exit %d, want %d calls and exit %d",
				args, calls, status, wantCalls, wantStatus)
		}

		if refused && !strings.Contains(stderr.String(), "named workers need macOS for now") {
			run.Fatalf("%v: got %q", args, stderr.String())
		}
	})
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
		deps.StartServer = func(*cobra.Command, map[string]string) error { return nil }
		deps.StartWorker = deps.StartServer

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
		"unknown", "worker stop", "worker start --bad",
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
		deps.StartServer = func(*cobra.Command, map[string]string) error { return item.err }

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
