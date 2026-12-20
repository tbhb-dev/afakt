// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package start starts the afakt server.
package start

import (
	"log/slog"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/config"
)

// NewCmdStart resolves explicit flags before running the server.
func NewCmdStart(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "start", "Start the afakt server"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	flags := cmd.Flags()
	flags.String("port", "", "Service port (0 chooses a free port)")
	flags.Bool("no-user-config", false, "Skip system and user config")
	flags.Bool("no-worker", false, "Disable the embedded worker")

	changed := make(map[string]string)

	var invalid error

	for _, name := range []string{"temporal-address", "temporal-namespace", "postgres-url", "nats-url"} {
		env := "AFAKT_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
		flags.Func(name, "--"+name+" ("+env+")", func(value string) error {
			// pflag echoes the raw value on error. Keep the first failure until RunE.
			if invalid == nil {
				invalid = config.CheckAddressFlag(name, value)
				changed[name] = value
			}

			return nil
		})
	}

	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		if invalid != nil {
			return cmdutil.FlagErrorFunc(cmd, invalid)
		}

		for _, name := range []string{"port", "no-user-config", "no-worker"} {
			if flags.Changed(name) {
				changed[name] = flags.Lookup(name).Value.String()
			}
		}

		cfg, err := config.LoadFlags(changed, deps.LookupEnv, factory.ServerPort, deps.Stderr)
		if err != nil {
			return cmdutil.FlagErrorFunc(cmd, err)
		}

		return deps.ServerRun(cmd.Context(), slog.New(slog.NewJSONHandler(deps.Stderr, nil)), cfg)
	}

	return cmd
}
