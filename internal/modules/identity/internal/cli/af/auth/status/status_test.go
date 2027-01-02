// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package status_test

import (
	"bytes"
	"encoding/pem"
	"fmt"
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
	brokenCertificate  bool
}

const (
	width        = 60
	brokenPEM    = "unreadable-certificate-marker"
	loginHint    = `"hint":"af-next auth login"`
	unsignedJSON = `"state":"not-signed-in"` + "\n" + loginHint
	brokenJSON   = `"code":"broken-sign-in"` + "\n" + loginHint
	signedInJSON = `"state":"signed-in"
"schema_version":"v1"
"trust_domain":"example.test"
"expires_at":
"model":"openai:example"`
)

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
	brokenRecord := fmt.Errorf("%w: %s", identity.ErrBrokenSignIn, brokenPEM)

	for _, trial := range []statusCase{
		{"signed-in", cli.ModeHuman, "Certificate ends:\nModel: openai:example", nil, cert.NotBefore, false},
		{"expired", cli.ModeHuman, "Certificate ended:", nil, cert.NotAfter, false},
		{"workload", cli.ModeHuman, "Inside a workload", identity.ErrInWorkload, cert.NotBefore, false},
		{"unsigned", cli.ModeHuman, "no sign-in\naf-next auth login", identity.ErrNotSignedIn, time.Time{}, false},
		{"unsigned-json", cli.ModeJSON, unsignedJSON, identity.ErrNotSignedIn, time.Time{}, false},
		{"json", cli.ModeJSON, signedInJSON, nil, cert.NotBefore, false},
		{"broken-record", cli.ModeHuman, "broken-sign-in\naf-next auth login", brokenRecord, time.Time{}, false},
		{"broken-certificate", cli.ModeJSON, brokenJSON, nil, time.Time{}, true},
	} {
		t.Run(trial.name, func(t *testing.T) {
			t.Parallel()

			checkStatus(t, trial, local)
		})
	}
}

func checkStatus(t *testing.T, trial statusCase, local identity.LocalSignIn) {
	t.Helper()

	var out, diagnostic bytes.Buffer

	if trial.brokenCertificate {
		local.Certificate = brokenPEM
	}

	root := new(cobra.Command)
	root.Use = "af-next"
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetOut(&out)

	opts := status.Options{
		Process: cli.Process{
			Args:      nil,
			Stdin:     nil,
			Stdout:    &out,
			Stderr:    &diagnostic,
			LookupEnv: func(string) (string, bool) { return "", false },
			Version:   "test",
		},
		Output: cli.RegisterOutputFlags(root, "AFAKT_NEXT_"),
		Inspect: func() (identity.LocalSignIn, string, error) {
			return local, "/var/af/signin/af.key", trial.err
		},
		Agent: func() *status.Agent {
			return &status.Agent{
				Harness:  "codex",
				Session:  strings.Repeat("s", 128),
				Subagent: "",
				Model:    "openai:example",
				Effort:   "",
				Surface:  "",
			}
		},
		Computer: func() string { return "studio.local" },
		Now:      func() time.Time { return trial.when },
	}

	root.AddCommand(status.NewCmdStatus(opts, func(
		options status.Options, mode cli.ReadOutput, out io.Writer,
	) error {
		mode.Width = width

		return status.Run(options, mode, out)
	}))
	root.SetArgs([]string{"status", "--format", trial.format})

	err := root.ExecuteContext(t.Context())

	checkResult(t, trial, &out, &diagnostic, err)
}

func checkResult(t *testing.T, trial statusCase, out, diagnostic *bytes.Buffer, err error) {
	t.Helper()

	code := cli.Exit(err, diagnostic, cli.OutputMode{Format: cli.ModeHuman, Agent: false})
	shown := out.String() + diagnostic.String()

	if strings.HasPrefix(trial.name, "broken-") {
		if code != 1 || out.Len() != 0 {
			t.Errorf("broken sign-in exited with %d and wrote %d bytes to stdout", code, out.Len())
		}

		if strings.Contains(shown+fmt.Sprint(err), brokenPEM) {
			t.Fatal("certificate text leaked into the error")
		}
	} else if code != 0 {
		t.Fatalf("status failed: %s", diagnostic)
	}

	for want := range strings.SplitSeq(trial.want, "\n") {
		if !strings.Contains(shown, want) {
			t.Errorf("status = %q, want %q", shown, want)
		}
	}

	checkWidth(t, width, trial.format, shown)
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
