// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
)

// The config commands say what those of the present afakt say. They need no socket, and
// look up only the variables that select the output, so none of them finds a
// configuration file.
func TestConfigCommands(t *testing.T) {
	t.Parallel()

	const (
		showText  = "error: failure: afakt config show isn't available yet\n"
		checkText = "error: failure: afakt config check isn't available yet\n"
		showJSON  = `{"code":"failure","exit_code":1,"hint":"",` +
			`"message":"afakt config show isn't available yet","schema_version":"v1"}` + "\n"
	)

	broken := filepath.Join(t.TempDir(), "broken.toml")

	err := os.WriteFile(broken, []byte("["), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	output := []string{
		serverclient.EnvPrefix + "OUTPUT", "AI_AGENT", "CLAUDECODE", "CODEX_THREAD_ID",
	}

	for _, test := range []struct {
		args   string
		status int
		stderr string // The start of it.
	}{
		{"config show", 1, showText},
		{"config show port", 1, showText},
		{"config check", 1, checkText},
		{"config show --json", 1, showJSON},
		{"config show a b", 1, "error: usage: "},
		{"config check x", 1, "error: usage: "},
	} {
		var stdout, stderr strings.Builder

		status := run(t.Context(), cli.Process{
			Args: strings.Fields(test.args), Stdin: strings.NewReader(""),
			Stdout: &stdout, Stderr: &stderr, Version: e2eVersion,
			LookupEnv: func(key string) (string, bool) {
				if !slices.Contains(output, key) {
					t.Errorf("%s: looked up %s", test.args, key)
				}

				// A command that read the configuration would find this file.
				if key == "AFAKT_CONFIG" || key == serverclient.EnvPrefix+"CONFIG" {
					return broken, true
				}

				return "", false
			},
		})
		if status != test.status || stdout.Len() != 0 ||
			!strings.HasPrefix(stderr.String(), test.stderr) {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", test.args, status, &stdout, &stderr)
		}
	}
}

// The help of the group has a line for each command.
func TestConfigHelp(t *testing.T) {
	t.Parallel()

	status, stdout, stderr := started(t, "config", "--help")
	if status != 0 || stderr != "" {
		t.Fatalf("exit %d, stderr %q", status, stderr)
	}

	for _, line := range []string{
		"\n  check       Check configuration files without starting anything\n",
		"\n  show        Show configuration values and where they come from\n",
	} {
		if !strings.Contains(stdout, line) {
			t.Errorf("the help lacks %q:\n%s", line, stdout)
		}
	}
}
