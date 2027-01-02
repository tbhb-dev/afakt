// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/spf13/cobra"

	identityaf "go.tbhb.dev/afakt/internal/modules/identity/af"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
	"go.tbhb.dev/afakt/internal/platform/program"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

var _ error = (*exec.ExitError)(nil) // errors.AsType matches the pointer.

// signalDelay bounds the wait for the signal that killed Git to reach af.
const signalDelay = time.Second

// outputPrefix starts the variable that selects the output format. The images' af is the
// present af, so its build sets AFAKT_, and this -next program shares no variable with it.
// The switch renames AFAKT_NEXT_ to AFAKT_, which makes this unneeded.
//
//nolint:gochecknoglobals // The build of the images' af sets it with x_defs.
var outputPrefix = serverclient.EnvPrefix

func run(ctx context.Context, process cli.Process) int {
	return runWithRemote(ctx, process, identityaf.Remote(ctx, process.LookupEnv))
}

func runWithRemote(ctx context.Context, process cli.Process, load func() (sdk.Config, error)) int {
	if process.Version == "" {
		process.Version = "dev"
	}

	var output cli.OutputMode

	// First, so that afaktup keeps this version for as long as the program runs.
	err := program.Hold(process.Version)
	if err != nil {
		return cli.Exit(err, process.Stderr, output)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	root, flags, mode := newRoot(process)
	server := serverclient.New(process, root.PersistentFlags())
	server.UseRemote(load)

	defer server.Close()

	err = registerModules(root, process, flags, mode, server)
	if err != nil {
		return cli.Exit(err, process.Stderr, output)
	}

	ran, err := root.ExecuteContextC(ctx)

	// A failed request can be from another version of the server.
	err = server.ExplainVersion(ctx, err)

	if _, usage := errors.AsType[*cli.FlagError](err); usage {
		output = flags.UsageMode(ran, err, process.Args, process.Getenv)
	} else {
		output, _ = mode()
	}

	if err != nil && !cli.Interrupted(err) && interrupted(ctx, err) {
		err = new(cli.CancelError)
	}

	if err != nil && ran.Name() == "check-command" {
		return hookExit(err, process.Stderr, output)
	}

	return cli.Exit(err, process.Stderr, output)
}

// A full pipe on standard error mustn't keep the hook alive after its deadline.
func hookExit(err error, stderr io.Writer, output cli.OutputMode) int {
	const writeLimit = 10 * time.Millisecond

	var diagnostic strings.Builder

	status := cli.Exit(err, &diagnostic, output)
	done := make(chan struct{})

	go func() {
		_, _ = io.WriteString(stderr, diagnostic.String())

		close(done)
	}()

	select {
	case <-done:
	case <-time.After(writeLimit):
	}

	return status
}

func newRoot(
	process cli.Process,
) (*cobra.Command, *cli.OutputFlags, func() (cli.OutputMode, error)) {
	root := new(cobra.Command)
	// Keep the af command path in help and diagnostics during the port.
	root.Use = "af"
	root.Short = "Use afakt as an agent"
	root.Args = cli.WrapArgs(cobra.NoArgs)
	root.RunE = func(c *cobra.Command, _ []string) error { return c.Help() }
	root.SilenceErrors, root.SilenceUsage = true, true
	root.Version = process.Version
	root.SetVersionTemplate("{{.Version}}\n")
	root.SetIn(process.Stdin)
	root.SetOut(process.Stdout)
	root.SetErr(process.Stderr)
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	root.CompletionOptions.DisableDefaultCmd = true

	help := new(cobra.Command)
	help.Hidden = true
	root.SetHelpCommand(help)

	flags := cli.RegisterOutputFlags(root, outputPrefix)
	serverclient.AddFlags(root.PersistentFlags())

	mode := sync.OnceValues(func() (cli.OutputMode, error) {
		return flags.Mode(process.Getenv, false)
	})

	root.AddCommand(cli.NewCmdVersion(root.Name(), process, mode))
	root.SetArgs(append([]string{}, process.Args...))

	return root, flags, mode
}

// Ctrl+C also reaches Git, which can end before the signal cancels the context.
func interrupted(ctx context.Context, err error) bool {
	child, ok := errors.AsType[*exec.ExitError](err)
	if ok && child.ExitCode() == -1 {
		select {
		case <-ctx.Done():
		case <-time.After(signalDelay):
		}
	}

	return ctx.Err() != nil
}
