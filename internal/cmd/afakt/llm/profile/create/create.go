// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create makes an LLM profile from a saved secret.
package create

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

const (
	maxName = 63 // The limit of llmprofile.CheckName.
	// slowView is how long the server may load a secret before the command says that
	// macOS can be waiting for an answer.
	slowView = time.Second
)

// Options is one request to create an LLM profile.
type Options struct {
	Ref    llmprofile.Ref
	Secret string // Its name or its ID, or empty if the person gave none.
	Out    io.Writer
	ErrOut io.Writer
}

// Runner creates an LLM profile and reports whether it's ready.
type Runner func(context.Context, factory.Server, Options) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create LLM-PROVIDER NAME [--secret SECRET]", "Create an LLM profile"
	cmd.Long = "Create an LLM profile, which is a name for one saved secret of an LLM provider. " +
		"The running afakt server keeps both. The command then loads the secret once, " +
		"so macOS can ask for permission.\n\nLLM providers: " + providers() + "\n\n" +
		"Exit status: 0 if the profile is ready or on help, 1 on failure, 2 on an interrupt. " +
		"If a failure says that the profile exists, don't create it again."
	cmd.Example = "  afakt llm profile create claude-code primary --secret claude-code-primary"
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(2)) //nolint:mnd // The provider and the name.

	given := cmd.Flags().String("secret", "", "Use the saved secret with this name or ID")

	server := deps.Server
	cmd.RunE = func(command *cobra.Command, args []string) error {
		ref, err := parse(args[0], args[1])
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		return run(command.Context(), server, Options{
			Ref: ref, Secret: *given, Out: command.OutOrStdout(), ErrOut: command.ErrOrStderr(),
		})
	}

	return cmd
}

func parse(providerText, name string) (llmprofile.Ref, error) {
	provider, err := llmprofile.ParseProvider(providerText)
	if err != nil {
		return llmprofile.Ref{}, fmt.Errorf("%w %q: use one of %s", err, providerText, providers())
	}

	err = llmprofile.CheckName(name)
	if err != nil {
		return llmprofile.Ref{}, fmt.Errorf("%w %q: use 1 to %d lowercase letters, digits, "+
			"and hyphens, and start with a letter", err, name, maxName)
	}

	return llmprofile.Ref{Provider: provider, Name: name}, nil
}

func providers() string {
	all := llmprofile.Providers()
	names := make([]string, len(all))

	for i, provider := range all {
		names[i] = string(provider)
	}

	return strings.Join(names, ", ")
}

// Run creates the profile and has the server load its secret once.
func Run(ctx context.Context, server factory.Server, opts Options) error {
	profiles, err := server.LLMProfiles(ctx)
	if err != nil {
		return errors.Join(err)
	}

	other := llmprofile.Ref{Provider: opts.Ref.Provider, Name: freeName(opts.Ref, profiles)}

	if taken := find(opts.Ref, profiles); taken >= 0 {
		return failure("profile-exists", fmt.Sprintf(
			"The LLM profile %s exists already, with the secret %s. Choose another name: %s",
			opts.Ref, cmdutil.Escape(profiles[taken].SecretName), line(other, opts.Secret),
		))
	}

	secrets, err := server.Secrets(ctx)
	if err != nil {
		return errors.Join(err)
	}

	secretID, err := pick(secrets, opts)
	if err != nil {
		return err
	}

	created, err := server.CreateLLMProfile(
		ctx, string(opts.Ref.Provider), opts.Ref.Name, secretID,
	)
	if err != nil {
		return errors.Join(err)
	}

	// From here on the profile exists, and each error has to say so.
	profile, err := view(ctx, server, created.Id, opts.ErrOut)
	if err != nil {
		return unknown(opts.Ref, err)
	}

	if llmprofile.State(profile.State) != llmprofile.StateReady {
		return notReady(opts.Ref, profile, line(other, "NEW-SECRET"))
	}

	_, err = fmt.Fprintf(opts.Out, "Profile %s is ready.\n", opts.Ref)

	return errors.Join(err)
}

// line is this command for another request.
func line(ref llmprofile.Ref, secretName string) string {
	text := "afakt llm profile create " + string(ref.Provider) + " " + ref.Name
	if secretName != "" {
		text += " --secret " + cmdutil.Escape(secretName)
	}

	return text
}

// find returns the index of the profile, or -1.
func find(ref llmprofile.Ref, profiles []factory.LLMProfile) int {
	return slices.IndexFunc(profiles, func(one factory.LLMProfile) bool {
		return one.Provider == string(ref.Provider) && one.Name == ref.Name
	})
}

// freeName returns a valid name like ref's that no profile of its provider has, such as
// primary-2.
func freeName(ref llmprofile.Ref, profiles []factory.LLMProfile) string {
	base := ref.Name

	for number := 2; ; number++ {
		end := "-" + strconv.Itoa(number)

		ref.Name = base[:min(len(base), maxName-len(end))] + end
		if find(ref, profiles) < 0 {
			return ref.Name
		}
	}
}

// pick returns the ID of the secret that the person named.
func pick(secrets []factory.Secret, opts Options) (string, error) {
	provider := opts.Ref.Provider
	named := slices.IndexFunc(secrets, func(one factory.Secret) bool {
		return one.Name == opts.Secret || one.Id == opts.Secret
	})

	choices := fitting(secrets, provider)

	switch {
	case opts.Secret == "":
		return "", failure("secret-required", fmt.Sprintf(
			"An LLM profile needs a saved secret: %s. %s", line(opts.Ref, "SECRET"), choices,
		))
	case named < 0:
		return "", failure("secret-not-found", fmt.Sprintf(
			"The server has no secret %s. %s", cmdutil.Escape(opts.Secret), choices,
		))
	case secrets[named].Type != string(provider.SecretType()):
		return "", failure("secret-type-mismatch", fmt.Sprintf(
			"The secret %s has the type %s, and %s needs %s. %s",
			cmdutil.Escape(secrets[named].Name), cmdutil.Escape(secrets[named].Type),
			provider, provider.SecretType(), choices,
		))
	}

	return secrets[named].Id, nil
}

// fitting lists the secrets that work with the provider.
func fitting(secrets []factory.Secret, provider llmprofile.Provider) string {
	var names []string

	for _, one := range secrets {
		state := secret.State(one.State)
		if one.Type == string(provider.SecretType()) &&
			(state == secret.Ready || state == secret.Unchecked) {
			names = append(names, cmdutil.Escape(one.Name))
		}
	}

	if len(names) == 0 {
		return "The server has no usable secret for " + string(provider) + " yet"
	}

	return "Secrets for " + string(provider) + ": " + strings.Join(names, ", ")
}

// view has the server load the profile's secret, which can wait for a person.
func view(
	ctx context.Context, server factory.Server, profileID string, errOut io.Writer,
) (factory.LLMProfile, error) {
	said := make(chan struct{})
	timer := time.AfterFunc(slowView, func() {
		defer close(said)

		_, _ = fmt.Fprintln(errOut, "The server is still loading the secret. If macOS asks for "+
			"permission, choose Always Allow.")
	})

	profile, err := server.ViewLLMProfile(ctx, profileID)

	if !timer.Stop() {
		<-said // Nothing else may write to errOut at the same time.
	}

	return profile, errors.Join(err)
}

// unknown reports a profile whose state the server didn't tell. It leaves out the text of
// a coded error, which can say to run the command again.
func unknown(ref llmprofile.Ref, err error) error {
	text := fmt.Sprintf("The LLM profile %s exists now, but the server didn't say whether it's "+
		"ready", ref)

	if code, coded := cmdutil.ErrorCode(err); coded {
		return failure(code, text+". Don't create it again. If the server has "+
			"stopped, start it: afakt server start")
	}

	return fmt.Errorf("%s: %w", text, err)
}

func failure(code, message string) error { return errors.Join(cmdutil.NewCodeError(code, message)) }

// notReady reports a profile whose secret the server can't use. other creates another one.
func notReady(ref llmprofile.Ref, profile factory.LLMProfile, other string) error {
	code := string(profile.State)
	if profile.StateReason != nil {
		code = string(*profile.StateReason)
	}

	advice := "The server's log can say why"

	//nolint:exhaustive // The others have no advice of their own.
	switch llmprofile.Reason(code) {
	case llmprofile.ReasonSecretStoreLocked:
		// The server also says this when nobody answered macOS in time.
		advice = "Unlock your keychain, or choose Always Allow when macOS asks again. The " +
			"profile then works by itself"
	case llmprofile.ReasonSecretStoreDenied:
		advice = "macOS refused access to its secret. Restart the server, use the profile again, " +
			"and choose Always Allow"
	case llmprofile.ReasonSecretNeedsRotation:
		advice = "Its LLM provider no longer accepts the secret. Use another name and a new " +
			"secret: " + other
	case llmprofile.ReasonSecretMissing, llmprofile.ReasonSecretDeleted:
		advice = "The value of its secret is gone. Use another name and a new secret: " + other
	}

	return failure(code, fmt.Sprintf(
		"The LLM profile %s exists now, but it isn't ready. %s", ref, advice,
	))
}
