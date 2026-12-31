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
	"github.com/spf13/pflag"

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
	set.VarP(
		&given.file,
		fileFlag,
		"f",
		"Read the prompt from `FILE`, or with - from standard input",
	)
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
	errEmpty = errors.New("can't be empty")
	errTime  = errors.New("--timeout takes a time from 1m to 2h in whole seconds, such as 45m")

	errHarnessValue = errors.New("--harness takes claude, codex, or agy")
	errProfileValue = errors.New("--llm-profile takes PROVIDER:NAME of the harness's " +
		"provider: claude-code for claude, codex for codex, and agy for agy")
	errModelValue = errors.New("--model takes 1 to 64 letters, digits, and . _ : / [ ] -, " +
		"starting with a letter or digit")
	errEffortValue = errors.New("--effort takes low, medium, high, xhigh, or max")
	errImageValue  = errors.New("--image takes the image's digest, as sha256: and 64 " +
		"hexadecimal digits, and not a tag or a name")
	errPromptValue = errors.New("takes a prompt in UTF-8 with more than white space and " +
		"without a NUL byte")
	errPromptSize = errors.New("takes a prompt of up to")
	errRepoValue  = errors.New("--repo")
	errRefValue   = errors.New("--ref")
)

// missing says which option that every launch needs isn't there.
func (f *flags) missing(set *pflag.FlagSet) error {
	switch {
	case f.harness == "":
		return errHarness
	case f.llmProfile == "":
		return errProfile
	case f.image == "":
		return errImage
	case f.prompt.given == f.file.given:
		return errPrompts
	case set.Changed("ref") && !set.Changed("repo"):
		return errNoRepo
	}

	// An empty value would read as an option that's left out.
	for _, name := range []string{"model", "effort", "repo", "ref"} {
		if flag := set.Lookup(name); flag.Changed && flag.Value.String() == "" {
			return fmt.Errorf("--%s %w", name, errEmpty)
		}
	}

	return nil
}

// check returns the launch that the options ask for, without its prompt, or says which
// option is wrong and what it accepts.
func (f *flags) check(command *cobra.Command) (agents.Launch, error) {
	var none agents.Launch

	set := command.Flags()

	err := f.missing(set)
	if err != nil {
		return none, err
	}

	seconds, err := f.seconds(set.Changed("timeout"))
	if err != nil {
		return none, err
	}

	launch := agents.Launch{
		LaunchID: "", Harness: f.harness, LLMProfile: f.llmProfile, ImageDigest: f.image,
		Prompt: "stands for the prompt", TimeLimitSeconds: seconds, Workspace: nil,
		Model: f.model, Effort: f.effort,
	}

	err = f.addRepository(&launch)
	if err != nil {
		return none, err
	}

	return launch, f.explain(launch.ValidateRequest(), launch)
}

func (f *flags) seconds(given bool) (int, error) {
	if !given {
		return agents.DefaultTimeLimit, nil
	}

	seconds := int(f.timeout / time.Second)
	if f.timeout%time.Second != 0 || seconds < agents.MinTimeLimit ||
		seconds > agents.MaxTimeLimit {
		return 0, errTime
	}

	return seconds, nil
}

// addRepository gives the launch the repository that the options name. Without one, the
// launch keeps its empty folder.
func (f *flags) addRepository(launch *agents.Launch) error {
	address := f.repo

	switch {
	case address == "":
		return nil
	case ownerName.MatchString(address) && !strings.HasSuffix(address, "/.") &&
		!strings.HasSuffix(address, "/.."):
		address = "https://github.com/" + address
	case !strings.HasPrefix(address, "https://"):
		return errRepo
	}

	launch.Workspace = &workloads.JobWorkspace{Git: &workloads.JobGit{
		Repository: address, Ref: f.ref, Branch: "", CreateBranch: false,
	}}

	return nil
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
	case "prompt":
		return fmt.Errorf("%s %w", promptOption, errPromptValue)
	case "workspace.git.repository":
		return fmt.Errorf("%w %s", errRepoValue, refused.Detail)
	case "workspace.git.ref":
		return fmt.Errorf("%w %s", errRefValue, refused.Detail)
	}

	if said, found := optionRefusals()[refused.Field]; found {
		return said
	}

	return errors.Join(err)
}

// optionRefusals is what the command says about each field of a launch that one option
// sets.
func optionRefusals() map[string]error {
	return map[string]error{
		"harness": errHarnessValue, "llmProfile": errProfileValue, "model": errModelValue,
		"effort": errEffortValue, "imageDigest": errImageValue,
	}
}

func tooLarge(option, harness string) error {
	const kib = 1 << 10

	limit := agents.PromptLimit(harness)

	return fmt.Errorf("%s %w %d KiB (%d bytes) for %s",
		option, errPromptSize, limit/kib, limit, harness)
}

// readPrompt puts the prompt, unchanged, into launch.
func (f *flags) readPrompt(
	ctx context.Context, command *cobra.Command, launch *agents.Launch,
) error {
	text := f.prompt.text

	if f.file.given {
		var err error

		text, err = readFile(
			ctx, f.file.text, command.InOrStdin(), agents.PromptLimit(launch.Harness),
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

// submit sends the request that starts the launch, once, and returns its ID.
func submit(ctx context.Context, server Server, request Request) (string, error) {
	limited, cancel := context.WithTimeout(ctx, submitLimit)
	defer cancel()

	response, err := server.SubmitAgentLaunch(limited, request.Launch)
	if err != nil {
		if launch := cutAcceptance(err); launch != "" {
			return launch, nil
		}

		return "", submitFailure(ctx, request.Streams.Invocation, err)
	}

	defer func() { _ = response.Body.Close() }()

	launch := acceptedID(response)

	if response.StatusCode != http.StatusAccepted || launch == "" {
		return "", unsure(ctx, request.Streams.Invocation, launch)
	}

	return launch, nil
}

// cutAcceptance is the launch of an answer that says accepted and names it, whose body
// broke off, or "".
func cutAcceptance(err error) string {
	cut, broken := errors.AsType[*sdk.CutAnswerError](err)
	if !broken || cut.Status != http.StatusAccepted {
		return ""
	}

	return locatedID(cut.Header)
}

// acceptedID is the ID that an answer to a submission names, in its body or else in its
// Location header, or "" without a whole ID in either.
func acceptedID(response *http.Response) string {
	var accepted wire.AgentLaunchAccepted

	// A body that doesn't decode leaves the header.
	_ = json.NewDecoder(response.Body).Decode(&accepted)

	if isLaunchID(accepted.LaunchID) {
		return accepted.LaunchID
	}

	return locatedID(response.Header)
}

// locatedID is the ID of the launch whose result the Location header names, or "".
func locatedID(header http.Header) string {
	rest, prefixed := strings.CutPrefix(header.Get("Location"), location)
	launch, suffixed := strings.CutSuffix(rest, resultPath)

	if !prefixed || !suffixed || !isLaunchID(launch) {
		return ""
	}

	return launch
}

// isLaunchID says whether text is the ID of a launch, so that a server's answer can't
// put other text on a terminal or into a command.
func isLaunchID(text string) bool {
	parsed, err := typeid.Parse(idPrefix, text)

	return err == nil && parsed == text
}

// namedIn is the launch that a failed submission's Location header names, or "".
func namedIn(err error) string {
	if refused, answered := errors.AsType[*sdk.Error](err); answered {
		return locatedID(refused.Header)
	}

	if cut, broken := errors.AsType[*sdk.CutAnswerError](err); broken {
		return locatedID(cut.Header)
	}

	return ""
}

// submitFailure says whether a failed submission started nothing, or whether nobody
// knows. It never sends the request again.
func submitFailure(ctx context.Context, invocation func() string, err error) error {
	if errors.Is(err, sdk.ErrUnreachable) {
		return notSent(ctx, err)
	}

	if launch := namedIn(err); launch != "" {
		return unsure(ctx, invocation, launch)
	}

	refused, answered := errors.AsType[*sdk.Error](err)

	switch {
	case answered && refusedForSure(refused.Status):
		return serverfailure.ServerError(err)
	case answered, errors.Is(err, sdk.ErrUnknownResult):
		return unsure(ctx, invocation, "")
	default:
		return serverfailure.ServerError(err)
	}
}

// refusedForSure says whether an answer with status, and without a launch in its
// Location header, started nothing. The API names a recorded launch in each 503 and 504
// that leaves one.
func refusedForSure(status int) bool {
	return status < http.StatusInternalServerError ||
		status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

// notSent is the failure of a submission that never left.
func notSent(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return errors.Join(new(cli.CancelError))
	}

	return serverfailure.Restate(serverfailure.ServerError(err),
		"No launch started, because "+cli.Escape(err.Error())+".")
}

// unsure is the failure of a submission after which the agent may be running.
func unsure(ctx context.Context, invocation func() string, launch string) error {
	code, next := "launch-unconfirmed", invocation()+" agent result "+launch
	message := "The agent of the launch " + launch + " may be running, or may start later, " +
		"because the server didn't confirm its start. Don't run exec again. Read its result: " +
		next

	if launch == "" {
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

// watcher waits for the end of one launch.
type watcher struct {
	launch      string
	ahead, next string // What a failed wait says, and the command in it.
	// failures counts the reads in a row that failed, the first of them at since.
	failures int
	since    time.Time
}

// wait reads the launch until it has ended, and shows it. It tries a failed read again,
// within a limit on the reads in a row and on their time.
func wait(ctx context.Context, server Server, request Request, launch string) error {
	pause := request.Pause
	if pause <= 0 {
		pause = defaultPause
	}

	next := request.Streams.Invocation() + " agent result " + launch
	watch := &watcher{
		launch: launch, next: next, failures: 0, since: time.Time{},
		ahead: "The agent of the launch " + launch + " may still run. Read its result: " + next,
	}

	for {
		limited, cancel := context.WithTimeout(ctx, readLimit)
		result, ended, err := request.Ops.Read(limited, server, launch)

		cancel()

		if err == nil && ended {
			return request.Ops.Show(request.Streams, result)
		}

		if ctx.Err() != nil {
			return watch.stopped()
		}

		err = watch.judge(err, time.Now())
		if err != nil {
			return err
		}

		if !sleep(ctx, pause) {
			return watch.stopped()
		}
	}
}

func (w *watcher) stopped() error {
	return &interruptedError{message: "Stopped waiting. " + w.ahead, hint: w.next}
}

// judge returns the end of the wait after a read that failed with err at now, or nil if
// the wait goes on.
func (w *watcher) judge(err error, now time.Time) error {
	if err == nil {
		w.failures = 0

		return nil
	}

	if w.failures == 0 {
		w.since = now
	}

	w.failures++

	if retryable(err) && w.failures < maxFailures && now.Sub(w.since) < maxOutage {
		return nil
	}

	return endedEarly(err, w.ahead, w.next)
}

// sleep waits for pause, and says whether ctx is still good then.
func sleep(ctx context.Context, pause time.Duration) bool {
	timer := time.NewTimer(pause)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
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
