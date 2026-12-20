// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package afakt runs the service command line.
package afakt

import (
	"cmp"
	"context"
	"io"
	"os"

	"go.tbhb.dev/afakt/internal/bootstrap/server"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/root"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

// BuildInfo carries the stamped version.
type BuildInfo struct{ Version string }

// Main runs afakt and returns its process status.
func Main(ctx context.Context, build BuildInfo, args []string, stdout, stderr io.Writer) int {
	cmd := root.NewCmdRoot(factory.Factory{
		Stdout: stdout, Stderr: stderr, LookupEnv: os.LookupEnv,
		Version: cmp.Or(build.Version, "dev"), ServerRun: server.Run,
	})
	cmd.SetArgs(args)

	var mode cmdutil.OutputMode

	return cmdutil.Exit(cmd.ExecuteContext(ctx), stderr, mode)
}
