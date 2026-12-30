// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create makes an LLM profile from a saved secret, or from a new sign-in.
package create

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/secret"
)

// slowView is how long the server may load a secret before the command says that macOS can
// be waiting for an answer.
const slowView = time.Second

// signInText is what differs between the sign-ins of the providers.
type signInText struct {
	missing, question, got, noun, done, unlisted, copied string
	drops                                                string // What a paste loses.
	skipCheck                                            bool
	fresh                                                bool // Also if a secret would fit.
}

// signIns has the providers that a person can sign in to here.
//
//nolint:exhaustive,gochecknoglobals // A table of the ones that can sign in here.
var signIns = map[llmprofile.Provider]signInText{
	llmprofile.ClaudeCode: {
		missing: "There's no Claude sign-in yet",
		question: "There's no Claude sign-in yet. To sign in, run this in another terminal, or " +
			"on a computer with a browser: claude setup-token\n" +
			"Paste the token (it stays hidden; press Enter after pasting, or Ctrl+D when done): ",
		got: "Got the token, so don't paste it again. Checking it with one very short request " +
			"to Claude, which can take 2 minutes.",
		noun: "token",
		done: "✓ Claude accepts the token.\n✓ Saved in your keychain as %q.",
		unlisted: "If you made a token, Claude may still list it in your account's settings. " +
			"Once this command has ended, don't paste it here.",
		copied: "A copied token is still in your clipboard, and in the window where claude " +
			"showed it. Copy something else, and close that window, when you're done.",
		// claude can show the token on two lines, so a paste can have spaces inside.
		drops: " \r\n", skipCheck: false, fresh: false,
	},
	llmprofile.Agy: {
		missing: "A new agy profile needs a new sign-in",
		question: "A new agy profile needs a sign-in of its own, which only afakt uses. To sign " +
			"in, run this in another terminal on a computer with a browser:\n" +
			`sh -c 'd=$(mktemp -d) || exit; trap '\''rm -rf "$d"'\'' EXIT INT TERM; ` +
			`HOME="$d" AGY_CLI_FORCE_FILE_TOKEN_STORAGE=true ` +
			`AGY_CLI_DISABLE_AUTO_UPDATE=true agy login && ` +
			`cat "$d/.gemini/antigravity-cli/antigravity-oauth-token-unified"'` + "\n" +
			"If agy asks for a plan, type the number of yours.\n" +
			`Paste the line that starts with {"token":, up to its last } (it stays hidden; ` +
			"press Enter after pasting, or Ctrl+D when done): ",
		got:  "Got the sign-in, so don't paste it again.",
		noun: "sign-in",
		done: "✓ Saved in your keychain as %q.\nNothing has checked the sign-in yet.",
		unlisted: "If you signed in, Google may still list that sign-in in your account's " +
			"settings. Once this command has ended, don't paste it here.",
		copied: "A copied sign-in is still in your clipboard, and in the window where the " +
			"command showed it. Copy something else, and close that window, when you're done.",
		drops: "\r\n", skipCheck: true, fresh: true, // Spaces can belong to a JSON text.
	},
}

// Options is one request to create an LLM profile.
type Options struct {
	Ref         llmprofile.Ref
	Secret      string // Its name or its ID, or empty if the person gave none.
	Out, ErrOut io.Writer
	Prompter    factory.Prompter // It's nil if the command may ask no questions.
}

// Runner creates an LLM profile and reports whether it's ready.
type Runner func(context.Context, factory.Server, Options) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(deps factory.Factory, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create LLM-PROVIDER NAME [--secret SECRET]", "Create an LLM profile"
	cmd.Long = "Create an LLM profile, which is a name for one saved secret of an LLM provider. " +
		"The server then loads the secret once, so macOS can ask.\n\nWithout a secret for " +
		"claude-code, the command asks a person for a new Claude token, and saves it. A new " +
		"agy profile without --secret always asks for a new sign-in.\n\n" +
		"LLM providers: " + providers() + "\n\n" +
		"Exit status: 0 if the profile is ready or on help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt llm profile create claude-code primary"
	cmd.Args = cmdutil.WrapArgs(cobra.ExactArgs(2)) //nolint:mnd // The provider and the name.
	given := cmd.Flags().String("secret", "", "Use the saved secret with this name or ID")

	cmd.RunE = func(command *cobra.Command, args []string) error {
		ref, err := parse(args[0], args[1])
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		return run(command.Context(), deps.Server,
			Options{ref, *given, command.OutOrStdout(), command.ErrOrStderr(), deps.Prompter})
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

	found, usable, unfit := pick(secrets, opts)
	if secretName, taken := used[opts.Ref.String()]; taken {
		next := opts.Ref
		for number := 2; taken; number++ {
			next.Name = fmt.Sprint(opts.Ref.Name, "-", number)
			_, taken = used[next.String()]
		}

		return failure("profile-exists", "The LLM profile %s exists already, with the secret "+
			"%s. Choose another name%s", opts.Ref, cmdutil.Escape(secretName), opts.retry(next, found.Name))
	}

	if text, ok := opts.signInText(usable); ok {
		attempt := signIn{opts, text, server, false, false}
		defer attempt.remind()

		found, unfit = attempt.run(ctx)
	}

	if unfit != nil {
		return unfit
	}

	created, err := server.CreateLLMProfile(ctx, string(opts.Ref.Provider), opts.Ref.Name, found.Id)
	if err != nil {
		// If the server saved it without an answer, the next run says that it exists.
		return whole("the server has the secret %s, and may have saved the LLM profile %s. Once "+
			"the server runs, try%s (%w)", cmdutil.Escape(found.Name), opts.Ref,
			line(opts.Ref, found.Name), err)
	}

	return load(ctx, server, created.Id, opts)
}

func failure(code, format string, args ...any) error {
	return errors.Join(cmdutil.NewCodeError(code, fmt.Sprintf(format, args...)))
}

// whole wraps an error. Unlike the text of [fmt.Errorf], Exit also writes this one around a
// coded error. So it must never have a value in it.
func whole(format string, args ...any) error {
	err := fmt.Errorf(format, args...) //nolint:err113 // Each format wraps an error.
	if code, coded := cmdutil.ErrorCode(err); coded {
		return failure(code, "%v", err)
	}

	return err
}

// line is a colon and this command for another request, or nothing if the name is too long.
func line(ref llmprofile.Ref, secretName string) string {
	if llmprofile.CheckName(ref.Name) != nil {
		return ""
	}

	return fmt.Sprintf(": afakt llm profile create %s %s --secret %s", ref.Provider, ref.Name,
		cmdutil.Escape(cmp.Or(secretName, "SECRET")))
}

// pick returns the secret that the person named, the number of secrets that would fit, and
// an error if the named one doesn't. They can have pasted a token as its name, so a message
// only has names from the server's answer.
func pick(secrets []factory.Secret, opts Options) (factory.Secret, int, error) {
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

	return chosen, len(names), err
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

	// The text of a coded error can say to run the command again, so it's left out. The one
	// about versions doesn't, and only it names the server's process.
	if code, coded := cmdutil.ErrorCode(err); coded && code != "version-mismatch" {
		return failure(code, "The "+text+". Don't create it again. If the server has stopped, "+
			"start it: afakt server start", opts.Ref)
	}

	if err != nil {
		return whole("the "+text+": %w", opts.Ref, err)
	}

	if !llmprofile.State(profile.State).Ready() {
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
		advice = "Its secret is saved, but your keychain is locked. Log in at the Mac, or run " +
			"security unlock-keychain. The profile then works by itself"
	case llmprofile.ReasonSecretStoreUnanswered:
		advice = "Its secret is saved, but the keychain didn't answer in time. If the Mac shows " +
			"a window about afakt, choose Always Allow there, or when it asks again. The " +
			"profile then works by itself"
	case llmprofile.ReasonSecretStoreDenied:
		advice = "macOS refused access to its secret. Restart the server, use the profile again, " +
			"and choose Always Allow"
	case llmprofile.ReasonSecretMissing:
		next := llmprofile.Ref{Provider: ref.Provider, Name: ref.Name + "-2"}

		again := line(next, "NEW-SECRET")
		if _, here := signIns[ref.Provider]; here {
			again = strings.TrimSuffix(line(next, ""), " --secret SECRET")
		}

		advice = "Nothing that afakt can use is saved for its secret, so sign in again. Use " +
			"another name" + again
	case llmprofile.ReasonSecretNeedsRotation, llmprofile.ReasonSecretDeleted:
		advice = "Its secret no longer works. Use another name and a new secret" +
			line(llmprofile.Ref{Provider: ref.Provider, Name: ref.Name + "-2"}, "NEW-SECRET")
	}

	return failure(code, "The LLM profile %s exists now, but it isn't ready. %s", ref, advice)
}

// signInText says whether a person has to sign in, when usable secrets would fit.
func (opts Options) signInText(usable int) (signInText, bool) {
	text, known := signIns[opts.Ref.Provider]

	return text, known && opts.Secret == "" && (usable == 0 || text.fresh)
}

// retry is line for another name. It doesn't point a fresh sign-in at an older one.
func (opts Options) retry(next llmprofile.Ref, secretName string) string {
	if signIns[next.Provider].fresh && opts.Secret == "" {
		return strings.TrimSuffix(line(next, ""), " --secret SECRET")
	}

	return line(next, secretName)
}

// signIn gets one token or sign-in from a person, and has the server save it.
type signIn struct {
	Options

	text   signInText
	server factory.Server
	// The person may have a token to paste, and the server has it, or may have it.
	asked, saved bool
}

// run returns the saved secret. It first asks the server whether it could check and save a
// token, so the person learns about most errors before they sign in.
func (s *signIn) run(ctx context.Context) (factory.Secret, error) {
	var none factory.Secret

	if s.Prompter == nil {
		return none, failure("no-terminal", "%s. Only a person at a terminal can sign in, without "+
			"CI or another output format in the environment. A saved secret needs no terminal%s",
			s.text.missing, line(s.Ref, ""))
	}

	name := string(s.Ref.Provider) + "-" + s.Ref.Name

	_, err := s.server.PrepareSecret(
		ctx, name, string(s.Ref.Provider.SecretType()), s.text.skipCheck,
	)
	if err != nil {
		return none, errors.Join(err)
	}

	s.asked = true

	typed, err := s.Prompter.Secret(ctx, s.text.question)
	if err != nil {
		return none, errors.Join(err)
	}

	return s.save(ctx, name, typed)
}

// save has the server save the token, and check it if it can.
func (s *signIn) save(
	ctx context.Context, name string, typed secret.Bytes,
) (factory.Secret, error) {
	s.say(s.text.got)

	kind, token := s.Ref.Provider.SecretType(), typed.Without(s.text.drops).Reveal()

	// Before encoding, which would replace a byte that isn't UTF-8.
	data, err := secret.TextData(kind.Field(), token)
	if err != nil || !utf8.Valid(token) {
		return factory.Secret{}, failure("value-invalid",
			"What you pasted isn't text in UTF-8, so copy the %s again", s.text.noun)
	}

	saved, err := s.server.CreateSecret(ctx, name, string(kind), data, s.text.skipCheck)

	code, coded := cmdutil.ErrorCode(err)
	unsure := []string{"server-stopped", "server-timeout", "server-error", "version-mismatch"}
	s.saved = !coded || slices.Contains(unsure, code)

	switch {
	case err != nil && s.saved:
		return saved, whole("the server may have saved the %s as %s. Once the server runs, "+
			"try%s (%w)", s.text.noun, name, line(s.Ref, name), err)
	case err != nil:
		return saved, errors.Join(err)
	}

	s.say(fmt.Sprintf(s.text.done, name))

	return saved, nil
}

// remind says what the person still has to do about a token, also after an error.
func (s *signIn) remind() {
	if !s.asked {
		return
	}

	if !s.saved {
		s.say(s.text.unlisted)
	}

	s.say(s.text.copied)
}

func (s *signIn) say(line string) { _, _ = fmt.Fprintln(s.ErrOut, line) }
