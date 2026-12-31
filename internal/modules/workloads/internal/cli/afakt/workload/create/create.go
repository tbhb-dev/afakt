// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create starts a new workload on the server.
package create

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/models"
	"go.tbhb.dev/afakt/sdk/go/workloads"
)

const (
	// defaultVCPUs and defaultMemory match main's defaults for a workload.
	defaultVCPUs  = 4
	defaultMemory = "6GiB"

	minVCPUs = 1
	maxVCPUs = 1024

	maxImageLen      = 512
	maxMemoryLen     = 14
	maxProfileLen    = 75
	maxSecretNameLen = 63

	mainContainer  = "main"
	githubCredName = "github"

	// createLimit is how long a create may take, in which the server asks a
	// registry about the image.
	createLimit = 40 * time.Second
)

var (
	memoryPattern     = regexp.MustCompile(`^[1-9][0-9]*([KMGT]i)?B$`)
	llmProfilePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*:[a-z][a-z0-9-]{0,62}$`)
	secretNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

	errImage      = errors.New("--image must be an image reference, such as debian:stable")
	errVCPUs      = errors.New("--vcpus must be between 1 and 1024")
	errMemory     = errors.New("--memory must be a size such as 6GiB or 512MiB")
	errLLMProfile = errors.New("--llm-profile must be a Claude Code profile's name, " +
		"or PROVIDER:NAME, such as codex:NAME or agy:NAME")
	errGitHubToken = errors.New("--github-token must be the name of a stored secret " +
		"(lowercase letters, digits, and hyphens, starting with a letter), " +
		"never a token value")
	errSeparator = errors.New("put -- before the command")
)

// Workloads is what the command asks about workloads. The client of the API group
// workloads has it.
type Workloads interface {
	CreateWorkloadWithResponse(
		ctx context.Context, body workloads.CreateWorkloadJSONRequestBody,
		editors ...workloads.RequestEditorFn,
	) (*workloads.CreateWorkloadResponse, error)
}

// Server is what the command asks the server.
type Server interface {
	Workloads
	Profiles
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error) // The server's, once the flags are parsed.
	Process cli.Process
	Output  *cli.OutputFlags
}

// Request is one new workload.
type Request struct {
	Image       string
	VCPUs       int
	Memory      string
	LLMProfile  string
	GitHubToken string // Name of a stored github-token secret, never a value.
	// AllowPrivate lists private targets, each as ADDRESS:PORT.
	AllowPrivate []string
	Command      []string
	// StdinContent is the stored input of the command. Nil gives it none.
	StdinContent *workloads.WorkloadContentRef
	Format       string // Of the output.
	Out          io.Writer
}

// Runner creates a workload and writes its ID.
type Runner func(context.Context, Server, Request) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "create [--image REF] [--vcpus N] [--memory SIZE] [--llm-profile NAME] " +
		"[--github-token SECRET] [--allow-private ADDRESS:PORT]... [-- COMMAND [ARG...]]"
	cmd.Short = "Create a workload"
	cmd.Long = "Create a workload on the server and print its ID. A command after -- is the " +
		"container's own main process, sent as typed with no wrapper.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt workload create --llm-profile work -- claude -p hello\n" +
		"  afakt workload create --image debian:stable --allow-private 10.0.0.5:5432 " +
		"--github-token work -- agent"
	// The separator keeps a mistyped argument from running as a command.
	cmd.Args = cli.WrapArgs(CheckArgs)

	var request Request

	AddFlags(cmd, &request)

	cmd.RunE = func(command *cobra.Command, args []string) error {
		err := CheckFlags(command, request)
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request.Command = append([]string{}, args...)
		request.Format = mode.Format
		request.Out = command.OutOrStdout()

		err = opts.send(command.Context(), run, request)
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

// CheckArgs requires -- before any command arguments so a mistyped word doesn't run as a command.
func CheckArgs(command *cobra.Command, args []string) error {
	if len(args) > 0 && command.ArgsLenAtDash() != 0 {
		return errSeparator
	}

	return nil
}

// AddFlags registers the workload creation flags on cmd.
func AddFlags(cmd *cobra.Command, request *Request) {
	cmd.Flags().StringVar(&request.Image, "image", "",
		"Container image, as Docker names it, or alpine or ubuntu for afakt's base images "+
			"(default alpine's)")
	cmd.Flags().IntVar(&request.VCPUs, "vcpus", defaultVCPUs, "Virtual processors")
	cmd.Flags().StringVar(&request.Memory, "memory", defaultMemory,
		"Memory with its unit, as in 6GiB")
	cmd.Flags().StringVar(&request.LLMProfile, "llm-profile", "",
		"LLM profile for model requests (NAME for Claude Code, codex:NAME, or agy:NAME)")
	cmd.Flags().StringVar(&request.GitHubToken, "github-token", "",
		"Name of a stored github-token secret (never a token value)")
	cmd.Flags().Func("allow-private",
		"Allow TCP connections to a private IPv4 `ADDRESS:PORT` (repeatable)",
		func(value string) error {
			target, err := domain.ParsePrivateTarget(value)
			if err != nil {
				return errors.Join(err)
			}

			request.AllowPrivate = append(request.AllowPrivate, target.String())

			return nil
		})
}

// ProfileRef reads an LLM profile's flag: a bare name is a Claude Code profile.
func ProfileRef(value string) string {
	if strings.Contains(value, ":") {
		return value
	}

	return "claude-code:" + value
}

// CheckFlags validates the workload creation flags on command.
func CheckFlags(command *cobra.Command, request Request) error {
	if command.Flags().Changed("image") && !validImage(request.Image) {
		return errImage
	}

	err := checkResources(request.VCPUs, request.Memory)
	if err != nil {
		return err
	}

	ref := ProfileRef(request.LLMProfile)
	if command.Flags().Changed("llm-profile") &&
		(len(ref) > maxProfileLen || !llmProfilePattern.MatchString(ref)) {
		return errLLMProfile
	}

	if command.Flags().Changed("github-token") &&
		(len(request.GitHubToken) > maxSecretNameLen ||
			!secretNamePattern.MatchString(request.GitHubToken)) {
		// Never repeat the flag value: someone may have pasted a token instead of a name.
		return errGitHubToken
	}

	return nil
}

// validImage says whether an image can be one. The server reads the reference.
func validImage(image string) bool {
	return image != "" && len(image) <= maxImageLen && !strings.ContainsFunc(image, unicode.IsSpace)
}

func checkResources(vcpus int, memory string) error {
	switch {
	case vcpus < minVCPUs || vcpus > maxVCPUs:
		return errVCPUs
	case len(memory) > maxMemoryLen || !memoryPattern.MatchString(memory):
		return errMemory
	default:
		return nil
	}
}

func (opts Options) send(ctx context.Context, run Runner, request Request) error {
	client, err := opts.Client()
	if err != nil {
		return errors.Join(err)
	}

	server, err := workloads.NewClientWithResponses(client.URL(), workloads.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("make the client of workloads: %w", err)
	}

	profiles, err := models.NewClientWithResponses(client.URL(), models.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("make the client of models: %w", err)
	}

	return run(ctx, struct {
		Workloads
		Profiles
	}{server, profiles}, request)
}

// specOf is the spec that request asks for.
func specOf(request Request) workloads.WorkloadSpec {
	command := request.Command
	if command == nil {
		command = []string{}
	}

	spec := workloads.WorkloadSpec{
		Type: workloads.WorkloadSpecTypeJob,
		Resources: workloads.WorkloadResources{
			Vcpus:  request.VCPUs,
			Memory: request.Memory,
		},
		Containers: []workloads.WorkloadContainer{{
			Name:         mainContainer,
			Image:        nil, // The server's default.
			Command:      command,
			StdinContent: request.StdinContent,
		}},
		LlmProfile:   nil,
		Credentials:  nil,
		AllowPrivate: nil,
	}

	if request.LLMProfile != "" {
		spec.LlmProfile = &request.LLMProfile
	}

	if request.Image != "" {
		spec.Containers[0].Image = &request.Image
	}

	if len(request.AllowPrivate) > 0 {
		spec.AllowPrivate = &request.AllowPrivate
	}

	if request.GitHubToken != "" {
		creds := []workloads.WorkloadCredential{{
			Name: githubCredName,
			GithubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
				SecretName: request.GitHubToken,
			},
		}}
		spec.Credentials = &creds
	}

	return spec
}

// Create sends a create request and returns the created workload. With an LLM
// profile that the server can't use, it sends none, and says what to run.
func Create(ctx context.Context, server Server, request Request) (*workloads.Workload, error) {
	if request.LLMProfile != "" {
		request.LLMProfile = ProfileRef(request.LLMProfile)

		err := readyProfile(ctx, server, request.LLMProfile)
		if err != nil {
			return nil, err
		}
	}

	spec := specOf(request)

	ctx, cancel := context.WithTimeout(ctx, createLimit)
	defer cancel()

	response, err := server.CreateWorkloadWithResponse(ctx, spec)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	created := response.JSON201
	if created == nil {
		return nil, serverfailure.AnswerError()
	}

	return created, nil
}

// Run creates the workload and writes its ID.
func Run(ctx context.Context, server Server, request Request) error {
	created, err := Create(ctx, server, request)
	if err != nil {
		return err
	}

	if request.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(request.Out,
			map[string]any{"schema_version": "v1", "workload": created}))
	}

	_, err = fmt.Fprintln(request.Out, cli.Escape(created.Id))

	return errors.Join(err)
}
