// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/cmdutiltest"
	"go.tbhb.dev/afakt/internal/config"
)

func TestStart(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "config.toml")

	err := os.WriteFile(path, []byte("[server]\npreview_address='[::]:0'"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	var deps factory.Factory

	deps.LookupEnv = func(key string) (string, bool) { return path, key == "AFAKT_CONFIG" }
	deps.ServerRun = func(_ context.Context, _ *slog.Logger, cfg config.Config) error {
		if cfg.Port != 8080 || !cfg.Worker.Enabled {
			t.Fatal("wrong defaults")
		}

		return cfg.Server.Validate()
	}

	for args, want := range map[string]string{
		"": "unauthenticated-bind",
		"--postgres-url=postgres://user:private@db --postgres-url=": "usage: --postgres-url",
		"--nats-url=nats://private@bus --nats-url=":                 "usage: --nats-url",
	} {
		cmd := root.NewCmdRoot(deps)
		cmd.SetArgs(strings.Fields("server start " + args))

		var out strings.Builder

		var mode cmdutil.OutputMode

		code := cmdutil.Exit(cmd.ExecuteContext(t.Context()), &out, mode)
		if code != 1 || !strings.Contains(out.String(), want) ||
			strings.Contains(out.String(), "private") {
			t.Errorf("expected redacted %s", want)
		}
	}
}

func TestFlags(t *testing.T) {
	t.Parallel()

	var deps factory.Factory

	var got config.Config

	deps.LookupEnv = func(string) (string, bool) { return "", false }
	deps.ServerRun = func(ctx context.Context, _ *slog.Logger, cfg config.Config) error {
		got = cfg

		return ctx.Err()
	}
	cmd := root.NewCmdRoot(deps)
	cmdutiltest.CheckTree(t, cmd)

	const args = "server start --no-worker --no-user-config --port=42 --postgres-url=postgres://db " +
		"--nats-url=nats://bus --temporal-address=host --temporal-namespace=test"

	cmd.SetArgs(strings.Fields(args))

	err := cmd.ExecuteContext(t.Context())
	if err != nil || got.Port != 42 || got.Worker.Enabled || got.PostgresURL != "postgres://db" ||
		got.NATSURL != "nats://bus" || got.TemporalAddress != "host" || got.TemporalNamespace != "test" {
		t.Fatalf("start: %+v, %v", got, err)
	}
}

func TestHealthcheck(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /readyz", func(http.ResponseWriter, *http.Request) {})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	endpoint, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}

	var deps factory.Factory

	deps.LookupEnv = func(key string) (string, bool) {
		if key == "AFAKT_PORT" {
			return endpoint.Port(), true
		}

		return "", false
	}
	cmd := root.NewCmdRoot(deps)
	cmd.SetArgs([]string{"server", "healthcheck"})

	leaf, err := cmd.ExecuteContextC(t.Context())
	if err != nil || !leaf.Hidden {
		t.Fatalf("hidden probe: %v", err)
	}
}
