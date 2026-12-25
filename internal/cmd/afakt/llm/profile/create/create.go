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
	"strings"
	"time"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// slowView is how long the server may load a secret before the command says that macOS can
// be waiting for an answer.
const slowView = time.Second

// Options is one request to create an LLM profile.
type Options struct {
	Ref         llmprofile.Ref
	Secret      string // Its name or its ID, or empty if the person gave none.
	Out, ErrOut io.Writer
}

// Runner creates an LLM profile and reports whether it's ready.
type Runner func(context.Context, factory.Server, Options) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create LLM-PROVIDER NAME [--secret SECRET]", "Create an LLM profile"
	cmd.Long = "Create an LLM profile, which is a name for one saved secret of an LLM provider. " +
		"The server then loads the secret once, so macOS can ask.\n\nLLM providers: " + providers() + "\n\n" +
		"Exit status: 0 if the profile is ready or on help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt llm profile create claude-code primary --secret claude-code-primary"
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(2)) //nolint:mnd // The provider and the name.
	given := cmd.Flags().String("secret", "", "Use the saved secret with this name or ID")

	cmd.RunE = func(command *cobra.Command, args []string) error {
		ref, err := parse(args[0], args[1])
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		return run(command.Context(), deps.Server,
			Options{ref, *given, command.OutOrStdout(), command.ErrOrStderr()})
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
		err = fmt.Errorf("%w %q: use 1 to 63 lowercase letters, digits, and hyphens, and start "+
			"with a letter", err, name)
	}

	return llmprofile.Ref{Provider: provider, Name: name}, err
}

func providers() string {
	return strings.ReplaceAll(strings.Trim(fmt.Sprint(llmprofile.Providers()), "[]"), " ", ", ")
}

// Run creates the profile and has the server load its secret once.
func Run(ctx context.Context, server factory.Server, opts Options) error {
	profiles, err := server.LLMProfiles(ctx)
	if err != nil {
		return errors.Join(err)
	}

	secrets, err := server.Secrets(ctx)
	if err != nil {
		return errors.Join(err)
	}

	used := make(map[string]string) // The secret's name for each PROVIDER:NAME.
	for _, one := range profiles {
		used[one.Provider+":"+one.Name] = one.SecretName
	}

	found, unfit := pick(secrets, opts)
	if secretName, taken := used[opts.Ref.String()]; taken {
		next := opts.Ref
		for number := 2; taken; number++ {
			next.Name = fmt.Sprint(opts.Ref.Name, "-", number)
			_, taken = used[next.String()]
		}

		return failure("profile-exists", "The LLM profile %s exists already, with the secret "+
			"%s. Choose another name%s", opts.Ref, cmdutil.Escape(secretName), line(next, found.Name))
	}

	if unfit != nil {
		return unfit
	}

	created, err := server.CreateLLMProfile(ctx, string(opts.Ref.Provider), opts.Ref.Name, found.Id)
	if err != nil {
		// This text is for an interrupt. Exit leaves it out for a coded error, which has its own.
		return fmt.Errorf("the server may have saved the LLM profile %s: %w", opts.Ref, err)
	}

	return load(ctx, server, created.Id, opts)
}

func failure(code, format string, args ...any) error {
	return errors.Join(cmdutil.NewCodeError(code, fmt.Sprintf(format, args...)))
}

// line is a colon and this command for another request, or nothing if the name is too long.
func line(ref llmprofile.Ref, secretName string) string {
	if llmprofile.CheckName(ref.Name) != nil {
		return ""
	}

	return fmt.Sprintf(": afakt llm profile create %s %s --secret %s", ref.Provider, ref.Name,
		cmdutil.Escape(cmp.Or(secretName, "SECRET")))
}

// pick returns the secret that the person named, and an error if it doesn't fit. They can
// have pasted a token as its name, so a message only has names from the server's answer.
func pick(secrets []factory.Secret, opts Options) (factory.Secret, error) {
	provider, want := string(opts.Ref.Provider), string(opts.Ref.Provider.SecretType())
	hint := "The server has no usable secret for " + provider + " yet"

	var names []string

	var chosen factory.Secret // It stays empty if the server has no such secret.

	for _, one := range secrets {
		if one.Name == opts.Secret || one.Id == opts.Secret {
			chosen = one
		}

		state := secret.State(one.State)
		if one.Type == want && (state == secret.Ready || state == secret.Unchecked) {
			names = append(names, cmdutil.Escape(one.Name))
			hint = "Secrets for " + provider + ": " + strings.Join(names, ", ")
		}
	}

	var err error

	switch {
	case opts.Secret == "":
		err = failure("secret-required", "An LLM profile needs a saved secret%s. %s",
			line(opts.Ref, ""), hint)
	case chosen.Id == "":
		err = failure("secret-not-found", "The server has no secret with that name or ID. %s", hint)
	case chosen.Type != want:
		err = failure("secret-type-mismatch", "The secret %s has the type %s, and %s needs %s. %s",
			cmdutil.Escape(chosen.Name), cmdutil.Escape(chosen.Type), provider, want, hint)
	}

	return chosen, err
}

// load has the server load the new profile's secret, which can wait for a person. The
// profile exists already, and each error has to say so.
func load(ctx context.Context, server factory.Server, profileID string, opts Options) error {
	said := make(chan struct{})
	timer := time.AfterFunc(slowView, func() {
		defer close(said)

		_, _ = fmt.Fprintln(opts.ErrOut, "The server is still loading the secret. If macOS asks "+
			"for permission, choose Always Allow.")
	})

	profile, err := server.ViewLLMProfile(ctx, profileID)

	if !timer.Stop() {
		<-said // Nothing else may write to ErrOut at the same time.
	}

	const text = "LLM profile %s exists now, but the server didn't say whether it's ready"

	// The text of a coded error can say to run the command again, so it's left out.
	if code, coded := cmdutil.ErrorCode(err); coded {
		return failure(code, "The "+text+". Don't create it again. If the server has stopped, "+
			"start it: afakt server start", opts.Ref)
	}

	if err != nil {
		return fmt.Errorf("the "+text+": %w", opts.Ref, err)
	}

	if llmprofile.State(profile.State) != llmprofile.StateReady {
		return notReady(opts.Ref, profile)
	}

	_, err = fmt.Fprintf(opts.Out, "Profile %s is ready.\n", opts.Ref)

	return errors.Join(err)
}

// notReady reports a profile whose secret the server can't use.
func notReady(ref llmprofile.Ref, profile factory.LLMProfile) error {
	code, advice := string(profile.State), "The server's log can say why"
	if profile.StateReason != nil {
		code = string(*profile.StateReason)
	}

	//nolint:exhaustive // The others have no advice of their own.
	switch llmprofile.Reason(code) {
	case llmprofile.ReasonSecretStoreLocked:
		// The server also says this when nobody answered macOS in time.
		advice = "Unlock your keychain, or choose Always Allow when macOS asks again. The " +
			"profile then works by itself"
	case llmprofile.ReasonSecretStoreDenied:
		advice = "macOS refused access to its secret. Restart the server, use the profile again, " +
			"and choose Always Allow"
	case llmprofile.ReasonSecretNeedsRotation, llmprofile.ReasonSecretMissing,
		llmprofile.ReasonSecretDeleted:
		advice = "Its secret no longer works. Use another name and a new secret" +
			line(llmprofile.Ref{Provider: ref.Provider, Name: ref.Name + "-2"}, "NEW-SECRET")
	}

	return failure(code, "The LLM profile %s exists now, but it isn't ready. %s", ref, advice)
}
