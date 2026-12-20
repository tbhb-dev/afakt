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

	const start, probe, invalid = "server start ", "server healthcheck ", "invalid flag"

	for args, want := range map[string]string{
		start:                     "unauthenticated-bind",
		"postgres://u:private@db": invalid, "-- postgres://u:private@db": invalid,
		"server postgres://u:private@db": invalid, "server -- postgres://u:private@db": invalid,
		start + "postgres://u:private@db": invalid, start + "-- postgres://u:private@db": invalid,
		probe + "postgres://u:private@db": invalid, probe + "-- postgres://u:private@db": invalid,
		start + "--postgres-url=postgres://user:private@db --postgres-url=": "AFAKT_POSTGRES_PASSWORD_FILE",
		start + "--nats-url=nats://private@bus --nats-url=":                 "AFAKT_NATS_CREDS_FILE",
		start + "--postgres-url=postgres://db?%70assword=private":           "AFAKT_POSTGRES_PASSWORD_FILE",
		start + "-postgres-url=postgres://u:private@db":                     invalid,
		start + "--unknown=https://u:private@db":                            "unknown flag",
		start + "-postgres-url=postgres://db?password=private":              invalid,

		start + "-nats-url=nats://private@bus": invalid, start + "--port=https://private@host": invalid,
	} {
		var out strings.Builder

		deps.Stdout, deps.Stderr = &out, &out
		cmd := root.NewCmdRoot(deps)
		cmd.SetArgs(strings.Fields(args))

		if root.Execute(t.Context(), cmd) != 1 || (args == start && got.Port != 8080) ||
			(args != start && !strings.Contains(out.String(), "usage:")) ||
			!strings.Contains(out.String(), want) || strings.Contains(out.String(), "private") {
			t.Errorf("%s: expected redacted %s", args, want)
		}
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

func TestHealthcheck(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /readyz", func(http.ResponseWriter, *http.Request) {})

	srv := httptest.NewServer(mux)

	var deps factory.Factory

	var out strings.Builder

	deps.Stderr = &out
	env := map[string]string{"AFAKT_PORT": strings.TrimPrefix(srv.URL, "http://127.0.0.1:")}
	deps.LookupEnv = func(key string) (string, bool) { return env[key], env[key] != "" }
	cmd := root.NewCmdRoot(deps)
	cmd.SetArgs([]string{"server", "healthcheck"})

	leaf, err := cmd.ExecuteContextC(t.Context())

	srv.Close()

	if err != nil || !leaf.Hidden {
		t.Fatalf("hidden probe: %v", err)
	}

	if root.Execute(t.Context(), cmd) != 1 || out.Len() != 0 {
		t.Fatal("failed probe should exit silently with status 1")
	}

	env["AFAKT_CONFIG"] = filepath.Join(t.TempDir(), "a@b.toml")
	if root.Execute(t.Context(), cmd) != 1 || !strings.Contains(out.String(), "a@b.toml") {
		t.Fatal("missing config path hidden")
	}
}
