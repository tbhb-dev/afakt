// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package logout_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/logout"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

const retained = "delete afakt-af/key by hand"

var errRetained = errors.New(retained)

type logoutCase struct {
	name, want              string
	serverError, localError error
}

func TestLogout(t *testing.T) {
	t.Parallel()

	const broken = "the server could not confirm sign-out.|afakt-next auth list|afakt-next auth delete ID"

	for _, trial := range []logoutCase{
		{"confirmed", "Signed out.", nil, nil},
		{"json", `"serverConfirmed":true`, nil, nil},
		{"offline", "afakt-next auth delete test-client", identity.ErrAFNoAnswer, nil},
		{"broken", "Signed out on this computer.|" + broken, identity.ErrBrokenSignIn, nil},
		{"json-broken", `"serverConfirmed":false|` + broken, identity.ErrBrokenSignIn, nil},
		{"unreadable", "certificates", identity.ErrKeyUnreadable, nil},
		{"retained", retained, identity.ErrAFNoAnswer, errRetained},
		{"workload", "A workload uses its own identity", nil, identity.ErrInWorkload},
	} {
		t.Run(trial.name, func(t *testing.T) {
			t.Parallel()

			checkLogout(t, trial)
		})
	}
}

func checkLogout(t *testing.T, trial logoutCase) {
	t.Helper()

	var out bytes.Buffer

	opts := logout.Options{
		Process: cli.Process{
			Args:      nil,
			Stdin:     nil,
			Stdout:    &out,
			Stderr:    &out,
			LookupEnv: nil,
			Version:   "test",
		},
		Output: nil,
		End:    nil,
		Admin:  "afakt-next",
		SignOut: func(context.Context, logout.EndRemote) (identity.LocalSignIn, error, error) {
			var saved identity.LocalSignIn

			if !errors.Is(trial.serverError, identity.ErrBrokenSignIn) {
				saved.ClientID = "test-client"
			}

			return saved, trial.serverError, trial.localError
		},
	}

	root := new(cobra.Command)
	root.Use, root.SilenceUsage, root.SilenceErrors = "af-next", true, true
	root.SetOut(&out)

	opts.Process.LookupEnv = func(string) (string, bool) { return "", false }
	opts.Output = cli.RegisterOutputFlags(root, "AFAKT_NEXT_")
	root.AddCommand(logout.NewCmdLogout(opts, logout.Run))

	args := []string{"logout"}
	mode := cli.OutputMode{Format: cli.ModeHuman, Agent: false}

	if strings.HasPrefix(trial.name, "json") {
		args = append(args, "--json")
		mode.Format = cli.ModeJSON
	}

	root.SetArgs(args)
	err := root.ExecuteContext(t.Context())
	cli.Exit(err, &out, mode)
	shown := out.String()

	for want := range strings.SplitSeq(trial.want, "|") {
		if !strings.Contains(strings.ToLower(shown), strings.ToLower(want)) {
			t.Errorf("logout = %q, want %q", shown, want)
		}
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
