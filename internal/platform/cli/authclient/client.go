// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package authclient connects sign-in commands to the server's Unix socket.
package authclient

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/auth"
)

// Options supplies the output settings and the client for a command.
type Options struct {
	Connect func() (*sdk.Client, error)
	Process cli.Process
	Output  *cli.OutputFlags
}

// Run resolves the output format and connects when the command runs.
func (opts Options) Run(
	cmd *cobra.Command,
	run func(*auth.ClientWithResponses, string) error,
) error {
	mode, err := opts.Process.ReadOutput(opts.Output, cmd.OutOrStdout())
	if err != nil {
		return cli.FlagErrorFunc(cmd, err)
	}

	err = opts.call(mode.Format, run)
	if err != nil {
		return &cli.ModeError{Err: err, Mode: mode.OutputMode}
	}

	return nil
}

func (opts Options) call(format string, run func(*auth.ClientWithResponses, string) error) error {
	socket, err := opts.Connect()
	if err != nil {
		return errors.Join(err)
	}

	server, err := auth.NewClientWithResponses(socket.URL(), auth.WithHTTPClient(socket))
	if err != nil {
		return fmt.Errorf("make the auth client: %w", err)
	}

	return run(server, format)
}
