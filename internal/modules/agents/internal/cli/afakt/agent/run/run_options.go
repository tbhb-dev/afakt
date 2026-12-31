// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/platform/cli"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

// flags holds the values of the command's options.
type flags struct {
	harness, llmProfile, image string
	prompt                     once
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

func addFlags(cmd *cobra.Command) *flags {
	given := new(flags)
	given.prompt.option = "--" + promptFlag
	set := cmd.Flags()
	set.StringVar(&given.harness, "harness", "", "Harness to run: claude, codex, or agy")
	set.StringVar(&given.llmProfile, "llm-profile", "",
		"Name of an existing LLM profile, as PROVIDER:NAME")
	set.StringVar(&given.image, "image", "",
		"Digest of the image with the agents, as sha256: and 64 hexadecimal digits")
	set.VarP(&given.prompt, promptFlag, "p", "Send `TEXT` as the prompt")

	return given
}

var (
	errArgument = errors.New("run takes no argument: give the prompt with -p TEXT")
	errHarness  = errors.New("--harness is required: claude, codex, or agy")
	errProfile  = errors.New("--llm-profile is required: PROVIDER:NAME of the harness's " +
		"provider, claude-code, codex, or agy")
	errImage = errors.New("--image is required: the digest of the image with the agents, " +
		"as sha256: and 64 hexadecimal digits")
	errPrompt = errors.New("give the prompt: -p TEXT")

	errHarnessValue = errors.New("--harness takes claude, codex, or agy")
	errProfileValue = errors.New("--llm-profile takes PROVIDER:NAME of the harness's " +
		"provider: claude-code for claude, codex for codex, and agy for agy")
	errImageValue = errors.New("--image takes the image's digest, as sha256: and 64 " +
		"hexadecimal digits, and not a tag or a name")
	errPromptValue = errors.New("takes a prompt in UTF-8 with more than white space and " +
		"without a NUL byte")
)

// missing says which option that every launch needs isn't there.
func (f *flags) missing() error {
	switch {
	case f.harness == "":
		return errHarness
	case f.llmProfile == "":
		return errProfile
	case f.image == "":
		return errImage
	case !f.prompt.given:
		return errPrompt
	}

	return nil
}

// check returns the launch that the options ask for, without its prompt, or says which
// option is wrong and what it accepts.
func (f *flags) check() (agents.Launch, error) {
	var none agents.Launch

	err := f.missing()
	if err != nil {
		return none, err
	}

	launch := agents.Launch{
		LaunchID: "", Harness: f.harness, LLMProfile: f.llmProfile, ImageDigest: f.image,
		Prompt: "stands for the prompt", TimeLimitSeconds: agents.DefaultTimeLimit,
		Workspace: nil, Model: "", Effort: "",
	}

	return launch, f.explain(launch.ValidateRequest())
}

// explain says a refusal of the launch in the words of the options. It never repeats a
// value, which can be a secret that someone pasted.
func (f *flags) explain(err error) error {
	refused, ok := errors.AsType[*agents.FieldError](err)
	if !ok {
		return errors.Join(err)
	}

	if refused.Field == "prompt" {
		return fmt.Errorf("--%s %w", promptFlag, errPromptValue)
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
		"harness": errHarnessValue, "llmProfile": errProfileValue, "imageDigest": errImageValue,
	}
}

// readPrompt puts the prompt, unchanged, into launch.
func (f *flags) readPrompt(command *cobra.Command, launch *agents.Launch) error {
	launch.Prompt = f.prompt.text

	err := f.explain(launch.ValidateRequest())
	if err != nil {
		return cli.FlagErrorFunc(command, err)
	}

	return nil
}

// request is the launch as the API takes it.
func request(launch agents.Launch) wire.AgentLaunchRequest {
	return wire.AgentLaunchRequest{
		Harness: launch.Harness, LlmProfile: launch.LLMProfile, ImageDigest: launch.ImageDigest,
		Prompt: launch.Prompt, Model: nil, Effort: nil,
		HarnessSettings: nil, TimeLimitSeconds: nil, Workspace: nil,
	}
}
