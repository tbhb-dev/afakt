// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package healthcheck probes server readiness.
package healthcheck

import (
	"context"
	"io"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/config"
)

// Probe checks readiness using the resolved server configuration.
type Probe func(context.Context, config.Config, io.Writer) error

// NewCmdHealthcheck builds the hidden readiness probe.
func NewCmdHealthcheck(deps factory.Factory, run Probe) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short, cmd.Hidden = "healthcheck", "Check server readiness", true
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		cfg, err := config.LoadFlags(nil, deps.LookupEnv, service.ServerPort, deps.Stderr)
		if err != nil {
			return cmd.FlagErrorFunc()(cmd, err)
		}

		return run(cmd.Context(), cfg, cmd.OutOrStdout())
	}

	return cmd
}

// Run checks the readiness endpoint. If the server isn't ready, it prints the answer to
// out, which names each check and whether it passed. Docker keeps that in the container's
// health log, and the updater of the Docker deployment reads it.
//
//nolint:forbidigo // A probe with a limit of 4 seconds, which needs no other fault handling.
func Run(ctx context.Context, cfg config.Config, out io.Writer) error {
	const timeout = 4 * time.Second

	failed := &cmdutil.SilentError{Err: &cmdutil.ExitError{ExitCode: 1}}

	address := net.JoinHostPort(cfg.Server.API, strconv.Itoa(int(cfg.Port)))

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/readyz", nil)
	if err != nil {
		return failed
	}

	var client http.Client

	client.Timeout = timeout

	resp, err := client.Do(req)
	if err != nil {
		return failed
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusOK {
		return nil
	}

	// A lost reason leaves the answer what it is: the server isn't ready.
	_, _ = io.Copy(out, resp.Body)

	return failed
}
