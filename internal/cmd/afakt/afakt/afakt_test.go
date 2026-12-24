// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt_test

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/cmd/afakt/afakt"
)

func TestVersion(t *testing.T) {
	t.Setenv("AFAKT_SERVER_PORT", "invalid")
	t.Setenv("AFAKT_CONFIG", t.TempDir())

	for _, arg := range []string{"--version", "version"} {
		var stdout, stderr strings.Builder

		build := afakt.BuildInfo{Version: "v1.2.3"}

		code := afakt.Main(t.Context(), build, []string{arg}, &stdout, &stderr)
		if code != 0 || stdout.String() != "v1.2.3\n" || stderr.Len() != 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", arg, code, &stdout, &stderr)
		}
	}
}

type serviceLog struct {
	Service string `json:"service"`
	Source  string `json:"source"`
	Address string `json:"address"`
}

func startService(ctx context.Context, t *testing.T, service string) serviceLog {
	t.Helper()

	ctx, cancel := context.WithCancel(ctx)
	reader, writer := io.Pipe()
	done := make(chan int, 1)

	go func() {
		defer func() { _ = writer.Close() }()

		args := []string{service, "start", "--port=0", "--no-user-config"}
		done <- afakt.Main(ctx, afakt.BuildInfo{Version: "dev"}, args, io.Discard, writer)
	}()

	t.Cleanup(func() {
		cancel()

		_ = reader.Close()

		if code := <-done; code != 0 {
			t.Errorf("%s exit %d", service, code)
		}
	})

	logs := json.NewDecoder(reader)

	var entry serviceLog

	for entry.Address == "" {
		err := logs.Decode(&entry)
		if err != nil {
			t.Fatal(err)
		}
	}

	if entry.Service != service || entry.Source != "--port" {
		t.Fatalf("unexpected startup: %+v", entry)
	}

	checkEndpoint(ctx, t, entry.Address+"/healthz", "")

	return entry
}

func TestServices(t *testing.T) {
	for _, key := range []string{
		"CONFIG", "POSTGRES_URL", "NATS_URL", "TEMPORAL_ADDRESS", "TEMPORAL_NAMESPACE",
		"STORAGE_ASSETS",
	} {
		t.Setenv("AFAKT_"+key, "")
	}

	t.Setenv("AFAKT_NO_USER_CONFIG", "true")
	// On a Mac, the server keeps its database under HOME.
	t.Setenv("HOME", t.TempDir())

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)

	entry := startService(ctx, t, "server")
	checkEndpoint(ctx, t, entry.Address+"/api/v1/health", `{"status":"ok"}`)

	_, port, err := net.SplitHostPort(entry.Address)
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("AFAKT_SERVER_PORT", port)

	args := []string{"server", "healthcheck"}
	code := afakt.Main(ctx, afakt.BuildInfo{Version: "dev"}, args, io.Discard, io.Discard)

	if code != 0 {
		t.Fatalf("healthcheck exit %d", code)
	}

	startService(ctx, t, "worker")
}

func checkEndpoint(ctx context.Context, t *testing.T, endpoint, want string) {
	t.Helper()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+endpoint, nil)
	if err != nil {
		t.Fatal(err)
	}

	var client http.Client

	client.Timeout = 5 * time.Second

	resp, err := client.Do(req)
	if err != nil {
		t.Error(err)

		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("%s: %s", endpoint, resp.Status)
	}

	if want == "" {
		return
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil || string(body) != want || resp.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("%s: %s %q, %v", endpoint, resp.Header.Get("Content-Type"), body, err)
	}
}
