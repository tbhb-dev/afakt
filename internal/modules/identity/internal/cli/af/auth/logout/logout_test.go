// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package logout_test

import (
	"bytes"
	"context"
	"encoding/pem"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/logout"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	testProgram = "af-next"
	testAdmin   = "afakt-next"
	expiredCase = "expired"
	retained    = `delete C:\Users\alice\af.key by hand`
)

var errRetained = errors.New(retained)

type logoutCase struct {
	name, want              string
	serverError, localError error
	cert                    string
}

func TestLogout(t *testing.T) {
	t.Parallel()

	const (
		broken  = "the server could not confirm sign-out.|afakt-next auth list|afakt-next auth delete ID"
		expired = "signed out on this computer.|the saved certificate has expired already."
		jsonV1  = `"schema_version":"v1"|`
	)

	for _, trial := range []logoutCase{
		{"confirmed", "Signed out.", nil, nil, ""},
		{"json", jsonV1 + `"local_removed":true|"server_confirmed":true`, nil, nil, ""},
		{"offline", "afakt-next auth delete test-client", identity.ErrAFNoAnswer, nil, ""},
		{expiredCase, expired, identity.ErrAFExpired, nil, ""},
		{"expired-cert", expired, identity.ErrKeyUnreadable, nil, expiredCase},
		{"bad-cert-pem", "can continue", identity.ErrKeyUnreadable, nil, "not-pem"},
		{"bad-cert-der", "can continue", identity.ErrKeyUnreadable, nil, "bad-der"},
		{"json-expired", jsonV1 + `"server_confirmed":false|expired already`, identity.ErrAFExpired, nil, ""},
		{"broken", "Signed out on this computer.|" + broken, identity.ErrBrokenSignIn, nil, ""},
		{"json-broken", jsonV1 + `"server_confirmed":false|"revoke_command":|` + broken, identity.ErrBrokenSignIn, nil, ""},
		{"unreadable", "certificates", identity.ErrKeyUnreadable, nil, ""},
		{"retained", retained, identity.ErrAFNoAnswer, errRetained, ""},
		{"workload", "A workload uses its own identity", nil, identity.ErrInWorkload, ""},
	} {
		t.Run(trial.name, func(t *testing.T) {
			t.Parallel()

			checkLogout(t, trial)
		})
	}
}

func TestLogoutHelp(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	root := new(cobra.Command)
	root.Use = testProgram
	root.SetOut(&out)

	opts := logout.Options{
		Process: cli.Process{
			Args: nil, Stdin: nil, Stdout: &out, Stderr: &out, LookupEnv: nil, Version: "test",
		},
		Output:  cli.RegisterOutputFlags(root, "AFAKT_NEXT_"),
		Program: testProgram,
		Admin:   testAdmin,
		SignOut: nil,
		End:     nil,
		Now:     nil,
	}
	root.AddCommand(logout.NewCmdLogout(opts, logout.Run))
	root.SetArgs([]string{"logout", "--help"})

	err := root.ExecuteContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	shown := out.String()
	for _, want := range []string{
		"Examples:", "af-next auth logout", "Exit status:", "0 ", "1 ", "2 ",
	} {
		if !strings.Contains(shown, want) {
			t.Errorf("logout --help missing %q: %q", want, shown)
		}
	}
}

func logoutCert(t *testing.T, kind string) (string, time.Time) {
	t.Helper()

	switch kind {
	case expiredCase:
		leaf := spiffetest.NewAuthority(t, "example.test").AF(t, "test-client").Leaf
		certPEM := pem.EncodeToMemory(
			&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: leaf.Raw},
		)

		return string(certPEM), leaf.NotAfter
	case "not-pem":
		return "not-a-certificate", time.Now()
	case "bad-der":
		bad := pem.EncodeToMemory(
			&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: []byte("bad")},
		)

		return string(bad), time.Now()
	default:
		return "", time.Time{}
	}
}

func checkLogout(t *testing.T, trial logoutCase) {
	t.Helper()

	var out bytes.Buffer

	certPEM, nowAfter := logoutCert(t, trial.cert)
	opts := logout.Options{
		Process: cli.Process{
			Args: nil, Stdin: nil, Stdout: &out, Stderr: &out, LookupEnv: nil, Version: "test",
		},
		Output: nil, End: nil, Program: testProgram, Admin: testAdmin,
		Now: func() time.Time { return nowAfter },
		SignOut: func(context.Context, logout.EndRemote) (identity.LocalSignIn, error, error) {
			var saved identity.LocalSignIn

			if !errors.Is(trial.serverError, identity.ErrBrokenSignIn) {
				saved.ClientID, saved.Certificate = "test-client", certPEM
			}

			return saved, trial.serverError, trial.localError
		},
	}

	root := new(cobra.Command)
	root.Use, root.SilenceUsage, root.SilenceErrors = testProgram, true, true
	root.SetOut(&out)

	opts.Process.LookupEnv = func(string) (string, bool) { return "", false }
	opts.Output = cli.RegisterOutputFlags(root, "AFAKT_NEXT_")
	root.AddCommand(logout.NewCmdLogout(opts, logout.Run))

	args, mode := []string{"logout"}, cli.OutputMode{Format: cli.ModeHuman, Agent: false}
	if strings.HasPrefix(trial.name, "json") {
		args = append(args, "--json")
		mode.Format = cli.ModeJSON
	}

	root.SetArgs(args)
	err := root.ExecuteContext(t.Context())
	cli.Exit(err, &out, mode)
	checkLogoutOutput(t, trial, mode, out.String(), err)
}

func checkLogoutOutput(
	t *testing.T, trial logoutCase, mode cli.OutputMode, shown string, err error,
) {
	t.Helper()

	for want := range strings.SplitSeq(trial.want, "|") {
		if !strings.Contains(strings.ToLower(shown), strings.ToLower(want)) {
			t.Errorf("logout = %q, want %q", shown, want)
		}
	}

	if strings.HasPrefix(trial.name, expiredCase) &&
		strings.Contains(strings.ToLower(shown), "can continue") {
		t.Errorf("expired logout warned about active access: %q", shown)
	}

	if trial.name == "retained" && strings.Contains(shown, `\\`) {
		t.Errorf("retained cleanup doubled backslashes: %q", shown)
	}

	if err == nil && mode.Format == cli.ModeHuman {
		checkOutputWidth(t, shown)
	}

	t.Log(shown)
}

func checkOutputWidth(t *testing.T, shown string) {
	t.Helper()

	const width = 60
	for line := range strings.SplitSeq(shown, "\n") {
		if len(line) > width {
			t.Errorf("logout output exceeds %d columns: %q", width, line)
		}
	}
}
