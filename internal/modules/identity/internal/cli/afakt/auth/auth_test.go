// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package auth_test

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/afakt/auth"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/authclient"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	listWord = "list"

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
	root.AddCommand(auth.NewCmdAuth(authclient.Options{
		Connect: func() (*sdk.Client, error) {
			var config sdk.Config

			config.Address = server.URL

			return sdk.New(config)
		},
		Process: process, Output: output,
	}))

	root.SetArgs(append([]string{"auth"}, args...))

	command, err := root.ExecuteContextC(t.Context())
	mode := output.UsageMode(command, err, args, process.Getenv)
	status := cli.Exit(err, &diagnostic, mode)

	stdout, stderr := out.String(), diagnostic.String()
	t.Logf("auth %v exited %d, stdout %q, stderr %q", args, status, stdout, stderr)

	return status, stdout, stderr
}
