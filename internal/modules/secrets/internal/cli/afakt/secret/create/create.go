// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package create stores a new secret on the server.
package create

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http/httptrace"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/api/secrets/v1/data"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/common"
	"go.tbhb.dev/afakt/sdk/go/secrets"
)

const (
	// maxValue is how long a value can be. The server takes no more.
	maxValue = 32 << 10
	// createLimit is what the API asks a client to give a new secret, whose check with
	// its vendor takes a while.
	createLimit = 3*time.Minute + 15*time.Second
	// claudeKind is the type whose value claude can show on two lines.
	claudeKind = "claude-code-oauth-token"
	// lineEnding is the longest end of a line, which piped input can have after the value.
	lineEnding = len("\r\n")
)

// namePattern is the form of a name that the server takes. A name of another form can be
// a value in the wrong place, so no message repeats one.
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)

var (
	errArguments = errors.New("give TYPE and NAME, and nothing more. The value never goes " +
		"on the command line: the command asks for it, or reads standard input")
	errType = errors.New("secret create doesn't take that type")
)

// Server is what the command asks the server. The client of the API group secrets has it.
type Server interface {
	CreateSecretWithResponse(ctx context.Context, params *secrets.CreateSecretParams,
		body secrets.CreateSecretJSONRequestBody, editors ...secrets.RequestEditorFn,
	) (*secrets.CreateSecretResponse, error)
}

// Prompter asks a person for a value, and shows nothing of it.
type Prompter interface {
	Secret(ctx context.Context, prompt string) (cliprompt.SecretValue, error)
}

// Options is what the command gets from its program.
type Options struct {
	Client func() (*sdk.Client, error) // The server's, once the flags are parsed.
	// Invocation returns the start of a command line that runs afakt against the same server.
	Invocation func() string
	// WorkloadInvocation returns the start of a command line that runs af against the same server.
	WorkloadInvocation func() string
	Process            cli.Process
	Output             *cli.OutputFlags
	Prompter           Prompter
}

// Request is one new secret.
type Request struct {
	Type, Name string
	// Invocation starts a recommended afakt command line: the program and the server's socket.
	Invocation string
	// WorkloadInvocation starts a recommended af command line: the program and the server's socket.
	WorkloadInvocation string
	Field              string // The one field of the data of the type.
	Format             string // Of the output.
	Stdin              io.Reader
	Out, ErrOut        io.Writer
	Prompter           Prompter // It's nil if the command may ask no questions.
}

// Runner stores a secret and writes its name.
type Runner func(context.Context, Server, Request) error

// NewCmdCreate constructs the create command.
func NewCmdCreate(opts Options, run Runner) *cobra.Command {
	fields := oneField(data.Schemas)
	types := strings.Join(slices.Sorted(maps.Keys(fields)), ", ")

	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "create TYPE NAME", "Store a secret"
	cmd.Long = "Store a new secret on the server, and print its name. The value comes from a " +
		"hidden prompt at a terminal, and otherwise from standard input. It never comes from " +
		"an argument, a flag, or an environment variable.\n\nA value with several lines, such " +
		"as an SSH key, has to come through standard input, because the prompt drops line " +
		"breaks.\n\nTypes: " + types + "\n\n" +
		"Exit status: 0 on success or help, 1 on failure, 2 on an interrupt."
	cmd.Example = "  afakt secret create github-token work\n" +
		"  afakt secret create claude-code-oauth-token primary < token.txt"
	cmd.Args = cli.WrapArgs(func(_ *cobra.Command, args []string) error {
		const positional = 2 // The type and the name.

		// Cobra's own message could repeat what someone typed as a third argument.
		if len(args) != positional {
			return errArguments
		}

		return nil
	})

	cmd.RunE = func(command *cobra.Command, args []string) error {
		field, known := fields[args[0]]
		if !known {
			// The argument isn't repeated: someone can have typed a value in its place.
			return cli.FlagErrorFunc(command, fmt.Errorf("%w. It takes: %s", errType, types))
		}

		mode, err := opts.Process.ReadOutput(opts.Output, command.OutOrStdout())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request := Request{
			Type: args[0], Name: args[1], Field: field, Format: mode.Format,
			Stdin: command.InOrStdin(), Out: command.OutOrStdout(), ErrOut: command.ErrOrStderr(),
			Prompter: nil, Invocation: opts.Invocation(),
			WorkloadInvocation: opts.WorkloadInvocation(),
		}

		if opts.mayAsk(request) {
			request.Prompter = opts.Prompter
		}

		err = opts.send(command.Context(), run, request)
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode.OutputMode}
		}

		return nil
	}

	return cmd
}

// mayAsk says whether a person can be asked for the value.
func (opts Options) mayAsk(request Request) bool {
	// Where the result goes makes no difference: a person can capture the name.
	mode, err := opts.Output.Mode(opts.Process.Getenv, true)

	return err == nil && mode.Format == cli.ModeHuman &&
		opts.Output.Interactive(request.Stdin, request.ErrOut, opts.Process.Getenv)
}

func (opts Options) send(ctx context.Context, run Runner, request Request) error {
	client, err := opts.Client()
	if err != nil {
		return errors.Join(err)
	}

	server, err := secrets.NewClientWithResponses(client.URL(), secrets.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("make the client of secrets: %w", err)
	}

	return run(ctx, server, request)
}

// Run asks the server whether it can save the secret, and only then reads the value,
// stores it, and writes the new secret's name.
func Run(ctx context.Context, server Server, request Request) error {
	err := prepare(ctx, server, request)
	if err != nil {
		return err
	}

	value, err := read(ctx, request)
	if err != nil {
		return err
	}

	encoded, err := json.Marshal(map[string]string{request.Field: string(value)})
	if err != nil {
		return fmt.Errorf("encode the value: %w", err)
	}

	hidden := common.HiddenJSON(encoded)

	ctx, cancel := context.WithTimeout(ctx, createLimit)
	defer cancel()

	// Whether a connection opened tells if the server can have the value.
	var connected atomic.Bool

	trace := new(httptrace.ClientTrace)
	trace.GotConn = func(httptrace.GotConnInfo) { connected.Store(true) }

	response, err := server.CreateSecretWithResponse(
		httptrace.WithClientTrace(ctx, trace), nil, secrets.NewSecret{
			Name: request.Name, Type: request.Type, Data: &hidden, SkipCheck: nil,
		},
	)
	if err != nil {
		return unstored(request, err, connected.Load())
	}

	created := response.JSON201
	if created == nil {
		return serverfailure.AnswerError()
	}

	if request.Format == cli.ModeJSON {
		return errors.Join(cli.WriteJSON(request.Out,
			map[string]any{"schema_version": "v1", "secret": created}))
	}

	_, err = fmt.Fprintln(request.Out, cli.Escape(created.Name))

	return errors.Join(err)
}

// prepare makes the dry run of a new secret, which has no value, so that nobody types
// or pipes one that the server can't save.
func prepare(ctx context.Context, server Server, request Request) error {
	ctx, cancel := context.WithTimeout(ctx, createLimit)
	defer cancel()

	dryRun := true

	response, err := server.CreateSecretWithResponse(
		ctx, &secrets.CreateSecretParams{DryRun: &dryRun},
		secrets.NewSecret{Name: request.Name, Type: request.Type, Data: nil, SkipCheck: nil},
	)

	switch {
	case serverfailure.Unreadable(err):
		return serverfailure.AnswerError()
	case err != nil:
		// No request had the value, whether or not one reached the server.
		return unstored(request, err, false)
	case response.JSON200 == nil:
		return serverfailure.AnswerError()
	}

	return nil
}

// signInError says what became of a value that the server never answered for.
type signInError struct {
	message, command string
	cause            error // It has the exit status.
}

func (e *signInError) Error() string { return e.message }

// Hint is the command that goes on from here.
func (e *signInError) Hint() string  { return e.command }
func (e *signInError) Unwrap() error { return e.cause }

// unstored reports a failed request for a new secret. connected says whether it reached a
// server.
func unstored(request Request, err error, connected bool) error {
	if _, answered := errors.AsType[*sdk.Error](err); answered {
		return serverfailure.ServerError(err)
	}

	interrupted := errors.Is(err, context.Canceled)
	if _, canceled := errors.AsType[*cli.CancelError](err); canceled {
		interrupted = true
	}

	code, message, command := "server-unreachable", "The server didn't get the value, "+
		"so it isn't stored.", ""
	coded := cli.NewCodeError

	switch {
	case connected:
		code = "unknown-result"
		answer := "The server gave no answer"

		if serverfailure.Unreadable(err) {
			answer, coded = "The server's answer can't be read", serverfailure.UnreadError
		}

		message, command = maybeStored(request, answer)
	case !interrupted:
		message += " " + err.Error()
	}

	cause := err
	if !interrupted {
		cause = coded(code, message)
	}

	return &signInError{message: message, command: command, cause: cause}
}

// maybeStored says that the server may have the value, after what became of its answer,
// and returns the command that uses the secret, or else the one that tells whether it's
// there.
func maybeStored(request Request, answer string) (string, string) {
	name := request.Name
	if !namePattern.MatchString(name) {
		name = "NAME"
	}

	providers := map[string]string{
		"agy-login": "agy", "anthropic-api-key": "anthropic-api",
		claudeKind: "claude-code", "codex-login": "codex",
		"gemini-api-key": "gemini-api", "openai-api-key": "openai-api",
	}
	again := request.Invocation + " secret create " + request.Type + " " + name

	var command string

	switch provider, forModels := providers[request.Type]; {
	case forModels:
		command = request.Invocation + " llm profile create " + provider + " " + name +
			" --secret " + name
	case request.Type == "github-token":
		command = request.WorkloadInvocation + " workload create --image IMAGE --github-token " + name
	}

	message := answer + ", so it may have the value, as the secret " + name + ". "

	// Each command ends its message, so that a copy of it has no period.
	if command == "" {
		return message + "To see whether it does, run this again, which answers secret-exists " +
			"if the secret is there: " + again, again
	}

	return message + "If it has no such secret, run " + again + " once more. When the " +
		"server runs, use the secret: " + command, command
}

// read returns the value from the prompt, or else from standard input. Nothing that it
// returns as an error has any of the value.
func read(ctx context.Context, request Request) ([]byte, error) {
	source := piped
	if request.Prompter != nil {
		source = asked
	}

	value, err := source(ctx, request)
	if err != nil {
		return nil, err
	}

	if request.Type == claudeKind {
		value = bytes.Join(bytes.FieldsFunc(value, func(char rune) bool {
			return strings.ContainsRune(" \r\n", char)
		}), nil)
	}

	switch {
	case len(value) == 0:
		return nil, cli.NewCodeError("value-missing", "The value is empty, so nothing is stored.")
	case len(value) > maxValue:
		return nil, tooLarge()
	case !utf8.Valid(value):
		// An encoder would replace such a byte, and the value has to stay as it is.
		return nil, cli.NewCodeError("value-invalid",
			"The value isn't UTF-8 text, so nothing is stored.")
	}

	return value, nil
}

func tooLarge() error {
	return cli.NewCodeError("secret-too-large", "The input is over 32 KiB.")
}

// asked returns what a person pastes at the hidden prompt.
func asked(ctx context.Context, request Request) ([]byte, error) {
	typed, err := request.Prompter.Secret(ctx, "Paste the value of the new "+request.Type+
		" secret (it stays hidden; press Enter after pasting, or Ctrl+D when done): ")

	switch {
	case errors.Is(err, cliprompt.ErrCanceled):
		return nil, new(cli.CancelError)
	case errors.Is(err, cliprompt.ErrTooLong):
		return nil, tooLarge()
	case err != nil:
		return nil, errors.Join(err)
	}

	_, err = fmt.Fprintln(request.ErrOut, "Got the value, so don't paste it again. The server "+
		"may check it with its vendor, which can take 2 minutes.")

	return bytes.TrimSpace(typed), errors.Join(err)
}

// piped returns standard input. A value of one line loses its line ending, which a shell or
// an editor added. One of several lines is a file, and stays whole.
func piped(ctx context.Context, request Request) ([]byte, error) {
	if cli.IsTerminal(request.Stdin) {
		return nil, cli.NewCodeError("interactive-required", "No hidden prompt can run here, "+
			"and a terminal would show the value. Pipe it in, or redirect a file: "+
			"afakt secret create "+request.Type+" NAME < FILE")
	}

	var (
		input []byte
		err   error
	)

	done := make(chan struct{})

	// A read can't be interrupted, so the command stops waiting for it.
	go func() {
		defer close(done)

		// Two more bytes for a line ending, and one to tell that there's too much.
		input, err = io.ReadAll(io.LimitReader(request.Stdin, int64(maxValue+lineEnding+1)))
	}()

	select {
	case <-ctx.Done():
	case <-done:
	}

	// An interrupt can also end what writes the input, which then has only a part.
	if ctx.Err() != nil {
		return nil, fmt.Errorf("read standard input: %w", context.Cause(ctx))
	}

	if err != nil {
		return nil, fmt.Errorf("read standard input: %w", err)
	}

	line := bytes.TrimSuffix(bytes.TrimSuffix(input, []byte("\n")), []byte("\r"))
	if bytes.ContainsAny(line, "\r\n") {
		return input, nil
	}

	return line, nil
}

// oneField returns, for each type whose data is exactly one string, the name of that
// field. The files of schemas are named after the types.
func oneField(schemas fs.FS) map[string]string {
	found := map[string]string{}
	names, _ := fs.Glob(schemas, "*.json")

	for _, name := range names {
		var file map[string]json.RawMessage

		var defs map[string]struct {
			Required   []string `json:"required"`
			Properties map[string]struct {
				Type string `json:"type"`
			} `json:"properties"`
		}

		text, err := fs.ReadFile(schemas, name)
		if err != nil || json.Unmarshal(text, &file) != nil ||
			json.Unmarshal(file["$defs"], &defs) != nil || len(defs) != 1 {
			continue
		}

		for _, schema := range defs {
			if len(schema.Required) == 1 && schema.Properties[schema.Required[0]].Type == "string" {
				found[strings.TrimSuffix(name, ".json")] = schema.Required[0]
			}
		}
	}

	return found
}
