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

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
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
	// gh doesn't start without a token, so the main container gets a placeholder here.
	githubTokenEnv = "GH_TOKEN"
)

var (
	imagePattern      = regexp.MustCompile(`^[^@\s]+@sha256:[0-9a-f]{64}$`)
	memoryPattern     = regexp.MustCompile(`^[1-9][0-9]*([KMGT]i)?B$`)
	llmProfilePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*:[a-z][a-z0-9-]{0,62}$`)
	secretNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

	errImageRequired = errors.New("--image is required")
	errImageDigest   = errors.New("--image must include a @sha256:<64 hex digits> digest")
	errVCPUs         = errors.New("--vcpus must be between 1 and 1024")
	errMemory        = errors.New("--memory must be a size such as 6GiB or 512MiB")
	errLLMProfile    = errors.New("--llm-profile must be PROVIDER:NAME")
	errGitHubToken   = errors.New("--github-token must be the name of a stored secret " +
		"(lowercase letters, digits, and hyphens, starting with a letter), " +
		"never a token value")
	errSeparator = errors.New("put -- before the command")
)

// Server is what the command asks the server. The client of the API group workloads has it.
type Server interface {
	CreateWorkloadWithResponse(
		ctx context.Context, body workloads.CreateWorkloadJSONRequestBody,
		editors ...workloads.RequestEditorFn,
	) (*workloads.CreateWorkloadResponse, error)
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
	Disks       []string // As NAME=SIZE, such as workspace=64GiB.
	LLMProfile  string
	GitHubToken string // Name of a stored github-token secret, never a value.
	Command     []string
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
	cmd.Use = "create --image REF [--vcpus N] [--memory SIZE] [--disk NAME=SIZE]... " +
		"[--llm-profile PROVIDER:NAME] [--github-token SECRET] [-- COMMAND [ARG...]]"
	cmd.Short = "Create a workload"
	cmd.Long = "Create a workload on the server and print its ID. A command after -- is the " +
		"container's own main process, sent as typed with no wrapper.\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt workload create --image example.test/agent@sha256:0123... -- echo hello\n" +
		"  afakt workload create --image example.test/agent@sha256:0123... " +
		"--llm-profile claude-code:primary --github-token work -- agent"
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
		"Container image reference with its @sha256 digest")
	cmd.Flags().IntVar(&request.VCPUs, "vcpus", defaultVCPUs, "Virtual processors")
	cmd.Flags().StringVar(&request.Memory, "memory", defaultMemory,
		"Memory with its unit, as in 6GiB")
	cmd.Flags().StringArrayVar(&request.Disks, "disk", nil,
		"Set a disk size (workspace or scratch, NAME=SIZE)")
	cmd.Flags().StringVar(&request.LLMProfile, "llm-profile", "",
		"Name of an existing LLM profile, as PROVIDER:NAME")
	cmd.Flags().StringVar(&request.GitHubToken, "github-token", "",
		"Name of a stored github-token secret (never a token value)")
}

// CheckFlags validates the workload creation flags on command.
func CheckFlags(command *cobra.Command, request Request) error {
	image := strings.TrimSpace(request.Image)

	err := checkImage(image)
	if err != nil {
		return err
	}

	err = checkResources(request.VCPUs, request.Memory)
	if err != nil {
		return err
	}

	_, err = domain.ParseDisks(request.Disks)
	if err != nil {
		return errors.Join(err)
	}

	if command.Flags().Changed("llm-profile") &&
		(len(request.LLMProfile) > maxProfileLen ||
			!llmProfilePattern.MatchString(request.LLMProfile)) {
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

func checkImage(image string) error {
	switch {
	case image == "":
		return errImageRequired
	case len(image) > maxImageLen || !imagePattern.MatchString(image):
		return errImageDigest
	default:
		return nil
	}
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

	return run(ctx, server, request)
}

// Create sends a create request and returns the created workload.
func Create(ctx context.Context, server Server, request Request) (*workloads.Workload, error) {
	command := request.Command
	if command == nil {
		command = []string{}
	}

	disks, err := namedDisks(request.Disks)
	if err != nil {
		return nil, err
	}

	spec := workloads.WorkloadSpec{
		Type: workloads.WorkloadSpecTypeJob,
		Resources: workloads.WorkloadResources{
			Vcpus:  request.VCPUs,
			Memory: request.Memory,
			Disks:  disks,
		},
		Containers: []workloads.WorkloadContainer{{
			Name:         mainContainer,
			Image:        request.Image,
			Command:      command,
			StdinContent: request.StdinContent,
		}},
		LlmProfile:  nil,
		Credentials: nil,
	}

	if request.LLMProfile != "" {
		profile := request.LLMProfile
		spec.LlmProfile = &profile
	}

	if request.GitHubToken != "" {
		creds := []workloads.WorkloadCredential{{
			Name: githubCredName,
			GithubPersonalAccessToken: workloads.GitHubPersonalAccessToken{
				SecretName: request.GitHubToken,
			},
			Placeholder: &workloads.CredentialPlaceholder{
				EnvNames: []string{githubTokenEnv}, Generate: true,
			},
		}}
		spec.Credentials = &creds
	}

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

// namedDisks is the disks that values name, rounded up. The server gives the
// others their defaults, and without any name, the request has no disks.
func namedDisks(values []string) (*workloads.WorkloadDisks, error) {
	sizes, err := domain.ParseDisks(values)
	if err != nil || len(values) == 0 {
		return nil, errors.Join(err)
	}

	disks := new(workloads.WorkloadDisks)
	if sizes.Workspace != 0 {
		disks.Workspace = new(bytesize.FormatBytes(sizes.Workspace))
	}

	if sizes.Scratch != 0 {
		disks.Scratch = new(bytesize.FormatBytes(sizes.Scratch))
	}

	return disks, nil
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
