// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package create_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/authclient"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	issuedID   = "af_token_01mb7mge0qe4eb9yd34x0xpyg3"
	expiry     = "2027-01-01T12:05:00Z"
	pasted     = "afakt_af_example_string_to_paste"
	signedPart = "eyJhbGciOiJFUzI1NiIs"
	login      = "af-next auth login"
	made       = `{"id":"` + issuedID + `","expiresAt":"` + expiry + `","token":"` + pasted + `"}`
)

func createToken(
	t *testing.T,
	handler http.HandlerFunc,
	args ...string,
) (int, string, string, int32) {
	t.Helper()

	var calls atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			calls.Add(1)

			if request.Method != http.MethodPost || request.URL.Path != "/api/v1/auth/tokens" {
				t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
			}

			handler(writer, request)
		}),
	)
	defer server.Close()

	var out, diagnostic strings.Builder

	root := new(cobra.Command)
	root.Use, root.SilenceErrors, root.SilenceUsage = "token", true, true
	root.SetOut(&out)
	root.SetErr(&diagnostic)

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }
	root.AddCommand(create.NewCmdCreate(create.Options{
		Client: authclient.Options{
			Connect: func() (*sdk.Client, error) {
				var config sdk.Config

				config.Address = server.URL

				return sdk.New(config)
			},
			Process: process, Output: cli.RegisterOutputFlags(root, "AFAKT_NEXT_"),
		},
		Invocation: func() string { return "afakt-next" }, LoginProgram: "af-next",
	}, create.Run))

	root.SetArgs(append([]string{"create"}, args...))

	err := root.ExecuteContext(t.Context())
	status := cli.Exit(err, &diagnostic, cli.OutputMode{Format: "", Agent: false})

	t.Logf(
		"create %v exited %d, stdout %q, stderr %q",
		args,
		status,
		out.String(),
		diagnostic.String(),
	)

	return status, out.String(), diagnostic.String(), calls.Load()
}

func answer(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}
}

func TestCreateOutput(t *testing.T) {
	t.Parallel()

	for _, test := range []struct{ mode, want string }{
		{"--format=human", "Run " + login + " on the other computer and paste the string at the hidden prompt.\n" +
			"It works once, for five minutes, and expires at " + expiry + ".\n\n" + pasted + "\n"},
		{"--plain", pasted + "\n"},
		{"--json", `{"expiresAt":"` + expiry + `","id":"` + issuedID +
			`","schema_version":"v1","token":"` + pasted + `"}` + "\n"},
	} {
		status, out, err, calls := createToken(t, answer(http.StatusCreated, made), test.mode)
		if status != 0 || out != test.want || err != "" || calls != 1 {
			t.Error("unexpected create result")
		}
	}
}

func TestCreateFailures(t *testing.T) {
	t.Parallel()

	truncated := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "1024")
		answer(http.StatusCreated, made)(w, r)
	}

	const list = "afakt-next auth token list"

	for _, test := range []struct {
		name, want string
		handler    http.HandlerFunc
	}{
		{"cut", list, truncated},
		{"bad JSON", list, answer(http.StatusCreated, `{"token":"`+pasted)},
		{"bad date", list, answer(http.StatusCreated, strings.ReplaceAll(made, expiry, signedPart))},
		{"bad token", list, answer(http.StatusCreated, strings.ReplaceAll(made, pasted, signedPart))},
		{"refused", "not-allowed", answer(http.StatusForbidden, pasted)},
		{"missing origin", "server.af_api_origin", answer(http.StatusConflict,
			`{"code":"AFAPIOriginNotSet","detail":"`+signedPart+` `+pasted+`"}`)},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			status, out, err, calls := createToken(t, test.handler, "--json")
			if status == 0 || out != "" || calls != 1 || !strings.Contains(err, test.want) ||
				strings.Contains(err, "example_string") || strings.Contains(err, signedPart) {
				t.Error("unexpected create failure")
			}
		})
	}
}

func TestCreateRefusesPastedArgument(t *testing.T) {
	t.Parallel()

	status, out, err, calls := createToken(t, answer(http.StatusCreated, made), pasted)
	if status == 0 || out != "" || calls != 0 || strings.Contains(err, pasted) {
		t.Error("unexpected argument refusal")
	}
}
