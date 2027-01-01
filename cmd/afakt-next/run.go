// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"errors"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverclient"
	"go.tbhb.dev/afakt/internal/platform/cli/service"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
	"go.tbhb.dev/afakt/internal/platform/program"
)

// run builds the command tree, runs the command line of p, and returns the exit status.
func run(ctx context.Context, process cli.Process) int {
	var mode cli.OutputMode

	// First, so that afaktup keeps this version for as long as the program runs.
	err := program.Hold(process.Version)
	if err != nil {
		return cli.Exit(err, process.Stderr, mode)
	}

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	// It leaves the terminal alone until a command asks a question.
	session := cliprompt.New(process.Stdin, process.Stderr,
		func() { cancel(new(cli.CancelError)) })
	defer session.Close() // The last step, because it shows what someone pastes after it.

	root, output := newRoot(process)
	server := serverclient.New(process, root.PersistentFlags())

	err = build(root, shared{
		client:             server.Client,
		invocation:         server.Invocation,
		workloadInvocation: func() string { return server.SiblingInvocation("af-next") },
		serverFlags:        serverFlags(root.PersistentFlags()),
		process:            process,
		output:             output,
		prompter:           session,
	})
	if err != nil {
		return cli.Exit(err, process.Stderr, mode)
	}

	// Cobra answers these requests itself and can write to os.Stderr.
	ran := root

	err = service.RefuseCompletion(root, process.Args)
	if err == nil {
		ran, err = root.ExecuteContextC(ctx)
	}

	// A failed request can be from another version of the server.
	err = server.ExplainVersion(ctx, err)

	// A command that ran has its own format in the error. This is for the errors before that.
	if _, usage := errors.AsType[*cli.FlagError](err); usage {
		mode = output.UsageMode(ran, err, process.Args, process.Getenv)
	}

	return cli.Exit(err, process.Stderr, mode)
}

// newRoot returns the root command with its global flags, which every command inherits.
func newRoot(process cli.Process) (*cobra.Command, *cli.OutputFlags) {
	root := new(cobra.Command)
	root.Use, root.Short = "afakt", "Run agents in workloads"
	root.Args = cli.WrapArgs(cobra.NoArgs)
	root.SilenceErrors, root.SilenceUsage = true, true
	root.SetArgs(append([]string{}, process.Args...))
	root.SetIn(process.Stdin)
	root.SetOut(process.Stdout)
	root.SetErr(process.Stderr)
	root.SetFlagErrorFunc(cli.FlagErrorFunc)
	root.CompletionOptions.DisableDefaultCmd = true

	help := new(cobra.Command)
	help.Hidden = true
	root.SetHelpCommand(help)

	output := cli.RegisterOutputFlags(root, serverclient.EnvPrefix)
	serverclient.AddFlags(root.PersistentFlags())

	version := cli.NewCmdVersion("afakt", process, func() (cli.OutputMode, error) {
		// The version is for a report about a fault, so only a flag changes what it
		// prints, and never the environment.
		return output.Mode(func(string) string { return "" }, false)
	})
	root.AddCommand(version)
	root.AddCommand(cli.NewCmdConfig(process, output))

	showVersion := root.Flags().Bool("version", false, "Print the afakt version")
	root.RunE = func(command *cobra.Command, args []string) error {
		if *showVersion {
			return version.RunE(command, args)
		}

		return command.Help()
	}

	return root, output
}
