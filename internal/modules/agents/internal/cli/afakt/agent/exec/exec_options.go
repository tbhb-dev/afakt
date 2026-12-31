// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package exec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

// flags holds the values of the command's options.
type flags struct {
	harness, llmProfile, image string
	model, effort, repo, ref   string
	prompt, file               once
	timeout                    limit
	wait                       bool
}

// once is a text that a command line can give only one time, so that no prompt
// silently replaces another.
type once struct {
	option string // Its name, as --prompt.
	text   string
	given  bool
}

func (o *once) String() string { return o.text }

// Type names the value in the help.
func (*once) Type() string { return "string" }

// Set keeps the first value. A coded error reaches the person as it is, and a plain
// one would be replaced, because it can repeat the value.
func (o *once) Set(text string) error {
	if o.given {
		return cli.NewCodeError("usage", "give "+o.option+" only one time")
	}

	o.text, o.given = text, true

	return nil
}

// limit is the longest that a run may take, as the command line gives it.
type limit struct{ time time.Duration }

// String shows nothing without a value, so that the help has no default of zero.
func (l *limit) String() string {
	if l.time == 0 {
		return ""
	}

	return l.time.String()
}

// Type names the value in the help.
func (*limit) Type() string { return "duration" }

// Set reads a time, and says what the option takes if text isn't one.
func (l *limit) Set(text string) error {
	read, err := time.ParseDuration(text)
	if err != nil {
		return cli.NewCodeError("usage", errTime.Error())
	}

	l.time = read

	return nil
}

func addFlags(cmd *cobra.Command) *flags {
	given := new(flags)
	given.prompt.option, given.file.option = "--"+promptFlag, "--"+fileFlag
	set := cmd.Flags()
	set.StringVar(&given.harness, "harness", "", "Harness to run: claude, codex, or agy")
	set.StringVar(&given.llmProfile, "llm-profile", "",
		"Name of an existing LLM profile, as PROVIDER:NAME")
	set.StringVar(&given.image, "image", "",
		"Digest of the image with the agents, as sha256: and 64 hexadecimal digits")
	set.StringVar(&given.model, "model", "", "Model that the harness uses")
	set.StringVar(&given.effort, "effort", "",
		"How hard the model reasons: low, medium, high, xhigh, or max")
	set.Var(&given.timeout, "timeout",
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

	seconds := int(f.timeout.time / time.Second)
	if f.timeout.time%time.Second != 0 || seconds < agents.MinTimeLimit ||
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
			file, err := os.Open(filepath.Clean(path))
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
