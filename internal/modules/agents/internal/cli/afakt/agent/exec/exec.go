// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package exec queues a run of an agent that nobody steers, and can wait for its
// result. It sends the request that starts the agent once.
package exec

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
	// readLimit is the deadline of one read of a result, which the server holds for up
	// to 2 seconds.
	readLimit = 15 * time.Second
	// defaultPause is the wait between two reads of a launch that still runs.
	defaultPause = 500 * time.Millisecond
	// maxFailures and maxOutage are how many reads in a row can fail, and for how long,
	// before the wait ends. A server that can't read a launch once, or that restarts
	// quickly, doesn't end it.
	maxFailures = 10
	maxOutage   = time.Minute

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
	GetAgentLaunchResultWithResponse(
		ctx context.Context, id string, editors ...wire.RequestEditorFn,
	) (*wire.GetAgentLaunchResultResponse, error)
}

// Operations is what --wait takes from agent result, which the parent command wires
// in, because a command imports only the folders below its own.
type Operations struct {
	// Read asks the server once about a launch. ended is false while the launch runs.
	// An error that another try can get past has a method Retryable.
	Read func(context.Context, Server, string) (result wire.AgentLaunchResult, ended bool, err error)
	// Show prints a launch that has ended, and fails unless it succeeded.
	Show func(Streams, wire.AgentLaunchResult) error
}

// Streams is where and how the command writes.
type Streams struct {
	Format      string // Of the output.
	Out, ErrOut io.Writer
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error) // The server's, once the flags are parsed.
	Process cli.Process
	Output  *cli.OutputFlags
	// Invocation is the start of a command line that reaches the same server.
	Invocation func() string
	Ops        Operations
}

// Request is one new launch.
type Request struct {
	Launch  wire.AgentLaunchRequest
	Wait    bool
	Streams Streams
	Ops     Operations
	// Pause is the wait between two reads, or 0 for the default.
	Pause time.Duration
}

// Runner starts a launch.
type Runner func(context.Context, Server, Request) error

// NewCmdExec constructs the exec command.
func NewCmdExec(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "exec --harness NAME --llm-profile PROVIDER:NAME --image DIGEST " +
		"(-p TEXT | -f FILE) [--wait]"
	cmd.Short = "Run an agent that nobody steers"
	cmd.Long = "Queue one run of a coding agent in a new workload, and print the ID of its " +
		"launch. The agent goes on when this command ends.\n\n" +
		"The prompt goes unchanged, from --prompt, from a file with --prompt-file, or from " +
		"standard input with -f -. With --repo, the agent starts in a clone of the repository, " +
		"and without it in an empty folder.\n\n" +
		"With --wait, the ID goes to standard error first. When the launch ends, the agent's " +
		"standard output goes to standard output, and its standard error to standard error. " +
		"A terminal shows control characters, control sequences and characters that turn the " +
		"direction of text as text, other than line breaks, tabs and colors. A file or a pipe " +
		"gets the bytes as they are. An interrupt ends only the wait.\n\n" +
		"The command never sends the request twice. If nobody knows whether the launch " +
		"started, it says so.\n\n" +
		"Exit status: 0 if the server accepted the launch, or with --wait only if the agent " +
		"succeeded, and on help. 1 on any failure and on any other outcome. 2 on an interrupt."
	cmd.Example = "  afakt agent exec --harness claude --llm-profile claude-code:primary " +
		"--image sha256:DIGEST --repo OWNER/NAME -p 'Review the last commit.' --wait"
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
			Wait:   given.wait,
			Streams: Streams{
				Format: mode.Format, Out: command.OutOrStdout(), ErrOut: command.ErrOrStderr(),
				Invocation: opts.Invocation,
			},
			Ops:   opts.Ops,
			Pause: 0,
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

// Run starts the launch once, and then prints its ID or waits for its result.
func Run(ctx context.Context, server Server, request Request) error {
	launch, err := submit(ctx, server, request)
	if err != nil {
		return err
	}

	streams := request.Streams

	if !request.Wait {
		err = printID(streams, launch)
		if err != nil {
			return fmt.Errorf("write the ID of the launch %s: %w", launch, err)
		}

		return nil
	}

	// The wait goes on even if nobody can read this.
	_, _ = fmt.Fprintf(streams.ErrOut, "Launch %s was accepted. Waiting for its result.\n", launch)

	return wait(ctx, server, request, launch)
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
