// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afaktwatchdog_test exercises the linked afakt-watchdog binary.
package afaktwatchdog_test

import (
	"cmp"
	"embed"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/rogpeppe/go-internal/testscript"

	"go.tbhb.dev/afakt/internal/support/testkit"
)

// Bazel stamps the test and the binary with the same build label.
var version = "dev"

//go:embed testdata/*.txt
var scripts embed.FS

// answer names this process as the server's.
func answer(writer http.ResponseWriter, _ *http.Request) {
	_, _ = fmt.Fprintf(writer, `{"status":"ok","pid":%d}`, os.Getpid())
}

func TestScripts(t *testing.T) {
	t.Parallel()

	params, _ := testkit.CommandScripts(
		t, "afakt-watchdog", os.Getenv("AFAKT_WATCHDOG_TEST_BINARY"), scripts,
	)

	// Each script has a server.
	params.Setup = func(env *testscript.Env) error {
		server := httptest.NewServer(http.HandlerFunc(answer))
		env.Defer(server.Close)

		env.Values["server"] = server
		env.Setenv("ADDRESS", server.Listener.Addr().String())

		label := cmp.Or(version, "dev") + "\n"

		return os.WriteFile(filepath.Join(env.WorkDir, "label"), []byte(label), 0o600)
	}
	params.Cmds["stopserver"] = func(script *testscript.TestScript, neg bool, args []string) {
		server, ok := script.Value("server").(*httptest.Server)
		if !ok || neg || len(args) != 0 {
			script.Fatalf("usage: stopserver")

			return // For the nil analyzer.
		}

		server.Config.Handler = http.NotFoundHandler()
	}

	testscript.Run(t, params)
}
