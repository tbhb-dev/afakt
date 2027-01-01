// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package run queues a run of an agent that nobody steers. It sends the request that
// starts the agent once.
package run

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/signal"
	"regexp"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

const (
	// submitLimit is the deadline of the request that starts a launch. The API gives the
	// server up to 50 seconds for its work and 55 for the whole answer.
	submitLimit = 65 * time.Second

	idPrefix   = "agent_launch"
	location   = "/api/v1/agent-launches/"
	resultPath = "/result"
	stdinFile  = "-"

	promptFlag = "prompt"
	fileFlag   = "prompt-file"
)

// ownerName is a repository as GitHub names it, OWNER/NAME.
var ownerName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9._-]+$`)

// Server is what the command asks the server. The client of the API group agents has it.
type Server interface {
	SubmitAgentLaunch(
		ctx context.Context, body wire.SubmitAgentLaunchJSONRequestBody,
		editors ...wire.RequestEditorFn,
	) (*http.Response, error)
}

// Streams is where and how the command writes.
type Streams struct {
	Format      string // Of the output.
	Out, ErrOut io.Writer
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
	// WorkloadInvocation is the start of an af command line that reaches the same server.
	WorkloadInvocation func() string
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error) // The server's, once the flags are parsed.
	Process cli.Process
	Output  *cli.OutputFlags
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
	// WorkloadInvocation is the start of an af command line that reaches the same server.
	WorkloadInvocation func() string
}

// Request is one new launch.
type Request struct {
	Launch  wire.AgentLaunchRequest
	Streams Streams
}

// Runner starts a launch.
type Runner func(context.Context, Server, Request) error

// NewCmdRun constructs the run command.
func NewCmdRun(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "run --harness NAME --llm-profile PROVIDER:NAME --image DIGEST " +
		"(-p TEXT | -f FILE)"
	cmd.Short = "Run an agent that nobody steers"
	cmd.Long = "Queue one run of a coding agent in a new workload, and print the ID of its " +
		"launch. The agent goes on when this command ends.\n\n" +
		"The prompt goes unchanged, from --prompt, from a file with --prompt-file, or from " +
		"standard input with -f -. With --repo, the agent starts in a clone of the repository, " +
		"and without it in an empty folder.\n\n" +
		"The command never sends the request twice. If nobody knows whether the launch " +
		"started, it says so.\n\n" +
		"Exit status: 0 if the server accepted the launch, and on help. 1 on any failure. 2 on " +
		"an interrupt."
	cmd.Example = "  afakt agent run --harness claude --llm-profile claude-code:primary " +
		"--image sha256:DIGEST --repo OWNER/NAME -p 'Review the last commit.'"
	// The argument isn't repeated, because it can be a prompt or a secret.
	cmd.Args = cli.WrapArgs(func(_ *cobra.Command, args []string) error {
		if len(args) > 0 {
			return errArgument
		}

		return nil
	})

	given := addFlags(cmd)

	cmd.RunE = func(command *cobra.Command, _ []string) error {
		return opts.execute(command, given, run)
	}

	return cmd
}

func (opts Options) execute(command *cobra.Command, given *flags, run Runner) error {
	// A write to a closed pipe then fails, so that the command can still say the ID of
	// the launch on standard error.
	signal.Ignore(syscall.SIGPIPE)

	launch, err := given.check(command)
	if err != nil {
		return cli.FlagErrorFunc(command, err)
	}

	mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
	if err != nil {
		return cli.FlagErrorFunc(command, err)
	}

	ctx := command.Context()

	err = given.readPrompt(ctx, command, &launch)
	if err == nil {
		err = opts.send(ctx, run, Request{
			Launch: request(launch, command.Flags().Changed("timeout")),
			Streams: Streams{
				Format: mode.Format, Out: command.OutOrStdout(), ErrOut: command.ErrOrStderr(),
				Invocation: opts.Invocation, WorkloadInvocation: opts.WorkloadInvocation,
			},
		})
	}

	if err != nil {
		return &cli.ModeError{Err: err, Mode: mode.OutputMode}
	}

	return nil
}

func (opts Options) send(ctx context.Context, run Runner, request Request) error {
	client, err := opts.Client()
	if err != nil {
		return errors.Join(err)
	}

	server, err := wire.NewClientWithResponses(client.URL(), wire.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("make the client of agents: %w", err)
	}

	return run(ctx, server, request)
}

// Run starts the launch once, and then prints its ID.
func Run(ctx context.Context, server Server, request Request) error {
	launch, err := submit(ctx, server, request)
	if err != nil {
		return err
	}

	err = printID(request.Streams, launch)
	if err != nil {
		return fmt.Errorf("write the ID of the launch %s: %w", launch, err)
	}

	return nil
}

func printID(streams Streams, launch string) error {
	if streams.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(streams.Out, map[string]any{
			"schema_version": "v1", "launch": wire.AgentLaunchAccepted{LaunchID: launch},
		}))
	}

	_, err := fmt.Fprintln(streams.Out, launch)

	return errors.Join(err)
}
