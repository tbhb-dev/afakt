// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies dependencies for afakt commands.
package factory

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// Runner starts a configured service.
type Runner func(context.Context, *slog.Logger, config.Config) error

// LocalWorkloads performs workload operations without a service.
type LocalWorkloads interface {
	// Create runs command as the main process. An empty one never ends.
	Create(ctx context.Context, image string, command []string) (string, error)
	// Run is Create, then waits for the main process. remove deletes the
	// workload afterwards.
	Run(
		ctx context.Context,
		image string,
		command []string,
		remove bool,
		stdout, stderr io.Writer,
	) (int, error)
	Exec(
		ctx context.Context,
		workloadID string,
		args []string,
		stdin io.Reader, // A nil reader gives the command an empty input.
		stdout, stderr io.Writer,
	) (int, error)
	Shell(
		ctx context.Context,
		workloadID, terminalType string,
		stdin *os.File,
		stdout, stderr io.Writer,
	) (int, error)
	Delete(ctx context.Context, workloadID string) error
	List(ctx context.Context) ([]workload.Local, error)
	View(ctx context.Context, workloadID string) (workload.LocalView, error)
}

// Factory holds dependencies for one invocation.
type Factory struct {
	Stdout, Stderr       io.Writer
	LookupEnv            func(string) (string, bool)
	Version              string
	ServerRun, WorkerRun Runner
	LocalWorkloads       LocalWorkloads
}

// ServerPort is the default for server startup.
const ServerPort = 8080

// WorkerPort is the default for worker startup.
const WorkerPort = 8081

// Start builds a fresh set of service flags for a start command or its bare alias.
func (deps Factory) Start(service string, port uint16, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "start", "Start the afakt "+service
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	flags := cmd.Flags()
	flags.String("port", "", "Service port (0 chooses a free port)")
	flags.Bool("no-user-config", false, "Skip system and user config")

	changed := make(map[string]string)

	names := []string{"temporal-address", "temporal-namespace", "postgres-url", "nats-url"}
	// Only the server takes a lock on the database.
	if service == "server" {
		names = append(names, "postgres-direct-url")
	}

	for _, name := range names {
		env := "AFAKT_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
		usage := "--" + name + " (" + env + ")"

		if service == "worker" {
			usage += ", ignored by the worker"
		}

		flags.Func(name, usage, func(value string) error {
			changed[name] = value

			return config.CheckAddressFlag(name, value)
		})
	}

	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		for _, name := range []string{"port", "no-user-config"} {
			if flags.Changed(name) {
				changed[name] = flags.Lookup(name).Value.String()
			}
		}

		cfg, err := config.LoadFlags(changed, deps.LookupEnv, port, deps.Stderr)
		if err != nil {
			return cmd.FlagErrorFunc()(cmd, err)
		}

		cfg.Version = deps.Version

		return run(cmd.Context(), slog.New(slog.NewJSONHandler(deps.Stderr, nil)), cfg)
	}

	return cmd
}

var errLocal = errors.New("--local is required; server workloads are not available yet")

// RequireLocal registers the local flag and refuses the unavailable server path.
func RequireLocal(cmd *cobra.Command) {
	local := cmd.Flags().Bool("local", false, "Use the local macOS workload supervisor")
	cmd.PreRunE = func(command *cobra.Command, _ []string) error {
		if !*local {
			return cmdutil.FlagErrorFunc(command, errLocal)
		}

		return nil
	}
}
