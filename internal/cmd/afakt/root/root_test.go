// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil/cmdutiltest"
	"go.tbhb.dev/afakt/internal/config"
)

func TestDiagnostics(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte("[server]\npreview_address='[::]:0'"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	var deps factory.Factory

	var got config.Config

	deps.LookupEnv = func(key string) (string, bool) { return path, key == "AFAKT_CONFIG" }
	deps.ServerRun = func(_ context.Context, _ *slog.Logger, cfg config.Config) error {
		got = cfg

		return cfg.Server.Validate()
	}

	var out strings.Builder

	deps.Stdout, deps.Stderr = &out, &out

	if root.Execute(t.Context(), root.NewCmdRoot(deps), []string{"server", "start"}) != 1 ||
		got.Port != 8080 || !strings.Contains(out.String(), "unauthenticated-bind") {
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
		got.NATSURL != "nats://bus" || got.TemporalAddress != "host" || got.TemporalNamespace != "test" {
		t.Fatalf("start: %+v, %v", got, err)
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

		deps.Stdout, deps.Stderr = &stdout, &stderr
		settings := map[string]string{env: value}
		deps.LookupEnv = func(key string) (string, bool) { return settings[key], key == env }
		deps.ServerRun = func(context.Context, *slog.Logger, config.Config) error { return nil }

		status := root.Execute(t.Context(), root.NewCmdRoot(deps), strings.Fields(args))
		if strings.Contains(stdout.String(), marker) || strings.Contains(stderr.String(), marker) ||
			(want != "" && (status != 1 || !strings.Contains(stderr.String(), want))) {
			t.Errorf("%s %s: exit %d, stdout %q, stderr %q", env, args, status, &stdout, &stderr)
		}
	}

	for _, path := range []string{"", "server ", "server start ", "server healthcheck "} {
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
			"CONFIG", "PORT", "NO_USER_CONFIG", "POSTGRES_URL", "NATS_URL",
			"TEMPORAL_ADDRESS", "TEMPORAL_NAMESPACE", "POSTGRES_PASSWORD_FILE", "NATS_CREDS_FILE",
		} {
			check(path, "AFAKT_"+env, "")
		}
	}

	for _, request := range []string{"__complete", "__completeNoDesc"} {
		check(request+" "+value+" suffix", "", "usage: shell completion is unavailable")
		check("--help=true "+request+" "+value, "", "usage: shell completion is unavailable")
	}

	const start = "server start --"
	check(start+"postgres-url="+value+" --postgres-url=", "", "AFAKT_POSTGRES_PASSWORD_FILE")
	check(start+"postgres-url=postgres://db?%70assword="+marker, "", "AFAKT_POSTGRES_PASSWORD_FILE")
	check(start+"nats-url=nats://"+marker+"@bus --nats-url=", "", "AFAKT_NATS_CREDS_FILE")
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
			settings := map[string]string{"AFAKT_PORT": port, "AFAKT_NO_USER_CONFIG": "true"}
			deps.LookupEnv = func(key string) (string, bool) {
				value, ok := settings[key]

				return value, ok
			}

			args := []string{"server", "healthcheck"}

			got := root.Execute(t.Context(), root.NewCmdRoot(deps), args)
			if got != want || out.Len() != 0 {
				t.Fatalf("exit %d, want %d, output %q", got, want, out.String())
			}
		})
	}
}
