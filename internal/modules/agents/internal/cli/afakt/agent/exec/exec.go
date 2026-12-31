// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package exec queues a run of an agent that nobody steers, and can wait for its
// result. It sends the request that starts the agent once.
package exec

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/internal/platform/errs"
	"go.tbhb.dev/afakt/internal/platform/typeid"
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
	// maxFailures is how many reads in a row can fail before the wait ends. A server
	// that can't read a launch once, or that restarts quickly, doesn't end it.
	maxFailures = 10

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

	err = given.readPrompt(command, &launch)
	if err == nil {
		err = opts.send(command.Context(), run, Request{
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

// flags holds the values of the command's options.
type flags struct {
	harness, llmProfile, image string
	model, effort, repo, ref   string
	prompt, file               once
	timeout                    time.Duration
	wait                       bool
}

// once is a text that a command line can give only one time, so that no prompt
// silently replaces another.
type once struct {
	text  string
	given bool
}

var errTwice = errors.New("give it only one time")

func (o *once) String() string { return o.text }

// Type names the value in the help.
func (*once) Type() string { return "string" }

// Set keeps the first value.
func (o *once) Set(text string) error {
	if o.given {
		return errTwice
	}

	o.text, o.given = text, true

	return nil
}

func addFlags(cmd *cobra.Command) *flags {
	given := new(flags)
	set := cmd.Flags()
	set.StringVar(&given.harness, "harness", "", "Harness to run: claude, codex, or agy")
	set.StringVar(&given.llmProfile, "llm-profile", "",
		"Name of an existing LLM profile, as PROVIDER:NAME")
	set.StringVar(&given.image, "image", "",
		"Digest of the image with the agents, as sha256: and 64 hexadecimal digits")
	set.StringVar(&given.model, "model", "", "Model that the harness uses")
	set.StringVar(&given.effort, "effort", "",
		"How hard the model reasons: low, medium, high, xhigh, or max")
	set.DurationVar(&given.timeout, "timeout", 0,
		"Longest that the run may take, from 1m to 2h (default 30m)")
	set.VarP(&given.prompt, promptFlag, "p", "Send `TEXT` as the prompt")
	set.VarP(&given.file, fileFlag, "f", "Read the prompt from `FILE`, or with - from standard input")
	set.StringVar(&given.repo, "repo", "",
		"Repository to clone into the workspace, as OWNER/NAME on github.com or an https address")
	set.StringVar(&given.ref, "ref", "",
		"Branch, tag, or commit to start at (default the repository's default branch)")
	set.BoolVarP(&given.wait, "wait", "w", false, "Wait for the end, and print the agent's output")

	return given
}

var (
	errArgument = errors.New("exec takes no argument: give the prompt with -p TEXT, " +
		"-f FILE, or -f -")
	errHarness = errors.New("--harness is required: claude, codex, or agy")
	errProfile = errors.New("--llm-profile is required: PROVIDER:NAME of the harness's " +
		"provider, claude-code, codex, or agy")
	errImage = errors.New("--image is required: the digest of the image with the agents, " +
		"as sha256: and 64 hexadecimal digits")
	errPrompts = errors.New("give one prompt: -p TEXT, -f FILE, or -f -")
	errNoRepo  = errors.New("--ref needs --repo")
	errRepo    = errors.New("--repo takes OWNER/NAME on github.com or an https address, " +
		"not a path on a computer")
)

// check returns the launch that the options ask for, without its prompt, or says which
// option is wrong and what it accepts.
func (f *flags) check(command *cobra.Command) (agents.Launch, error) {
	var none agents.Launch

	set := command.Flags()

	switch {
	case f.harness == "":
		return none, errHarness
	case f.llmProfile == "":
		return none, errProfile
	case f.image == "":
		return none, errImage
	case f.prompt.given == f.file.given:
		return none, errPrompts
	case set.Changed("ref") && !set.Changed("repo"):
		return none, errNoRepo
	}

	for _, name := range []string{"model", "effort", "repo", "ref"} {
		if flag := set.Lookup(name); flag.Changed && flag.Value.String() == "" {
			return none, fmt.Errorf("--%s can't be empty", name)
		}
	}

	seconds, err := f.seconds(set.Changed("timeout"))
	if err != nil {
		return none, err
	}

	workspace, err := f.workspace()
	if err != nil {
		return none, err
	}

	launch := agents.Launch{
		LaunchID: "", Harness: f.harness, LLMProfile: f.llmProfile, ImageDigest: f.image,
		Prompt: "stands for the prompt", TimeLimitSeconds: seconds, Workspace: workspace,
		Model: f.model, Effort: f.effort,
	}

	return launch, f.explain(launch.ValidateRequest(), launch)
}

func (f *flags) seconds(given bool) (int, error) {
	if !given {
		return agents.DefaultTimeLimit, nil
	}

	seconds := int(f.timeout / time.Second)
	if f.timeout%time.Second != 0 || seconds < agents.MinTimeLimit || seconds > agents.MaxTimeLimit {
		return 0, errors.New("--timeout takes a time from 1m to 2h in whole seconds, such as 45m")
	}

	return seconds, nil
}

// workspace is the repository that the options name, or nil for an empty folder.
func (f *flags) workspace() (*workloads.JobWorkspace, error) {
	address := f.repo

	switch {
	case address == "":
		return nil, nil
	case ownerName.MatchString(address) && !strings.HasSuffix(address, "/.") &&
		!strings.HasSuffix(address, "/.."):
		address = "https://github.com/" + address
	case !strings.HasPrefix(address, "https://"):
		return nil, errRepo
	}

	return &workloads.JobWorkspace{Git: &workloads.JobGit{
		Repository: address, Ref: f.ref, Branch: "", CreateBranch: false,
	}}, nil
}

// explain says a refusal of the launch in the words of the options. It never repeats a
// value, which can be a secret that someone pasted.
func (f *flags) explain(err error, launch agents.Launch) error {
	promptOption := "--" + promptFlag
	if f.file.given {
		promptOption = "--" + fileFlag
	}

	if errors.Is(err, agents.ErrPromptTooLarge) {
		return tooLarge(promptOption, launch.Harness)
	}

	refused, ok := errors.AsType[*agents.FieldError](err)
	if !ok {
		return errors.Join(err)
	}

	switch refused.Field {
	case "harness":
		return errors.New("--harness takes claude, codex, or agy")
	case "llmProfile":
		return errors.New("--llm-profile takes PROVIDER:NAME of the harness's provider: " +
			"claude-code for claude, codex for codex, and agy for agy")
	case "model":
		return errors.New("--model takes 1 to 64 letters, digits, and . _ : / [ ] -, " +
			"starting with a letter or digit")
	case "effort":
		return errors.New("--effort takes low, medium, high, xhigh, or max")
	case "imageDigest":
		return errors.New("--image takes the image's digest, as sha256: and 64 hexadecimal " +
			"digits, and not a tag or a name")
	case "prompt":
		return errors.New(promptOption + " takes a prompt in UTF-8 with more than white " +
			"space and without a NUL byte")
	case "workspace.git.repository":
		return errors.New("--repo " + refused.Detail)
	case "workspace.git.ref":
		return errors.New("--ref " + refused.Detail)
	default:
		return errors.Join(err)
	}
}

func tooLarge(option, harness string) error {
	const kib = 1 << 10

	limit := agents.PromptLimit(harness)

	return fmt.Errorf("%s takes a prompt of up to %d KiB (%d bytes) for %s",
		option, limit/kib, limit, harness)
}

// readPrompt puts the prompt, unchanged, into launch.
func (f *flags) readPrompt(command *cobra.Command, launch *agents.Launch) error {
	text := f.prompt.text

	if f.file.given {
		var err error

		text, err = readFile(
			command.Context(), f.file.text, command.InOrStdin(), agents.PromptLimit(launch.Harness),
		)
		if err != nil {
			return err
		}
	}

	launch.Prompt = text

	err := f.explain(launch.ValidateRequest(), *launch)
	if err != nil {
		return cli.FlagErrorFunc(command, err)
	}

	return nil
}

// readFile reads the file of a prompt, or stdin for -, up to one byte over limit. A
// read of a terminal or a pipe can't be canceled, so it goes on until the program ends.
func readFile(ctx context.Context, path string, stdin io.Reader, limit int) (string, error) {
	type answer struct {
		data []byte
		err  error
	}

	done := make(chan answer, 1)

	go func() {
		source := stdin

		if path != stdinFile {
			file, err := os.Open(path) //nolint:gosec // The person names the file of the prompt.
			if err != nil {
				done <- answer{nil, err}

				return
			}
			defer func() { _ = file.Close() }()

			source = file
		}

		data, err := io.ReadAll(io.LimitReader(source, int64(limit)+1))
		done <- answer{data, err}
	}()

	select {
	case <-ctx.Done():
		return "", errors.Join(new(cli.CancelError))
	case got := <-done:
		if got.err != nil {
			return "", cli.NewCodeError("prompt-unreadable",
				"Can't read the prompt of --"+fileFlag+": "+cli.Escape(got.err.Error()))
		}

		return string(got.data), nil
	}
}

// request is the launch as the API takes it. Without a time limit of its own, the
// server gives the default one.
func request(launch agents.Launch, timeout bool) wire.AgentLaunchRequest {
	asked := wire.AgentLaunchRequest{
		Harness: launch.Harness, LlmProfile: launch.LLMProfile, ImageDigest: launch.ImageDigest,
		Prompt: launch.Prompt, Model: optional(launch.Model), Effort: optional(launch.Effort),
		HarnessSettings: nil, TimeLimitSeconds: nil, Workspace: nil,
	}

	if timeout {
		asked.TimeLimitSeconds = &launch.TimeLimitSeconds
	}

	if launch.Workspace != nil {
		asked.Workspace = &wire.WorkloadWorkspace{Git: wire.WorkloadWorkspaceGit{
			Repository: launch.Workspace.Git.Repository, Ref: optional(launch.Workspace.Git.Ref),
			Branch: nil, CreateBranch: nil,
		}}
	}

	return asked
}

func optional(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}

// Run starts the launch once, and then prints its ID or waits for its result.
func Run(ctx context.Context, server Server, request Request) error {
	id, err := submit(ctx, server, request)
	if err != nil {
		return err
	}

	streams := request.Streams

	if !request.Wait {
		err = printID(streams, id)
		if err != nil {
			return fmt.Errorf("write the ID of the launch %s: %w", id, err)
		}

		return nil
	}

	// The wait goes on even if nobody can read this.
	_, _ = fmt.Fprintf(streams.ErrOut, "Launch %s was accepted. Waiting for its result.\n", id)

	return wait(ctx, server, request, id)
}

func printID(streams Streams, id string) error {
	if streams.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(streams.Out, map[string]any{
			"schema_version": "v1", "launch": wire.AgentLaunchAccepted{LaunchID: id},
		}))
	}

	_, err := fmt.Fprintln(streams.Out, id)

	return errors.Join(err)
}

// submit sends the request that starts the launch, once, and returns its ID.
func submit(ctx context.Context, server Server, request Request) (string, error) {
	limited, cancel := context.WithTimeout(ctx, submitLimit)
	defer cancel()

	response, err := server.SubmitAgentLaunch(limited, request.Launch)
	if err != nil {
		// An answer that says accepted, and names the launch, needs no body.
		cut, broken := errors.AsType[*sdk.CutAnswerError](err)
		if broken && cut.Status == http.StatusAccepted {
			if id := locatedID(cut.Header); id != "" {
				return id, nil
			}
		}

		return "", submitFailure(ctx, request.Streams.Invocation, err)
	}

	defer func() { _ = response.Body.Close() }()

	id := acceptedID(response)

	switch {
	case response.StatusCode != http.StatusAccepted:
		return "", unsure(ctx, request.Streams.Invocation, id)
	case id == "":
		return "", unsure(ctx, request.Streams.Invocation, "")
	}

	return id, nil
}

// acceptedID is the ID that an answer to a submission names, in its body or else in its
// Location header, or "" without a whole ID in either.
func acceptedID(response *http.Response) string {
	var accepted wire.AgentLaunchAccepted

	// A body that doesn't decode leaves the header.
	_ = json.NewDecoder(response.Body).Decode(&accepted)

	if launchID(accepted.LaunchID) {
		return accepted.LaunchID
	}

	return locatedID(response.Header)
}

// locatedID is the ID of the launch whose result the Location header names, or "".
func locatedID(header http.Header) string {
	rest, prefixed := strings.CutPrefix(header.Get("Location"), location)
	id, suffixed := strings.CutSuffix(rest, resultPath)

	if !prefixed || !suffixed || !launchID(id) {
		return ""
	}

	return id
}

// launchID says whether text is the ID of a launch, so that a server's answer can't
// put other text on a terminal or into a command.
func launchID(text string) bool {
	parsed, err := typeid.Parse(idPrefix, text)

	return err == nil && parsed == text
}

// submitFailure says whether a failed submission started nothing, or whether nobody
// knows. It never sends the request again.
func submitFailure(ctx context.Context, invocation func() string, err error) error {
	refused, answered := errors.AsType[*sdk.Error](err)
	cut, broken := errors.AsType[*sdk.CutAnswerError](err)

	id := ""

	switch {
	case answered:
		id = locatedID(refused.Header)
	case broken:
		id = locatedID(cut.Header)
	}

	switch {
	case errors.Is(err, sdk.ErrUnreachable):
		if ctx.Err() != nil {
			return errors.Join(new(cli.CancelError))
		}

		failure := serverfailure.ServerError(err)

		return serverfailure.Restate(failure,
			"No launch started, because "+cli.Escape(err.Error())+".")
	case id != "":
		return unsure(ctx, invocation, id)
	// The API names a recorded launch in each 503 and 504 that leaves one.
	case answered && (refused.Status < http.StatusInternalServerError ||
		refused.Status == http.StatusServiceUnavailable ||
		refused.Status == http.StatusGatewayTimeout):
		return serverfailure.ServerError(err)
	case answered, errors.Is(err, sdk.ErrUnknownResult):
		return unsure(ctx, invocation, "")
	default:
		return serverfailure.ServerError(err)
	}
}

// unsure is the failure of a submission after which the agent may be running.
func unsure(ctx context.Context, invocation func() string, id string) error {
	code, next := "launch-unconfirmed", invocation()+" agent result "+id
	message := "The agent of the launch " + id + " may be running, or may start later, because " +
		"the server didn't confirm its start. Don't run exec again. Read its result: " + next

	if id == "" {
		code, next = "launch-unknown", invocation()+" workload list"
		message = "Nobody knows whether the launch started, so the agent may be running, and " +
			"the ID of its launch is unknown. Before you run exec again, look for its workload: " +
			next
	}

	if ctx.Err() != nil {
		return &interruptedError{message: message, hint: next}
	}

	return &hintedError{err: cli.NewCodeError(code, message), hint: next}
}

// wait reads the launch until it has ended, and shows it.
func wait(ctx context.Context, server Server, request Request, id string) error {
	pause := request.Pause
	if pause <= 0 {
		pause = defaultPause
	}

	next := request.Streams.Invocation() + " agent result " + id
	ahead := "The agent of the launch " + id + " may still run. Read its result: " + next
	failures := 0

	for {
		limited, cancel := context.WithTimeout(ctx, readLimit)
		launch, ended, err := request.Ops.Read(limited, server, id)

		cancel()

		switch {
		case err == nil && ended:
			return request.Ops.Show(request.Streams, launch)
		case ctx.Err() != nil:
			return &interruptedError{message: "Stopped waiting. " + ahead, hint: next}
		case err == nil:
			failures = 0
		case !retryable(err) || failures+1 >= maxFailures:
			return endedEarly(err, ahead, next)
		default:
			failures++
		}

		select {
		case <-ctx.Done():
			return &interruptedError{message: "Stopped waiting. " + ahead, hint: next}
		case <-time.After(pause):
		}
	}
}

func retryable(err error) bool {
	marked, ok := errors.AsType[interface {
		error
		Retryable() bool
	}](err)

	return ok && marked.Retryable()
}

// endedEarly is a failed wait, which says that the agent may still run.
func endedEarly(err error, ahead, next string) error {
	coded, ok := errors.AsType[*errs.CodeError](err)
	if !ok {
		return &hintedError{
			err: cli.NewCodeError("server-unanswered",
				"The afakt server didn't answer in time. "+ahead),
			hint: next,
		}
	}

	said := strings.TrimSuffix(coded.Message, ".") + ". " + ahead

	return &hintedError{err: serverfailure.Restate(err, said), hint: next}
}

// interruptedError is an interrupt after which the agent may still run.
type interruptedError struct{ message, hint string }

func (e *interruptedError) Error() string { return e.message }

// Unwrap makes the status that of an interrupt.
func (*interruptedError) Unwrap() error { return new(cli.CancelError) }

// Hint is the command that goes on from here.
func (e *interruptedError) Hint() string { return e.hint }

// hintedError is a failure with the command that goes on from it.
type hintedError struct {
	err  error
	hint string
}

func (e *hintedError) Error() string { return e.err.Error() }
func (e *hintedError) Unwrap() error { return e.err }

// Hint is the command that goes on from here.
func (e *hintedError) Hint() string { return e.hint }
