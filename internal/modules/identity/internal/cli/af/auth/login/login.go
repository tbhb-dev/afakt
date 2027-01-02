// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package login

import (
	"context"
	"errors"
	"io"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/authfailure"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/confirm"
	"go.tbhb.dev/afakt/internal/platform/cli/tokeninput"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	signInPrefix = "afakt_af_"
)

var (
	_ error = (*pflag.InvalidValueError)(nil)
	_ error = (*pflag.NotExistError)(nil)
	_ error = (*pflag.ValueRequiredError)(nil)

	errArgument = errors.New("the only argument is -, which reads standard input")
	errSource   = errors.New("give either - or --token-file")
	errFlag     = errors.New("invalid flag or flag value")
)

// Options supplies the sign-in's terminal, operating system, and state.
type Options struct {
	Process         cli.Process
	Output          *cli.OutputFlags
	Program, Admin  string
	OutsideWorkload func() error
	DetectAgent     func() bool
	Ask             func(context.Context, cli.OutputMode, string, string) (bool, error)
	Terminal        confirm.Terminal
	AFID            func() (string, error)
	Hostname        func() (string, error)
	SignIn          func(context.Context, bool, Exchange) error
	Exchange        func(context.Context, joinstring.JoinString, string, string, spiffe.Key) (identity.LocalSignIn, error)
}

// Exchange gets a new sign-in for the local key.
type Exchange = func(context.Context, spiffe.Key, bool) (identity.LocalSignIn, error)

// Request holds the parsed options for one sign-in.
type Request struct {
	Width                int
	Pipe, Yes, KeyInFile bool
	File                 string
	Mode                 cli.OutputMode
	Out                  io.Writer
}

// Runner performs the sign-in.
type Runner func(context.Context, Options, Request) error

// NewCmdLogin constructs the login command.
func NewCmdLogin(opts Options, run Runner) *cobra.Command {
	var request Request

	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "login [-]", "Sign in to an afakt server"
	cmd.Long = "Read a sign-in string from the hidden prompt, a pipe\n" +
		"with -, or a file with --token-file. Use --yes in scripts.\n\n" +
		"Exit status: 0 on success or help, 1 on failure,\n" +
		"and 2 on interruption."
	cmd.Example = "  " + opts.Program + " auth login\n  " +
		opts.Program + " auth login - --yes < signin.txt"
	cmd.Args = cli.WrapArgs(arguments)
	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return cli.FlagErrorFunc(cmd, safeFlagError(err))
	})

	flags := cmd.Flags()
	flags.StringVar(&request.File, "token-file", "", "Read the string from a file")
	flags.BoolVar(&request.KeyInFile, "key-in-file", false, "Keep the private key in a file")
	flags.BoolVar(&request.Yes, "yes", false, "Sign in without asking")

	cmd.RunE = bind(opts, run, &request)

	return cmd
}

func safeFlagError(err error) error {
	if _, ok := errors.AsType[*pflag.InvalidValueError](err); ok {
		return err
	}

	if required, ok := errors.AsType[*pflag.ValueRequiredError](err); ok {
		if short := required.GetSpecifiedShortnames(); short == "" || len(short) == 1 {
			return err
		}

		return errFlag
	}

	if missing, ok := errors.AsType[*pflag.NotExistError](err); ok {
		if short := missing.GetSpecifiedShortnames(); short != "" {
			if len(short) == 1 {
				return err
			}

			return errFlag
		}

		if isOptionName(missing.GetSpecifiedName()) {
			return err
		}
	}

	return errFlag
}

func isOptionName(name string) bool {
	const maxFlagLen = 24
	if len(name) == 0 || len(name) > maxFlagLen {
		return false
	}

	for i := range len(name) {
		char := name[i]
		if (char < 'a' || char > 'z') && char != '-' {
			return false
		}
	}

	return true
}

func arguments(_ *cobra.Command, args []string) error {
	if len(args) > 1 || len(args) == 1 && args[0] != "-" {
		return errArgument
	}

	return nil
}

func bind(opts Options, run Runner, request *Request) func(*cobra.Command, []string) error {
	return func(cmd *cobra.Command, args []string) error {
		flags := cmd.Flags()

		request.Pipe = len(args) != 0
		if request.Pipe && flags.Changed("token-file") ||
			request.File == "" && flags.Changed("token-file") {
			return cli.FlagErrorFunc(cmd, errSource)
		}

		mode, err := opts.Output.Mode(opts.Process.Getenv, true)
		if err != nil {
			return cli.FlagErrorFunc(cmd, err)
		}

		request.Mode, request.Out = mode, cmd.OutOrStdout()

		request.Width = cli.TerminalWidth(request.Out)
		if !flags.Changed("key-in-file") {
			request.KeyInFile = strings.EqualFold(opts.Process.Getenv(keyInFileEnv), "true")
		}

		err = run(cmd.Context(), opts, *request)
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode}
		}

		return nil
	}
}

// Run confirms the destination before asking the state store to sign in.
func Run(ctx context.Context, opts Options, request Request) error {
	messages := advice{program: opts.Program, admin: opts.Admin, getenv: opts.Process.Getenv}

	err := opts.OutsideWorkload()
	if err != nil {
		return explain(messages, err)
	}

	if opts.DetectAgent != nil && opts.DetectAgent() {
		request.Mode.Agent = true
	}

	text, err := read(ctx, opts, &request)
	if err != nil {
		return err
	}

	join, ok := decode(text)
	if !ok {
		return invalidSignInString(opts, request)
	}

	err = agree(ctx, opts, request, join)
	if err != nil {
		return err
	}

	clientID, err := opts.AFID()
	if err != nil {
		return authfailure.Hinted("no-machine-id", authfailure.CleanText(err.Error())+
			". Initialize the machine ID, for example with systemd-machine-id-setup on Linux.",
			"systemd-machine-id-setup")
	}

	host, _ := opts.Hostname()
	made := false

	err = opts.SignIn(ctx, request.KeyInFile, func(
		ctx context.Context, key spiffe.Key, newKey bool,
	) (identity.LocalSignIn, error) {
		made = newKey

		return opts.Exchange(ctx, join, clientID, host, key)
	})
	if err != nil {
		return exchangeError(ctx, messages, err)
	}

	return writeResult(request, join, made)
}

func decode(text string) (joinstring.JoinString, bool) {
	join, err := joinstring.Parse(signInPrefix, text)
	if err != nil {
		return join, false
	}

	token := join.JoinToken.Reveal()

	redacted := !strings.Contains(join.Address, token) && !strings.Contains(join.TrustDomain, token)

	return join, redacted
}

func writeResult(request Request, join joinstring.JoinString, made bool) error {
	if request.Mode.Format == cli.ModeJSON {
		return cli.WriteJSON(request.Out, map[string]any{
			"schema_version": "v1",
			"address":        join.Address,
			"trust_domain":   join.TrustDomain,
			"new_key":        made,
		})
	}

	note := "Signed in.\n"
	if made {
		note += "Created a new private key for this sign-in.\n"
	}

	_, err := io.WriteString(request.Out, note)

	return errors.Join(err)
}

func read(ctx context.Context, opts Options, request *Request) (string, error) {
	if request.Pipe && cli.IsTerminal(opts.Process.Stdin) {
		command := opts.Program + " auth login"

		return "", authfailure.Hinted("terminal-stdin",
			"Run "+command+" to paste the string without showing it.", command)
	}

	hidden := !request.Pipe && request.File == ""
	if hidden || !request.Yes {
		return readAtTerminal(ctx, opts, request, hidden)
	}

	return readSource(opts, request)
}

func readAtTerminal(
	ctx context.Context,
	opts Options,
	request *Request,
	hidden bool,
) (string, error) {
	if request.Mode.Agent || request.Mode.Format != cli.ModeHuman ||
		opts.Process.Getenv("CI") != "" {
		return "", interactive(opts, *request)
	}

	keyboard, screen, err := opts.Terminal()
	if err != nil {
		return "", interactive(opts, *request)
	}

	defer func() { _, _ = keyboard.Close(), screen.Close() }()

	if !request.Yes {
		request.Width = cli.TerminalWidth(screen)
	}

	if hidden {
		return secret(ctx, opts, keyboard, screen)
	}

	return readSource(opts, request)
}

func readSource(opts Options, request *Request) (string, error) {
	var (
		text string
		err  error
	)

	if request.Pipe {
		text, err = tokeninput.ReadStdin(opts.Process.Stdin)
	} else {
		text, err = tokeninput.ReadFile(request.File)
	}

	if err == nil {
		return text, nil
	}

	return "", sourceError(opts, *request, err)
}

func sourceError(opts Options, request Request, err error) error {
	create := opts.Admin + " auth token create"

	if errors.Is(err, tokeninput.ErrInvalidUTF16) {
		source := "The piped sign-in string"
		if request.File != "" {
			source = "The file of --token-file"
		}

		return authfailure.Hinted("invalid-utf16",
			source+" starts as UTF-16 and isn't valid UTF-16. "+
				"Copy the whole sign-in string from "+create+".", create)
	}

	if request.Pipe {
		retry := opts.Program + " auth login - --yes"

		return authfailure.Hinted("stdin-unreadable",
			"Can't read the piped sign-in string from standard input. Run "+retry+" again.",
			retry)
	}

	retry := opts.Program + " auth login --token-file PATH"

	return authfailure.Hinted("token-file-unreadable",
		authfailure.CleanText(err.Error())+" Check the file and run "+retry+".", retry)
}

func invalidSignInString(opts Options, request Request) error {
	create := opts.Admin + " auth token create"
	prefix := ""

	switch {
	case request.File != "":
		prefix = "The file of --token-file doesn't hold a valid sign-in string. "
	case request.Pipe:
		prefix = "The piped input doesn't hold a valid sign-in string. "
	}

	return authfailure.Hinted("invalid-sign-in-string",
		prefix+"Copy the whole sign-in string from "+create+".", create)
}

func secret(ctx context.Context, opts Options, keyboard, screen *os.File) (string, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	session := cliprompt.New(keyboard, screen, func() { cancel(new(cli.CancelError)) })
	defer session.Close()

	const prompt = "Paste the sign-in string (it stays hidden).\n" +
		"Press Enter after pasting, or Ctrl+D when done: "

	value, err := session.Secret(ctx, prompt)

	switch {
	case errors.Is(err, cliprompt.ErrCanceled):
		return "", new(cli.CancelError)
	case errors.Is(err, cliprompt.ErrTooLong):
		create := opts.Admin + " auth token create"

		return "", authfailure.Hinted("sign-in-string-too-long",
			"The pasted sign-in string is too long. "+
				"Copy the whole sign-in string from "+create+".", create)
	default:
		return string(value), err
	}
}

func agree(ctx context.Context, opts Options, request Request, join joinstring.JoinString) error {
	server := cli.Field(request.Width, "Server", join.Address) +
		cli.Field(request.Width, "Trust domain", join.TrustDomain)

	if request.Yes {
		if request.Mode.Format == cli.ModeJSON {
			return nil
		}

		_, err := io.WriteString(request.Out, server)

		return errors.Join(err)
	}

	yes, err := opts.Ask(ctx, request.Mode,
		server+"\nSigning in lets af start, read, and stop runs and workloads\non this server.\n",
		"Sign in?")
	switch {
	case errors.Is(err, cliprompt.ErrInteractiveRequired):
		return interactive(opts, request)
	case err != nil:
		return err
	case !yes:
		return cli.NewCodeError("not-confirmed", "Sign-in canceled. The token is still unused.")
	default:
		return nil
	}
}

func interactive(opts Options, request Request) error {
	if request.File != "" {
		command := opts.Program + " auth login --token-file PATH --yes"

		return authfailure.Hinted("interactive-required",
			"Run "+opts.Program+" auth login at a terminal, or pass --token-file PATH --yes.",
			command)
	}

	command := opts.Program + " auth login - --yes"

	return authfailure.Hinted("interactive-required",
		"Run "+opts.Program+" auth login at a terminal, or pipe the string with - --yes.",
		command)
}
