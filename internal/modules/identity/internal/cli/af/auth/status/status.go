// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package status reports what af knows about its sign-in on this computer.
package status

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/authfailure"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

const program = "af-next"

// Agent is the shell's claimed attribution, when there is an agent.
type Agent struct {
	Harness  string `json:"harness"`
	Session  string `json:"session,omitempty"`
	Subagent string `json:"subagent,omitempty"`
	Model    string `json:"model,omitempty"`
	Effort   string `json:"effort,omitempty"`
	Surface  string `json:"surface,omitempty"`
}

// Options supplies the local values displayed by status.
type Options struct {
	Process  cli.Process
	Output   *cli.OutputFlags
	Inspect  func() (identity.LocalSignIn, string, error)
	Agent    func() *Agent
	Computer func() string
	Now      func() time.Time
}

// Runner displays the current sign-in.
type Runner func(Options, cli.ReadOutput, io.Writer) error

// NewCmdStatus constructs the status command.
func NewCmdStatus(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "status", "Show the sign-in on this computer"
	cmd.Long = cmd.Short + ".\n\n" +
		"Exit status: 0 when status is shown or on help,\n" +
		"1 on failure, and 2 on interruption."
	cmd.Example = "  " + program + " auth status --json"
	cmd.Args = cli.WrapArgs(cli.CommandGroupArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		out := cmd.OutOrStdout()

		mode, err := opts.Process.ReadOutput(opts.Output, out)
		if err != nil {
			return cli.FlagErrorFunc(cmd, err)
		}

		err = run(opts, mode, out)
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

type snapshot struct {
	State, Address, TrustDomain, ID, Computer, Key, ExpiresAt, Hint string
	Agent                                                           *Agent
}

// Run shows the local record without opening a network connection or reading its key.
func Run(opts Options, mode cli.ReadOutput, out io.Writer) error {
	local, key, err := opts.Inspect()

	var record snapshot

	record.Agent = opts.Agent()

	switch {
	case errors.Is(err, identity.ErrInWorkload):
		record.State = "workload"
	case errors.Is(err, identity.ErrNotSignedIn):
		record.State = "not-signed-in"
		record.Hint = program + " auth login"
	case errors.Is(err, identity.ErrBrokenSignIn):
		return authfailure.BrokenSignIn(program)
	case err != nil:
		return errors.Join(err)
	default:
		expires, err := expiry(local.Certificate)
		if err != nil {
			return authfailure.BrokenSignIn(program)
		}

		record.State = "signed-in"
		if !opts.Now().Before(expires) {
			record.State = "sign-in-expired"
		}

		record.Address, record.TrustDomain = local.Address, local.TrustDomain
		record.ID = "spiffe://" + local.TrustDomain + "/af/" + local.ClientID
		record.Computer, record.Key = opts.Computer(), key
		record.ExpiresAt = expires.UTC().Format(time.RFC3339)
	}

	if mode.Format == cli.ModeJSON {
		return writeJSON(out, record)
	}

	return show(out, mode.Width, record)
}

func writeJSON(out io.Writer, record snapshot) error {
	fields := map[string]any{"schema_version": "v1", "state": record.State}
	if record.ExpiresAt != "" {
		fields["address"], fields["trust_domain"] = record.Address, record.TrustDomain
		fields["id"], fields["computer"], fields["key"] = record.ID, record.Computer, record.Key
		fields["expires_at"] = record.ExpiresAt
	}

	if record.Hint != "" {
		fields["hint"] = record.Hint
	}

	if record.Agent != nil {
		fields["agent"] = record.Agent
	}

	return cli.WriteJSON(out, fields)
}

func expiry(certificate string) (time.Time, error) {
	block, rest := pem.Decode([]byte(certificate))
	if block == nil || block.Type != "CERTIFICATE" || len(rest) != 0 {
		return time.Time{}, identity.ErrBrokenSignIn
	}

	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return time.Time{}, identity.ErrBrokenSignIn
	}

	return leaf.NotAfter, nil
}

func show(out io.Writer, width int, record snapshot) error {
	var shown strings.Builder

	switch record.State {
	case "workload":
		shown.WriteString("Inside a workload, using its own identity.\n")
	case "not-signed-in":
		shown.WriteString("This computer has no sign-in.\n")
		shown.WriteString(cli.Field(width, "Run", record.Hint))
	default:
		shown.WriteString(cli.Field(width, "Server", record.Address))
		shown.WriteString(cli.Field(width, "Trust domain", record.TrustDomain))
		shown.WriteString(cli.Field(width, "ID", record.ID))
		shown.WriteString(cli.Field(width, "Computer", record.Computer))
		shown.WriteString(cli.Field(width, "Key", record.Key))

		label := "Certificate ends"
		if record.State == "sign-in-expired" {
			label = "Certificate ended"
		}

		shown.WriteString(cli.Field(width, label, record.ExpiresAt))
	}

	agentFields(&shown, width, record.Agent)

	_, err := io.WriteString(out, shown.String())

	return errors.Join(err)
}

func agentFields(shown *strings.Builder, width int, agent *Agent) {
	if agent == nil {
		shown.WriteString("Agent: none\n")

		return
	}

	shown.WriteString(cli.Field(width, "Agent", agent.Harness))

	for _, pair := range [][2]string{
		{"Session", agent.Session},
		{"Subagent", agent.Subagent},
		{"Model", agent.Model},
		{"Effort", agent.Effort},
		{"Surface", agent.Surface},
	} {
		if pair[1] != "" {
			shown.WriteString(cli.Field(width, pair[0], pair[1]))
		}
	}
}
