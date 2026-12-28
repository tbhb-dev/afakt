// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package healthcheck probes server readiness.
package healthcheck

import (
	"context"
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
type Probe func(context.Context, config.Config) error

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

		return run(cmd.Context(), cfg)
	}

	return cmd
}

// Run checks the readiness endpoint without printing diagnostics.
//
//nolint:forbidigo // A probe with a limit of 4 seconds. Its exit status is the answer.
func Run(ctx context.Context, cfg config.Config) error {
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

	_ = resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return failed
	}

	return nil
}
