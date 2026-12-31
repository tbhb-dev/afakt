// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create makes an LLM profile from a saved secret.
package create

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/models"
	"go.tbhb.dev/afakt/sdk/go/secrets"
)

const (
	// slowView is how long the server may load a secret before the command says that macOS can
	// be waiting for an answer.
	slowView = time.Second
	// loadLimit is what the API asks a client to give a profile read that loads its secret.
	loadLimit = 45 * time.Second
)

var (
	namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

	errUnknownProvider = errors.New("unknown LLM provider")
	errInvalidName     = errors.New("invalid LLM profile name")
	errSecretRequired  = errors.New("--secret is required")
)

// ModelsServer is what the command asks the models API.
type ModelsServer interface {
	ListLLMProfilesWithResponse(
		ctx context.Context, params *models.ListLLMProfilesParams,
		editors ...models.RequestEditorFn,
	) (*models.ListLLMProfilesResponse, error)
	CreateLLMProfileWithResponse(
		ctx context.Context, body models.CreateLLMProfileJSONRequestBody,
		editors ...models.RequestEditorFn,
	) (*models.CreateLLMProfileResponse, error)
	GetLLMProfileWithResponse(
		ctx context.Context, ref models.LLMProfileRef, editors ...models.RequestEditorFn,
	) (*models.GetLLMProfileResponse, error)
}

// SecretsServer is what the command asks the secrets API to resolve --secret.
type SecretsServer interface {
	ListSecretsWithResponse(
		ctx context.Context, editors ...secrets.RequestEditorFn,
	) (*secrets.ListSecretsResponse, error)
}

// Servers groups the API clients that the command calls.
type Servers struct {
	Models  ModelsServer
	Secrets SecretsServer
}

// Options is what the command gets from its program.
type Options struct {
	Client  func() (*sdk.Client, error) // The server's, once the flags are parsed.
	Process cli.Process
	Output  *cli.OutputFlags
}

// Request is one new LLM profile.
type Request struct {
	Provider, Name string
	Secret         string // Its name or its ID.
	Format         string // Of the output.
	Out, ErrOut    io.Writer
}

// Runner creates an LLM profile and reports whether it's ready.
type Runner func(context.Context, Servers, Request) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create LLM-PROVIDER NAME --secret SECRET", "Create an LLM profile"
	cmd.Long = "Create an LLM profile, which is a name for one saved secret of an LLM provider. " +
		"The server then loads the secret once, so macOS can ask.\n\n" +
		"LLM providers: " + providers() + "\n\n" +
		"Exit status: 0 if the profile is ready or on help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt llm profile create claude-code primary --secret primary-token"

	const positional = 2 // The provider and the name.

	cmd.Args = cli.WrapArgs(cobra.ExactArgs(positional))
	given := cmd.Flags().String("secret", "", "Use the saved secret with this name or ID")

	cmd.RunE = func(command *cobra.Command, args []string) error {
		provider, name, err := parse(args[0], args[1])
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		if strings.TrimSpace(*given) == "" {
			return cli.FlagErrorFunc(command, errSecretRequired)
		}

		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request := Request{
			Provider: provider, Name: name, Secret: *given, Format: mode.Format,
			Out: command.OutOrStdout(), ErrOut: command.ErrOrStderr(),
		}

		err = opts.send(command.Context(), run, request)
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

func (opts Options) send(ctx context.Context, run Runner, request Request) error {
	client, err := opts.Client()
	if err != nil {
		return errors.Join(err)
	}

	modelClient, err := models.NewClientWithResponses(client.URL(), models.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("make the client of models: %w", err)
	}

	secretClient, err := secrets.NewClientWithResponses(
		client.URL(), secrets.WithHTTPClient(client),
	)
	if err != nil {
		return fmt.Errorf("make the client of secrets: %w", err)
	}

	return run(ctx, Servers{Models: modelClient, Secrets: secretClient}, request)
}

func providerSecrets() map[string]string {
	return map[string]string{
		"agy":           "agy-login",
		"anthropic-api": "anthropic-api-key",
		"claude-code":   "claude-code-oauth-token",
		"codex":         "codex-login",
		"gemini-api":    "gemini-api-key",
		"openai-api":    "openai-api-key",
	}
}

func providers() string {
	return strings.Join(slices.Sorted(maps.Keys(providerSecrets())), ", ")
}

// parse checks the two arguments. A refused one isn't repeated, because someone can have
// pasted a token in its place.
func parse(providerText, name string) (string, string, error) {
	if _, ok := providerSecrets()[providerText]; !ok {
		return "", "", fmt.Errorf("%w: use one of %s", errUnknownProvider, providers())
	}

	if !namePattern.MatchString(name) {
		return "", "", fmt.Errorf(
			"%w: use 1 to 63 lowercase letters, digits, and hyphens, and start with a letter",
			errInvalidName,
		)
	}

	return providerText, name, nil
}

func refString(provider, name string) string { return provider + ":" + name }

// Run creates the profile and has the server load its secret once.
func Run(ctx context.Context, servers Servers, request Request) error {
	used, err := existingProfiles(ctx, servers.Models)
	if err != nil {
		return err
	}

	listedSecrets, err := servers.Secrets.ListSecretsWithResponse(ctx)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	if listedSecrets.JSON200 == nil {
		return serverfailure.AnswerError()
	}

	chosen, pickErr := pick(listedSecrets.JSON200.Secrets, request)

	existsErr := checkExists(used, request, chosen.Name)
	if existsErr != nil {
		return existsErr
	}

	if pickErr != nil {
		return pickErr
	}

	createdResp, err := servers.Models.CreateLLMProfileWithResponse(
		ctx, models.CreateLLMProfileJSONRequestBody{
			Provider: request.Provider,
			Name:     request.Name,
			SecretID: chosen.Id,
		},
	)
	if err != nil {
		return serverfailure.ServerError(err)
	}

	if createdResp.JSON201 == nil {
		return serverfailure.AnswerError()
	}

	return load(ctx, servers.Models, createdResp.JSON201.Id, request)
}

func existingProfiles(ctx context.Context, server ModelsServer) (map[string]string, error) {
	listedProfiles, err := server.ListLLMProfilesWithResponse(ctx, nil)
	if err != nil {
		return nil, serverfailure.ServerError(err)
	}

	if listedProfiles.JSON200 == nil {
		return nil, serverfailure.AnswerError()
	}

	used := make(map[string]string, len(listedProfiles.JSON200.Profiles))
	for _, one := range listedProfiles.JSON200.Profiles {
		used[refString(one.Provider, one.Name)] = one.SecretName
	}

	return used, nil
}

func checkExists(used map[string]string, request Request, chosenName string) error {
	ref := refString(request.Provider, request.Name)

	secretName, taken := used[ref]
	if !taken {
		return nil
	}

	next := request.Name
	for number := 2; taken; number++ {
		next = fmt.Sprintf("%s-%d", request.Name, number)
		_, taken = used[refString(request.Provider, next)]
	}

	return cli.NewCodeError("profile-exists", fmt.Sprintf(
		"The LLM profile %s exists already, with the secret %s. Choose another name%s",
		ref, cli.Escape(secretName), line(request.Provider, next, chosenName),
	))
}

func line(provider, name, secretName string) string {
	if !namePattern.MatchString(name) {
		return ""
	}

	return fmt.Sprintf(": afakt llm profile create %s %s --secret %s",
		provider, name, cli.Escape(cmp.Or(secretName, "SECRET")))
}

// pick returns the secret named by --secret without echoing the caller's argument, because
// someone can have pasted a token in its place.
func pick(items []secrets.Secret, request Request) (secrets.Secret, error) {
	want := providerSecrets()[request.Provider]
	chosen, names := findSecret(items, request.Secret, want)

	hint := "The server has no usable secret for " + request.Provider + " yet"
	if len(names) > 0 {
		hint = "Secrets for " + request.Provider + ": " + strings.Join(names, ", ")
	}

	switch {
	case request.Secret == "":
		return secrets.Secret{}, cli.NewCodeError("secret-required", fmt.Sprintf(
			"An LLM profile needs a saved secret%s. %s",
			line(request.Provider, request.Name, ""), hint,
		))
	case chosen.Id == "":
		return secrets.Secret{}, cli.NewCodeError("secret-not-found",
			"The server has no secret with that name or ID. "+hint)
	case chosen.Type != want:
		return secrets.Secret{}, cli.NewCodeError("secret-type-mismatch", fmt.Sprintf(
			"The secret %s has the type %s, and %s needs %s. %s",
			cli.Escape(chosen.Name), cli.Escape(chosen.Type), request.Provider, want, hint,
		))
	default:
		return chosen, nil
	}
}

func findSecret(items []secrets.Secret, target, wantType string) (secrets.Secret, []string) {
	var names []string

	var chosen secrets.Secret

	for _, one := range items {
		if one.Name == target || one.Id == target {
			chosen = one
		}

		usable := one.State == secrets.SecretStateReady || one.State == secrets.SecretStateUnchecked
		if one.Type == wantType && usable {
			names = append(names, cli.Escape(one.Name))
		}
	}

	return chosen, names
}

func load(ctx context.Context, server ModelsServer, profileID string, request Request) error {
	said := make(chan struct{})
	timer := time.AfterFunc(slowView, func() {
		defer close(said)

		_, _ = fmt.Fprintln(
			request.ErrOut, "The server is still loading the secret. If macOS asks "+
				"for permission, choose Always Allow.",
		)
	})

	loadCtx, cancel := context.WithTimeout(ctx, loadLimit)
	defer cancel()

	profileResp, err := server.GetLLMProfileWithResponse(loadCtx, profileID)

	if !timer.Stop() {
		<-said
	}

	ref := refString(request.Provider, request.Name)

	if err != nil {
		serverErr := serverfailure.ServerError(err)
		// A failure without a code, such as an interrupt, stays as it is.
		return serverfailure.Restate(serverErr, fmt.Sprintf(
			"The LLM profile %s exists now, but the server didn't say whether it's ready. "+
				"Don't create it again.", ref,
		))
	}

	profile := profileResp.JSON200
	if profile == nil {
		return serverfailure.AnswerError()
	}

	if profile.State != models.LLMProfileStateReady {
		return notReady(request.Provider, request.Name, *profile)
	}

	if request.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(request.Out,
			map[string]any{"schema_version": "v1", "profile": profile}))
	}

	_, err = fmt.Fprintf(request.Out, "Profile %s is ready.\n", ref)

	return errors.Join(err)
}

func notReady(provider, name string, profile models.LLMProfile) error {
	code, advice := reasonCode(profile), "The server's log can say why"

	if profile.StateReason != nil {
		switch *profile.StateReason {
		case models.LLMProfileStateReasonSecretStoreLocked:
			advice = "Its secret is saved, but your keychain is locked. Log in at the Mac, or " +
				"run security unlock-keychain. The profile then works by itself"
		case models.LLMProfileStateReasonSecretStoreUnanswered:
			advice = "Its secret is saved, but the keychain didn't answer in time. If the Mac " +
				"shows a window about afakt, choose Always Allow there, or when it asks again. " +
				"The profile then works by itself"
		case models.LLMProfileStateReasonSecretStoreDenied:
			advice = "macOS refused access to its secret. Restart the server, use the profile " +
				"again, and choose Always Allow"
		case models.LLMProfileStateReasonSecretNeedsRotation,
			models.LLMProfileStateReasonSecretMissing,
			models.LLMProfileStateReasonSecretDeleted:
			advice = "Its secret no longer works, so sign in again. Use another name and a " +
				"new secret" + line(provider, name+"-2", "NEW-SECRET")
		case models.LLMProfileStateReasonAuditUnavailable,
			models.LLMProfileStateReasonSecretRefused,
			models.LLMProfileStateReasonSecretStoreUnavailable:
		}
	}

	return cli.NewCodeError(code, fmt.Sprintf(
		"The LLM profile %s exists now, but it isn't ready. %s", refString(provider, name), advice,
	))
}

func reasonCode(profile models.LLMProfile) string {
	raw := string(profile.State)
	if profile.StateReason != nil {
		raw = string(*profile.StateReason)
	}

	var out strings.Builder

	runes := []rune(raw)
	for i, char := range runes {
		if i > 0 && char >= 'A' && char <= 'Z' && (runes[i-1] < 'A' || runes[i-1] > 'Z') {
			out.WriteByte('-')
		}

		if char >= 'A' && char <= 'Z' {
			out.WriteRune(char + ('a' - 'A'))
		} else {
			out.WriteRune(char)
		}
	}

	return out.String()
}
