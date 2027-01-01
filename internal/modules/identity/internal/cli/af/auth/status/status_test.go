// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package status_test

import (
	"bytes"
	"encoding/pem"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/cli/af/auth/status"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

type statusCase struct {
	name, format, want string
	err                error
	when               time.Time
}

const width = 60

func TestStatus(t *testing.T) {
	t.Parallel()

	const clientID = "0b6f0a57-6a2d-5c4e-9d3b-1f2a3c4d5e6a"

	cert := spiffetest.NewAuthority(t, "example.test").AF(t, clientID).Leaf
	local := identity.LocalSignIn{
		Address:     "https://af.example.test:8444",
		TrustDomain: "example.test",
		ClientID:    clientID,
		TrustBundle: nil,
		KeyInFile:   true,
		Certificate: string(
			pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: cert.Raw}),
		),
	}

	for _, trial := range []statusCase{
		{"signed-in", cli.ModeHuman, "Certificate ends:", nil, cert.NotBefore},
		{"expired", cli.ModeHuman, "Certificate ended:", nil, cert.NotAfter},
		{"workload", cli.ModeHuman, "Inside a workload", identity.ErrInWorkload, cert.NotBefore},
		{"unsigned", cli.ModeHuman, "no sign-in", identity.ErrNotSignedIn, cert.NotBefore},
		{"json", cli.ModeJSON, `"state":"signed-in"`, nil, cert.NotBefore},
	} {
		t.Run(trial.name, func(t *testing.T) {
			t.Parallel()

			checkStatus(t, trial, local)
		})
	}
}

func checkStatus(t *testing.T, trial statusCase, local identity.LocalSignIn) {
	t.Helper()

	var out bytes.Buffer

	opts := status.Options{
		Process: cli.Process{
			Args:      nil,
			Stdin:     nil,
			Stdout:    &out,
			Stderr:    &out,
			LookupEnv: nil,
			Version:   "test",
		},
		Output: nil,
		Inspect: func() (identity.LocalSignIn, string, error) {
			return local, "/var/af/signin/af.key", trial.err
		},
		Agent: func() *status.Agent {
			return &status.Agent{
				Harness:  "codex",
				Session:  strings.Repeat("s", 128),
				Subagent: "",
				Effort:   "",
				Surface:  "",
			}
		},
		Computer: func() string { return "studio.local" },
		Now:      func() time.Time { return trial.when },
	}

	root := new(cobra.Command)
	root.Use = "af-next"
	root.SetOut(&out)

	opts.Process.LookupEnv = func(string) (string, bool) { return "", false }
	opts.Output = cli.RegisterOutputFlags(root, "AFAKT_NEXT_")

	root.AddCommand(status.NewCmdStatus(opts, func(
		options status.Options, mode cli.ReadOutput, out io.Writer,
	) error {
		mode.Width = width

		return status.Run(options, mode, out)
	}))
	root.SetArgs([]string{"status", "--format", trial.format})

	err := root.ExecuteContext(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	shown := out.String()
	if !strings.Contains(shown, trial.want) {
		t.Errorf("status = %q, want %q", shown, trial.want)
	}

	checkWidth(t, width, trial.format, shown)

	t.Log(shown)
}

func checkWidth(t *testing.T, width int, format, shown string) {
	t.Helper()

	if format == cli.ModeHuman {
		for line := range strings.SplitSeq(shown, "\n") {
			if len(line) > width {
				t.Errorf("line exceeds %d columns: %q", width, line)
			}
		}
	}
}
