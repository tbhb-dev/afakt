// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package authclient connects sign-in commands to the server's Unix socket.
package authclient

import (
	"errors"
	"fmt"
	"net/http"
	"uuid"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/typeid"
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

// TokenID reports whether id is a canonical sign-in token ID.
func TokenID(id string) bool {
	canonical, err := typeid.Parse("af_token", id)

	return err == nil && canonical == id
}

// SessionID reports whether id is a canonical sign-in ID.
func SessionID(id string) bool {
	parsed, err := uuid.Parse(id)

	return err == nil && parsed.String() == id
}

// Failure reports a request failure without including the response or transport error.
// Both of those can contain a secret when the answer is malformed.
func Failure(err error) error {
	refused, answered := errors.AsType[*sdk.Error](err)

	switch {
	case cli.Interrupted(err):
		return new(cli.CancelError)
	case errors.Is(err, sdk.ErrUnreachable):
		return cli.NewCodeError("server-unreachable", "Couldn't reach the afakt server.")
	case errors.Is(err, sdk.ErrUnknownResult):
		return cli.NewCodeError("unknown-result", "The server's answer didn't arrive.")
	case answered && refused.Status == http.StatusNotFound:
		return cli.NewCodeError("not-found", "The server couldn't find the requested resource.")
	case answered && refused.Status == http.StatusForbidden:
		return cli.NewCodeError(
			"not-allowed",
			"The server refused access to the requested resource.",
		)
	default:
		return AnswerError()
	}
}

// AnswerError reports an unusable answer without exposing any of its fields.
func AnswerError() error {
	return cli.NewCodeError("server-answer", "Couldn't read the afakt server's answer.")
}
