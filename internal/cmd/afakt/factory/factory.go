// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package factory supplies dependencies for afakt commands.
package factory

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/cmdutil/service"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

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
	service.Streams

	Version                         string
	ServerRun, ServerTry, WorkerRun service.Runner // ServerTry is for --try.
	LocalWorkloads                  LocalWorkloads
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
