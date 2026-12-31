// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package leave makes the worker on this computer forget its server.
package leave

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
)

const keeps = "Workloads that run there keep running until they end."

// Worker is what the command asks the worker on this computer.
type Worker interface {
	// Server returns the server that the worker has, and false without one.
	Server(ctx context.Context) (workloads.WorkerServer, bool, error)
	// Leave forgets the server, and with newKey the lasting key.
	Leave(ctx context.Context, newKey bool) error
}

// Options is what the command gets from its program.
type Options struct {
	// Connect finds the worker of dataDir, or of the environment if it's empty.
	Connect func(dataDir string) (Worker, error)
	// Ask shows text at the person's terminal and asks the question there.
	Ask            func(ctx context.Context, mode cli.OutputMode, text, question string) (bool, error)
	FolderVariable string
	// Process and Output say in which format an error is written, and whether to ask.
	Process cli.Process
	Output  *cli.OutputFlags
}

// Request is one request to leave the server.
type Request struct {
	NewKey  bool
	Yes     bool
	DataDir string
	Mode    cli.OutputMode
	Out     io.Writer
}

// Runner leaves the server.
type Runner func(context.Context, Options, Request) error

// NewCmdLeave constructs the leave command.
func NewCmdLeave(opts Options, run Runner) *cobra.Command {
	var request Request

	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "leave", "Make this computer's worker forget its server"
	cmd.Long = "Make the worker that runs on this computer forget its server. " + keeps +
		" The server still lists the worker until somebody removes it there.\n\n" +
		"The worker keeps its lasting key, so a later join to the same server gives the " +
		"same worker. --new-key makes it forget the key too.\n\n" +
		"The command asks first. Without a terminal, it does nothing unless --yes says so.\n\n" +
		"Exit status: 0 on success or help, 1 on failure or without a yes, 2 on an interrupt."
	cmd.Example = "  afakt worker leave\n  afakt worker leave --new-key"
	cmd.Args = cli.WrapArgs(cobra.NoArgs)

	flags := cmd.Flags()
	flags.BoolVar(&request.NewKey, "new-key", false, "Forget the worker's lasting key too")
	flags.BoolVar(&request.Yes, "yes", false, "Leave without asking")
	flags.StringVar(&request.DataDir, "data-dir", "",
		"Absolute folder of the running worker ("+opts.FolderVariable+")")

	cmd.RunE = func(command *cobra.Command, _ []string) error {
		// Before anything is sent, so that wrong output flags stop the command. As for a
		// terminal, so that only a format that somebody asked for isn't human: the
		// question also comes while standard output goes to a file.
		mode, err := opts.Output.Mode(opts.Process.Getenv, true)
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request.Mode, request.Out = mode, command.OutOrStdout()

		err = run(command.Context(), opts, request)
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode}
		}

		return nil
	}

	return cmd
}

// Run asks the worker which server it has, and makes it forget that one after a yes.
func Run(ctx context.Context, opts Options, request Request) error {
	worker, err := opts.Connect(request.DataDir)
	if err != nil {
		return errors.Join(err)
	}

	server, joined, err := worker.Server(ctx)
	if err != nil {
		return failed(err)
	}

	if !joined && !request.NewKey {
		_, err = fmt.Fprintln(request.Out, "The worker has no server.")

		return errors.Join(err)
	}

	if !request.Yes {
		err = agree(ctx, opts, request, server, joined)
		if err != nil {
			return err
		}
	}

	err = worker.Leave(ctx, request.NewKey)
	if err != nil {
		return failed(err)
	}

	done := "The worker has no server."
	if joined {
		done = "The worker left " + cli.EscapeASCII(server.TrustDomain) + ". " + keeps
	}

	if request.NewKey {
		done += " It forgot its lasting key."
	}

	_, err = fmt.Fprintln(request.Out, done)

	return errors.Join(err)
}

// agree returns nil once the person has said yes to what the worker forgets.
func agree(
	ctx context.Context, opts Options, request Request, server workloads.WorkerServer,
	joined bool,
) error {
	text, question := "The worker has no server.\n", "Forget its lasting key?"
	if joined {
		text = fmt.Sprintf("Server:        %s\nTrust domain:  %s\n\nThe worker forgets this "+
			"server. %s\n", cli.EscapeASCII(server.Address),
			cli.EscapeASCII(server.TrustDomain), keeps)
		question = "Leave it?"
	}

	if request.NewKey {
		text += "It forgets its lasting key too, so that a later join makes another worker.\n"
	}

	yes, err := opts.Ask(ctx, request.Mode, text, question)

	switch {
	case errors.Is(err, cliprompt.ErrInteractiveRequired):
		return cli.NewCodeError("interactive-required", "No person can answer at a terminal "+
			"here, so nothing changed. Run the command at a terminal, or pass --yes.")
	case err != nil:
		return errors.Join(err)
	case !yes:
		return cli.NewCodeError("not-confirmed", "Without a yes, nothing changed.")
	}

	return nil
}

func failed(err error) error {
	if missing, ok := errors.AsType[*workloads.NoWorkerError](err); ok {
		return cli.NewCodeError("no-worker", "No worker runs with the folder "+
			missing.Folder+". Start it with afakt worker start, and run this command again.")
	}

	return errors.Join(err)
}
