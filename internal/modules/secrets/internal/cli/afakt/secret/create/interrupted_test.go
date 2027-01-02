// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/secrets/internal/cli/afakt/secret/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/secrets"
)

const (
	named     = "work"
	sshKey    = "ssh-key"
	useClaude = invoked + " llm profile create claude-code work --secret work"
	mayHave   = "The server gave no answer, so it may have the value, as the secret "
	didNotGet = "The server didn't get the value, so it isn't stored."
)

// client is the real client of the server at address.
func client(t *testing.T, address string) *secrets.ClientWithResponses {
	t.Helper()

	through, err := sdk.New(sdk.Config{
		Address: address, Socket: "", CheckPeer: nil, Timeout: 0, MaxAnswer: 0,
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	server, err := secrets.NewClientWithResponses(through.URL(), secrets.WithHTTPClient(through))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return server
}

// silent is a server that says yes to a dry run. Then it takes a whole request and does
// what after says, without an answer.
func silent(t *testing.T, after func(*http.Request)) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Has("dryRun") {
			out.Header().Set("Content-Type", "application/json")

			_, err := io.WriteString(out, `{"tool":""}`)
			if err != nil {
				t.Error(err)
			}

			return
		}

		body, err := io.ReadAll(req.Body)
		if err != nil || !strings.Contains(string(body), marker) {
			t.Errorf("the server got %q, %v", body, err)
		}

		after(req)

		panic(http.ErrAbortHandler)
	}))
	t.Cleanup(server.Close)

	return server.URL
}

// failed runs the command's runner and returns what a person sees.
func failed(
	ctx context.Context, t *testing.T, server create.Server, kind, name, format string,
) (int, string) {
	t.Helper()

	var out strings.Builder

	asked := request(kind, strings.NewReader("not this"), &out)
	asked.Name, asked.Format = name, format
	asked.Prompter = &person{typed: marker, question: "", err: nil}

	err := create.Run(ctx, server, asked)

	out.Reset() // What it said about the value it got.

	status := cli.Exit(err, &out,
		cli.OutputMode{Format: format, Agent: false})

	if strings.Contains(out.String(), marker) {
		t.Errorf("the value is in %q", &out)
	}

	return status, out.String()
}

// Ctrl+C while the server saves the value: the server may have it, and the message has
// the command that uses it.
func TestInterruptedSignIn(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)

	address := silent(t, func(req *http.Request) {
		cancel(new(cli.CancelError))
		<-req.Context().Done()
	})

	status, out := failed(ctx, t, client(t, address), claude, named, cli.ModePlain)

	want := "error: interrupted: " + mayHave + "work. If it has no such secret, run " +
		invoked + " secret create claude-code-oauth-token work once more. When the server runs, " +
		"use the secret: " + useClaude + "\n"
	if status != 2 || out != want {
		t.Errorf("exit %d, %q, want %q", status, out, want)
	}
}

// The server ends while it saves the value.
func TestServerEnds(t *testing.T) {
	t.Parallel()

	address := silent(t, func(*http.Request) {})

	for _, test := range []struct{ kind, name, command string }{
		{claude, named, useClaude},
		{"codex-login", named, invoked + " llm profile create codex work --secret work"},
		{github, named, afInvoked + " workload create --image IMAGE --github-token work"},
		{sshKey, named, invoked + " secret create ssh-key work"},
		// A name that the server can't take can be a token, so it isn't repeated.
		{github, marker + "_1", afInvoked + " workload create --image IMAGE --github-token NAME"},
	} {
		status, out := failed(
			t.Context(),
			t,
			client(t, address),
			test.kind,
			test.name,
			cli.ModePlain,
		)
		if status != 1 || !strings.HasPrefix(out, "error: unknown-result: "+mayHave) ||
			!strings.HasSuffix(out, ": "+test.command+"\n") {
			t.Errorf("%s: exit %d, %q", test.kind, status, out)
		}
	}

	status, out := failed(t.Context(), t, client(t, address), claude, named, cli.ModeJSON)
	if status != 1 || !strings.Contains(out, `"code":"unknown-result"`) ||
		!strings.Contains(out, `"hint":"`+useClaude+`"`) {
		t.Errorf("JSON: exit %d, %q", status, out)
	}
}

// No connection opens, so the server can't have the value.
func TestNeverConnected(t *testing.T) {
	t.Parallel()

	ended := httptest.NewServer(http.NotFoundHandler())
	ended.Close()

	status, out := failed(t.Context(), t, client(t, ended.URL), claude, named, cli.ModePlain)
	if status != 1 || !strings.HasPrefix(out, "error: server-unreachable: "+didNotGet+" ") ||
		strings.Contains(out, "may have") {
		t.Errorf("a server that ended: exit %d, %q", status, out)
	}

	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(new(cli.CancelError))

	address := silent(t, func(*http.Request) { t.Error("a request reached the server") })

	status, out = failed(ctx, t, client(t, address), claude, named, cli.ModePlain)
	if status != 2 || out != "error: interrupted: "+didNotGet+"\n" {
		t.Errorf("an interrupt first: exit %d, %q", status, out)
	}
}
