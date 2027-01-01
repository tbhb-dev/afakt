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

	"go.tbhb.dev/afakt/internal/modules/identity"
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
	cmd.SetFlagErrorFunc(func(cmd *cobra.Command, _ error) error {
		return cli.FlagErrorFunc(cmd, errFlag)
	})

	flags := cmd.Flags()
	flags.StringVar(&request.File, "token-file", "", "Read the string from a file")
	flags.BoolVar(&request.KeyInFile, "key-in-file", false, "Keep the private key in a file")
	flags.BoolVar(&request.Yes, "yes", false, "Sign in without asking")

	cmd.RunE = bind(opts, run, &request)

	return cmd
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
		return cli.NewCodeError("invalid-sign-in-string",
			"Copy the whole sign-in string from "+opts.Admin+" auth token create.")
	}

	err = agree(ctx, opts, request, join)
	if err != nil {
		return err
	}

	clientID, err := opts.AFID()
	if err != nil {
		return cli.NewCodeError("no-machine-id", cli.Escape(err.Error())+
			". Initialize the machine ID, for example with systemd-machine-id-setup on Linux.")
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
			"address": join.Address, "trustDomain": join.TrustDomain, "newKey": made,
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
		return "", cli.NewCodeError("terminal-stdin",
			"Run "+opts.Program+" auth login to paste the string without showing it.")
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
		return "", interactive(opts)
	}

	keyboard, screen, err := opts.Terminal()
	if err != nil {
		return "", interactive(opts)
	}

	defer func() { _, _ = keyboard.Close(), screen.Close() }()

	if !request.Yes {
		request.Width = cli.TerminalWidth(screen)
	}

	if hidden {
		return secret(ctx, keyboard, screen)
	}

	return readSource(opts, request)
}

func readSource(opts Options, request *Request) (string, error) {
	if request.Pipe {
		return tokeninput.ReadStdin(opts.Process.Stdin)
	}

	return tokeninput.ReadFile(request.File)
}

func secret(ctx context.Context, keyboard, screen *os.File) (string, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	session := cliprompt.New(keyboard, screen, func() { cancel(new(cli.CancelError)) })
	defer session.Close()

	value, err := session.Secret(ctx, "Paste the sign-in string, then press Ctrl+D.")
	if errors.Is(err, cliprompt.ErrCanceled) {
		return "", new(cli.CancelError)
	}

	return string(value), err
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
		return interactive(opts)
	case err != nil:
		return err
	case !yes:
		return cli.NewCodeError("not-confirmed", "Sign-in canceled. The token is still unused.")
	default:
		return nil
	}
}

func interactive(opts Options) error {
	return cli.NewCodeError("interactive-required",
		"Run "+opts.Program+" auth login at a terminal, or pipe the string with - --yes.")
}
