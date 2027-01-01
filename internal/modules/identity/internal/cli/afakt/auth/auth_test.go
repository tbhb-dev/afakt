// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package auth_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth/token/create"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/authclient"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	deleteWord = "delete"
	listWord   = "list"
	dryRunFlag = "--dry-run"
	jsonFlag   = "--json"

	contentType   = "Content-Type"
	jsonType      = "application/json"
	pasteFragment = "example_string"

	sessionID  = "e56f87e7-e705-59d8-9329-c037113715d0"
	pasted     = "afakt_af_example_string_to_paste"
	signedPart = "eyJhbGciOiJFUzI1NiIs"
	hostname   = `studio\u001b[2J\nnext`
)

func execute(t *testing.T, server *httptest.Server, args ...string) (int, string, string) {
	t.Helper()

	var out, diagnostic strings.Builder

	root := new(cobra.Command)
	root.Use, root.SilenceErrors, root.SilenceUsage = "afakt", true, true
	root.SetOut(&out)
	root.SetErr(&diagnostic)

	output := cli.RegisterOutputFlags(root, "AFAKT_NEXT_")

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }
	root.AddCommand(auth.NewCmdAuth(create.Options{
		Client: authclient.Options{
			Connect: func() (*sdk.Client, error) {
				var config sdk.Config

				config.Address = server.URL

				return sdk.New(config)
			},
			Process: process, Output: output,
		},
		LoginProgram: "af-next",
	}))

	root.SetArgs(append([]string{"auth"}, args...))

	command, err := root.ExecuteContextC(t.Context())
	mode := output.UsageMode(command, err, args, process.Getenv)
	status := cli.Exit(err, &diagnostic, mode)

	stdout, stderr := out.String(), diagnostic.String()
	t.Logf("auth %v exited %d, stdout %q, stderr %q", args, status, stdout, stderr)

	return status, stdout, stderr
}

func TestBadAuthAnswers(t *testing.T) {
	t.Parallel()

	sessionArgs := []string{listWord}
	sessionDelete := []string{deleteWord, sessionID}

	const empty = "{}"

	for _, test := range []struct {
		name   string
		args   []string
		status int
		body   string
	}{
		{"session list missing", sessionArgs, http.StatusOK, empty},
		{"session date", sessionArgs, http.StatusOK, strings.ReplaceAll(sessionList, signInTime, signedPart)},
		{"certificate date", sessionArgs, http.StatusOK, strings.ReplaceAll(sessionList, certEnd, pasted)},
		{"session list refused", sessionArgs, http.StatusForbidden, pasted},
		{"session deletion bad status", sessionDelete, http.StatusOK, empty},
		{"session deletion refused", sessionDelete, http.StatusForbidden, pasted},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(
				http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
					writer.Header().Set(contentType, jsonType)
					writer.WriteHeader(test.status)
					_, _ = io.WriteString(writer, test.body)
				}),
			)
			defer server.Close()

			status, out, diagnostic := execute(t, server, test.args...)
			if status != 1 || out != "" || strings.Contains(diagnostic, pasteFragment) ||
				strings.Contains(diagnostic, signedPart) {
				t.Error("expected a diagnostic without credentials")
			}
		})
	}
}
