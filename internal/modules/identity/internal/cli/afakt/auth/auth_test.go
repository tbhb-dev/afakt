// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package auth_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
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
	tokenWord  = "token"
	dryRunFlag = "--dry-run"
	jsonFlag   = "--json"

	contentType   = "Content-Type"
	jsonType      = "application/json"
	pasteFragment = "example_string"

	recordsPath = "/api/v1/auth/tokens"
	unusedID    = "af_token_01mb7mge0qe4eb9yd34x0xpyg3"
	usedID      = "af_token_01mb7mge0qe4eb9yd34x0xpyg4"
	sessionID   = "e56f87e7-e705-59d8-9329-c037113715d0"
	pasted      = "afakt_af_example_string_to_paste"
	signedPart  = "eyJhbGciOiJFUzI1NiIs"
	expiry      = "2027-01-01T12:05:00Z"
	hostname    = `studio\u001b[2J\nnext`
	recordsJSON = `{"tokens":[{"id":"` + unusedID + `","expiresAt":"` + expiry +
		`","token":"` + pasted + `"},{"id":"` + usedID + `","expiresAt":"` + expiry +
		`","usedBy":{"sessionID":"` + sessionID + `","computer":"` + hostname + `"},"jwt":"` + signedPart + `"}]}`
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
		Invocation: func() string { return "afakt-next" }, LoginProgram: "af-next",
	}))

	root.SetArgs(append([]string{"auth"}, args...))

	command, err := root.ExecuteContextC(t.Context())
	mode := output.UsageMode(command, err, args, process.Getenv)
	status := cli.Exit(err, &diagnostic, mode)

	stdout, stderr := out.String(), diagnostic.String()
	t.Logf("auth %v exited %d, stdout %q, stderr %q", args, status, stdout, stderr)

	return status, stdout, stderr
}

func TestTokenAdministration(t *testing.T) {
	t.Parallel()

	var deletes atomic.Int32

	server := httptest.NewServer(
		http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			serveTokens(t, writer, request, &deletes)
		}),
	)
	defer server.Close()

	for _, test := range []struct {
		args            []string
		status          int
		out, diagnostic string
		deletes         int32
	}{
		{[]string{listWord}, 0, `studio\x1b[2J\nnext`, "", 0},
		{[]string{listWord, jsonFlag}, 0, sessionID, "", 0},
		{[]string{deleteWord, unusedID, dryRunFlag}, 0, "Would delete sign-in token " + unusedID, "", 0},
		{[]string{deleteWord, usedID, dryRunFlag}, 1, "", "afakt-next auth delete " + sessionID, 0},
		{[]string{deleteWord, usedID}, 1, "", "afakt-next auth delete " + sessionID, 1},
		{[]string{deleteWord, pasted}, 1, "", "usage", 1},
		{[]string{deleteWord, unusedID}, 0, "Deleted sign-in token " + unusedID, "", 2},
	} {
		status, out, diagnostic := execute(t, server, append([]string{tokenWord}, test.args...)...)
		if status != test.status || !strings.Contains(out, test.out) ||
			!strings.Contains(diagnostic, test.diagnostic) || deletes.Load() != test.deletes {
			t.Error("unexpected token administration result")
		}

		for _, secret := range []string{pasteFragment, signedPart, "\x1b", "\nnext"} {
			if strings.Contains(out+diagnostic, secret) {
				t.Errorf("unsafe output for %v", test.args)
			}
		}
	}
}

func serveTokens(
	t *testing.T,
	writer http.ResponseWriter,
	request *http.Request,
	deletes *atomic.Int32,
) {
	t.Helper()

	writer.Header().Set(contentType, jsonType)

	switch {
	case request.Method == http.MethodGet && request.URL.Path == recordsPath:
		_, _ = io.WriteString(writer, recordsJSON)
	case request.Method == http.MethodDelete && request.URL.Path == recordsPath+"/"+unusedID:
		deletes.Add(1)
		writer.WriteHeader(http.StatusNoContent)
	case request.Method == http.MethodDelete && request.URL.Path == recordsPath+"/"+usedID:
		deletes.Add(1)
		writer.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(
			writer,
			`{"code":"TokenUsed","detail":"`+pasted+` `+signedPart+`"}`,
		)
	default:
		t.Errorf("unexpected request %s %s", request.Method, request.URL.Path)
		writer.WriteHeader(http.StatusBadRequest)
	}
}

func TestBadAuthAnswers(t *testing.T) {
	t.Parallel()

	tokenArgs := []string{tokenWord, listWord}
	sessionArgs := []string{listWord}
	tokenDelete := []string{tokenWord, deleteWord, unusedID}
	sessionDelete := []string{deleteWord, sessionID}

	const empty = "{}"

	for _, test := range []struct {
		name   string
		args   []string
		status int
		body   string
	}{
		{"token list missing", tokenArgs, http.StatusOK, empty},
		{"token date", tokenArgs, http.StatusOK, strings.ReplaceAll(recordsJSON, expiry, signedPart)},
		{"token use", tokenArgs, http.StatusOK, strings.ReplaceAll(recordsJSON, sessionID, pasted)},
		{"token list refused", tokenArgs, http.StatusForbidden, pasted},
		{"session list missing", sessionArgs, http.StatusOK, empty},
		{"session date", sessionArgs, http.StatusOK, strings.ReplaceAll(sessionList, signInTime, signedPart)},
		{"certificate date", sessionArgs, http.StatusOK, strings.ReplaceAll(sessionList, certEnd, pasted)},
		{"session list refused", sessionArgs, http.StatusForbidden, pasted},
		{"token deletion bad status", tokenDelete, http.StatusOK, empty},
		{"token deletion refused", tokenDelete, http.StatusForbidden, pasted},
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
