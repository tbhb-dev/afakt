// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package root_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	viewCommand = "workload view --local my@id"
	hidden      = "invalid flag or value"
	cleanURL    = "https://host/x"
	hiddenURL   = "https://[hidden]"
	agentEnv    = "AI_AGENT=1"
)

var (
	errImage   = errors.New("image alpine@sha256:abc: denied")
	errMissing = errors.New(`no such local workload "my@id"`)
)

// report runs a command whose work fails with err.
func report(t *testing.T, args string, err error, stdout io.Writer) (int, string) {
	t.Helper()

	var stderr strings.Builder

	var local localWorkloads

	var deps factory.Factory

	local.err = err
	deps.LocalWorkloads, deps.Stdout, deps.Stderr = &local, stdout, &stderr
	deps.LookupEnv = lookup(map[string]string{noUserConfigEnv: "1"})
	deps.StartServer = func(*cobra.Command, map[string]string) error { return err }
	deps.StartWorker = deps.StartServer

	status := root.Execute(t.Context(), deps, strings.Fields(args))

	return status, stderr.String()
}

func TestWorkloadErrors(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		args   string
		err    error
		status int
		want   string
	}{
		{"workload run --local -- true", errImage, 125, "error: failure: image alpine@sha256:abc: denied\n"},
		{
			"workload run --local -- true", fmt.Errorf("%w: %w", errImage, context.Canceled), 2,
			"error: interrupted: image alpine@sha256:abc: denied: context canceled\n",
		},
		{
			viewCommand + " --json", errMissing, 1,
			`{"code":"failure","exit_code":1,"hint":"","message":"no such local workload \"my@id\"",` +
				`"schema_version":"v1"}` + "\n",
		},
		{"workload list --local --limit=postgres://u:pw@db", nil, 1, "error: usage: " + hidden + "\n"},
		{
			viewCommand + " --json", &cmdutil.FlagError{Err: errMissing}, 1,
			`{"code":"usage","exit_code":1,"hint":"","message":"` + hidden + `","schema_version":"v1"}` + "\n",
		},
		{"workload run --rm=u:pw@db", nil, 125, "error: usage: " + hidden + "\n"},
	} {
		status, got := report(t, test.args, test.err, io.Discard)
		if status != test.status || got != test.want {
			t.Errorf("%s: exit %d, %q, want %d, %q", test.args, status, got, test.status, test.want)
		}
	}
}

// A wrong argument ends a command before it reads its output flags.
func TestUsageErrorsAsJSON(t *testing.T) {
	t.Parallel()

	const limit = "--limit must be at least 1"

	for _, test := range []struct{ env, args, message string }{
		{"", "list --local --limit=0 --json", limit},
		{"", "list --local --limit 0 --format json", limit},
		{"AFAKT_OUTPUT=json", "list --local --limit=0", limit},
		{agentEnv, "list --local --limit=0", limit},
		{agentEnv, "list --local --limit=0 --plain", ""},
		{"", "list --json --locl", "unknown flag: --locl"},
		{"", "list --locl --json", "unknown flag: --locl"},
		{"", "list --locl -- --json", ""},
		{"", "list ---local --json", "bad flag syntax: ---local"},
		{"", "list --json ---local", "bad flag syntax: ---local"},
		{"", "list --local --limit --json", ""},
		{"", "list --local --limit=postgres://u:pw@db --json", hidden},
		{"", "list --local --json --plain", ""},
		{"", "view --local --json", "accepts 1 arg(s), received 0"},
		{"", "view my-id --json", "--local is required; server workloads are not available yet"},
		{agentEnv, "delete --local", ""},
	} {
		var stderr strings.Builder

		var deps factory.Factory

		name, value, _ := strings.Cut(test.env, "=")
		deps.LocalWorkloads, deps.Stdout, deps.Stderr = new(localWorkloads), io.Discard, &stderr
		deps.LookupEnv = lookup(map[string]string{name: value})

		args := append([]string{workloadCommand}, strings.Fields(test.args)...)
		status, got := root.Execute(t.Context(), deps, args), stderr.String()

		want := `{"code":"usage","exit_code":1,"hint":"afakt workload ` + args[1] + ` --help","message":"` +
			test.message + `","schema_version":"v1"}` + "\n"
		if status != 1 || (test.message != "" && got != want) ||
			(test.message == "" && !strings.HasPrefix(got, "error: usage: ")) {
			t.Errorf("%s %s: exit %d, %q, want %q", test.env, test.args, status, got, test.message)
		}
	}
}

func TestURLErrors(t *testing.T) {
	t.Parallel()

	for _, pair := range [][2]string{
		{`Get "https://u:pw@host/x?sig=abc": EOF`, `Get "https://host/x": EOF`},
		{"https://u:pw@host/x?sig=abc", cleanURL},
		{"(https://user@host/x#abc), then", "(https://host/x), then"},
		{`https://host/x?a=\"b\"&sig=abc: EOF`, "https://host/x: EOF"},
		{"https://u:p@w@host/x", hiddenURL},
		{"https://u:p/w@host/x", hiddenURL},
		{"https://u:123/w@host/x", hiddenURL},
		{"https://u:123?w@host/x", hiddenURL},
		{"https://us/er:pw@host/x", hiddenURL},
		{"https://to/ken@host", hiddenURL},
		{"https://u:p@w/w@host/x", hiddenURL},
		{"https://host/x?sig=a@b", hiddenURL},
		{"https://proxy/https://u:pw@host/x", hiddenURL},
		{"nats://u:pw@a,nats://u:pw@b: refused", "nats://[hidden]: refused"},
		{"file:///tmp/a#1?b@c is gone", "file:///tmp/a#1?b@c is gone"},
		{"file:///a,https://u:pw@host is gone", "file://[hidden] is gone"},
		{"oci://u:pw@host/x@sha256:abc", "oci://host/x@sha256:abc"},
		{"oci://host:5000/x@sha256:abc is gone", "oci://host:5000/x@sha256:abc is gone"},
		{"oci://[::1]:5000/x@sha256:abc", "oci://[::1]:5000/x@sha256:abc"},
		{"see https://host/x, or ask me@work? Item #1.", "see https://host/x, or ask me@work? Item #1."},
	} {
		text, want := pair[0], pair[1]
		//nolint:err113 // The text is the input.
		err := errors.New(text)

		_, got := report(t, viewCommand, err, io.Discard)
		if got != "error: failure: "+want+"\n" {
			t.Errorf("%q became %q, want %q", text, got, want)
		}

		_, got = report(t, viewCommand+" --json", err, io.Discard)

		message := `"message":"` + strings.ReplaceAll(want, `"`, `\"`) + `",`
		if !strings.Contains(got, message) {
			t.Errorf("%q became %q, want the message %q", text, got, want)
		}
	}
}

func TestServiceErrors(t *testing.T) {
	t.Parallel()

	secret := fmt.Errorf("%w: %w", errAt, context.Canceled)
	asJSON := cmdutil.OutputMode{Format: cmdutil.ModeJSON, Agent: false}

	for _, args := range []string{
		server, "server start", worker, "worker start",
		"--port=0 server", "--help=false server start", "--port=0 worker", "--help=false worker start",
	} {
		status, got := report(t, args, secret, io.Discard)
		if status != 2 || got != "error: interrupted: "+hidden+"\n" {
			t.Errorf("%s: exit %d, %q", args, status, got)
		}

		status, got = report(t, args, &cmdutil.ModeError{Err: secret, Mode: asJSON}, io.Discard)
		if status != 2 || got != `{"code":"interrupted","exit_code":2,"hint":"","message":"`+hidden+
			`","schema_version":"v1"}`+"\n" {
			t.Errorf("%s: exit %d, %q", args, status, got)
		}
	}
}

type brokenOutput struct{}

func (brokenOutput) Write([]byte) (int, error) { return 0, errAt }

// The root command can't tell which command was meant.
func TestRootErrors(t *testing.T) {
	t.Parallel()

	status, got := report(t, "--version", nil, brokenOutput{})
	if status != 1 || got != "error: failure: "+hidden+"\n" {
		t.Errorf("exit %d, %q", status, got)
	}
}
