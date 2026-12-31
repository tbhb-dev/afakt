// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package join hands the string that a server's operator pasted to the worker on this
// computer, once a person has agreed to it.
package join

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
)

const (
	// inputLimit is more than a join string can have, with the white space around it.
	inputLimit = 64 << 10
	// addressLimit is the most of an address that a person can check: https://, a host
	// name of 253 characters, and a port.
	addressLimit = 270
	// joinLimit is a minute more than the worker gives a join, so that its answer arrives.
	joinLimit = 7 * time.Minute
	// nameLength is the most that a worker's name can have.
	nameLength = 63

	// The byte order marks, which say how the text after them is encoded.
	markUTF8   = "\xef\xbb\xbf"
	markLittle = "\xff\xfe" // UTF-16.
	markBig    = "\xfe\xff" // UTF-16.

	unitSize = 2 // The bytes of a unit of UTF-16.
)

var (
	errArgument = errors.New("the only argument is -, which reads the string from " +
		"standard input; --token takes the string itself")
	errOneSource = errors.New("give the string in exactly one way: -, --token, or --token-file")
)

// flagTextError is what was wrong with a flag, without a string that came with it.
type flagTextError string

func (m flagTextError) Error() string { return string(m) }

// The errortype analyzer needs this to know how fs.PathError is used.
var _ error = (*fs.PathError)(nil)

// notInName is what a worker's name can't have.
var notInName = regexp.MustCompile(`[^a-z0-9-]+`)

// Worker is what the command asks the worker on this computer.
type Worker interface {
	// Join has the worker join the server of the string join under name.
	Join(ctx context.Context, join, name string) (workloads.WorkerServer, error)
}

// Options is what the command gets from its program.
type Options struct {
	// Connect finds the worker of dataDir, or of the environment if it's empty.
	Connect func(dataDir string) (Worker, error)
	// Ask shows text at the person's terminal and asks the question there.
	Ask            func(ctx context.Context, mode cli.OutputMode, text, question string) (bool, error)
	Stdin          io.Reader
	Hostname       func() (string, error)
	FolderVariable string
	// Process and Output say in which format an error is written, and whether to ask.
	Process cli.Process
	Output  *cli.OutputFlags
}

// Request is one request to join a server.
type Request struct {
	FromStdin bool // The string is on standard input.
	Token     string
	TokenFile string
	Name      string // The worker's name, or empty for the computer's.
	DataDir   string
	Yes       bool
	Mode      cli.OutputMode
	Out       io.Writer
}

// Runner joins a server.
type Runner func(context.Context, Options, Request) error

// NewCmdJoin constructs the join command.
func NewCmdJoin(opts Options, run Runner) *cobra.Command {
	var request Request

	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "join [-]", "Join this computer's worker to a server"
	cmd.Long = "Join the worker that runs on this computer to a server, with the string " +
		"that the server's operator got for it. Give the string in one of three ways: - " +
		"reads it from standard input, --token takes it on the command line, and " +
		"--token-file reads it from a file. Other programs on this computer can see " +
		"--token.\n\n" +
		"The command shows the server and its trust domain, and asks before it joins. " +
		"Whoever runs that server can then run virtual machines on this computer and use " +
		"its network. The answer comes from the terminal. Without one, the command does " +
		"nothing unless --yes says to join.\n\n" +
		"Exit status: 0 on success or help, 1 on failure or without a yes, 2 on an interrupt."
	cmd.Example = "  afakt worker join - < token.txt\n" +
		"  afakt worker join --token-file token.txt --name studio"
	cmd.Args = func(command *cobra.Command, args []string) error {
		// Never the argument itself, which can be the string.
		if len(args) > 1 || len(args) == 1 && args[0] != "-" {
			return cli.FlagErrorFunc(command, errArgument)
		}

		return nil
	}
	cmd.SetFlagErrorFunc(func(command *cobra.Command, err error) error {
		return cli.FlagErrorFunc(command, flagTextError(withoutString(err.Error())))
	})

	flags := cmd.Flags()
	flags.StringVar(&request.Token, "token", "", "The string to join with")
	flags.StringVar(&request.TokenFile, "token-file", "", "A file with the string to join with")
	flags.StringVar(&request.Name, "name", "", "The worker's name (default the computer's)")
	flags.BoolVar(&request.Yes, "yes", false, "Join without asking")
	flags.StringVar(&request.DataDir, "data-dir", "",
		"Absolute folder of the running worker ("+opts.FolderVariable+")")

	cmd.RunE = runE(opts, run, &request)

	return cmd
}

// runE finds where the string is, settles the output mode, and then runs run.
func runE(opts Options, run Runner, request *Request) func(*cobra.Command, []string) error {
	return func(command *cobra.Command, args []string) error {
		request.FromStdin = len(args) == 1
		ways := 0

		for _, given := range []bool{
			request.FromStdin, command.Flags().Changed("token"),
			command.Flags().Changed("token-file"),
		} {
			if given {
				ways++
			}
		}

		// Before the mode gets settled, because the program settles it for a usage error.
		if ways != 1 {
			return cli.FlagErrorFunc(command, errOneSource)
		}

		// Before anything is read or sent, so that wrong output flags stop the command.
		// As for a terminal, so that only a format that somebody asked for isn't human:
		// the question also comes while standard output goes to a file.
		mode, err := opts.Output.Mode(opts.Process.Getenv, true)
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		request.Mode, request.Out = mode, command.OutOrStdout()

		err = run(command.Context(), opts, *request)
		if err != nil {
			return &cli.ModeError{Err: err, Mode: mode}
		}

		return nil
	}
}

var joinString = regexp.MustCompile(`afakt_wt_[A-Za-z0-9_-]+`)

// withoutString takes any join string out of a message.
func withoutString(message string) string {
	return joinString.ReplaceAllString(message, "[secret]")
}

// Run reads the string, shows where it leads, and gives it to the worker after a yes.
func Run(ctx context.Context, opts Options, request Request) error {
	text, err := read(opts, request)
	if err != nil {
		return err
	}

	join, err := workloads.ParseJoinString(text)
	if err == nil && len(join.Address) > addressLimit {
		err = fmt.Errorf("%w: its address is too long", workloads.ErrInvalidJoinString)
	}

	if err != nil {
		// The reason names a part of the string, and has none of it.
		return cli.NewCodeError("invalid-join-string", "This "+err.Error()+
			". Copy the whole command that the server printed.")
	}

	name, err := workerName(opts, request.Name)
	if err != nil {
		return err
	}

	worker, err := opts.Connect(request.DataDir)
	if err != nil {
		return errors.Join(err)
	}

	err = agree(ctx, opts, request, join)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, joinLimit)
	defer cancel()

	_, err = worker.Join(ctx, text, name)
	if cli.Interrupted(err) {
		return &goingOnError{cause: err}
	}

	if err != nil {
		return failed(err, name)
	}

	_, err = fmt.Fprintf(request.Out, "Joined %s as %s.\n",
		cli.EscapeASCII(join.TrustDomain), name)

	return errors.Join(err)
}

// read returns the string from where the request says that it is.
func read(opts Options, request Request) (string, error) {
	switch {
	case request.FromStdin:
		data, err := io.ReadAll(io.LimitReader(opts.Stdin, inputLimit))
		if err != nil {
			return "", cli.NewCodeError("stdin-unreadable", "Can't read standard input.")
		}

		return unmarked(data)
	case request.TokenFile != "":
		data, err := readFile(request.TokenFile)
		if err != nil {
			// Without the path, which is the string if somebody took one flag for the other.
			reason := "it can't be read"
			if failure, ok := errors.AsType[*fs.PathError](err); ok {
				reason = failure.Err.Error()
			}

			return "", cli.NewCodeError("token-file-unreadable",
				"Can't read the file of --token-file: "+reason+".")
		}

		return unmarked(data)
	default:
		return strings.TrimSpace(request.Token), nil
	}
}

// unmarked returns the text of data, without the white space around it. Windows
// PowerShell 5.1 writes files with a byte order mark, and with > in UTF-16. The mark goes,
// and UTF-16 becomes UTF-8. Text without a mark stays as it is.
func unmarked(data []byte) (string, error) {
	var order binary.ByteOrder

	switch {
	case bytes.HasPrefix(data, []byte(markLittle)):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte(markBig)):
		order = binary.BigEndian
	default:
		return strings.TrimSpace(strings.TrimPrefix(string(data), markUTF8)), nil
	}

	data = data[len(markLittle):]
	units := make([]uint16, len(data)/unitSize)

	for i := range units {
		units[i] = order.Uint16(data[unitSize*i:])
	}

	// Decode puts [utf8.RuneError] for half of a pair, and no string has that.
	chars := utf16.Decode(units)
	if len(data)%unitSize != 0 || slices.Contains(chars, utf8.RuneError) {
		return "", cli.NewCodeError("invalid-join-string", "The string starts as UTF-16 "+
			"and isn't. Copy the whole command that the server printed.")
	}

	return strings.TrimSpace(string(chars)), nil
}

func readFile(path string) ([]byte, error) {
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, fmt.Errorf("open the file: %w", err)
	}

	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, inputLimit))
	if err != nil {
		return nil, fmt.Errorf("read the file: %w", err)
	}

	return data, nil
}

// workerName returns given, or the computer's name in the form that a worker's may have.
func workerName(opts Options, given string) (string, error) {
	if given != "" {
		if !workloads.ValidWorkerName(given) {
			return "", cli.NewCodeError("invalid-worker-name", "--name takes small letters, "+
				"digits and hyphens, up to 63, and starts with a letter.")
		}

		return given, nil
	}

	host, err := opts.Hostname()

	name := strings.TrimSuffix(strings.ToLower(strings.TrimSuffix(host, ".")), ".local")
	name = strings.TrimLeft(notInName.ReplaceAllString(name, "-"), "-0123456789")
	name = strings.TrimRight(name[:min(len(name), nameLength)], "-")

	if err != nil || !workloads.ValidWorkerName(name) {
		return "", cli.NewCodeError("worker-name-required", "This computer's name can't be "+
			"a worker's, so pass one with --name.")
	}

	return name, nil
}

// agree shows the server, and returns nil once the person has said yes to it, or has
// done so ahead with --yes.
func agree(
	ctx context.Context, opts Options, request Request, join workloads.JoinString,
) error {
	server := fmt.Sprintf("Server:        %s\nTrust domain:  %s\n",
		cli.EscapeASCII(join.Address), cli.EscapeASCII(join.TrustDomain))

	if request.Yes {
		_, err := io.WriteString(request.Out, server)

		return errors.Join(err)
	}

	yes, err := opts.Ask(ctx, request.Mode, server+"\nThis server can then run virtual "+
		"machines on this computer and use its network.\n", "Join it?")

	switch {
	case errors.Is(err, cliprompt.ErrInteractiveRequired):
		return cli.NewCodeError("interactive-required", "No person can answer at a terminal "+
			"here, so the worker didn't get the string. Run the command at a terminal, or "+
			"pass --yes to join without the question.")
	case err != nil:
		return errors.Join(err)
	case !yes:
		return cli.NewCodeError("not-confirmed", "Without a yes, the worker didn't get the "+
			"string.")
	}

	return nil
}

// goingOnError is an interrupt while the worker joins. Its message says that the worker
// goes on, so that the one diagnostic has it, also as JSON.
type goingOnError struct{ cause error }

func (*goingOnError) Error() string {
	return "The worker goes on with the join. Run the command again later to see if it " +
		"has joined."
}

func (e *goingOnError) Unwrap() error { return e.cause }

// failed says why the worker didn't join, and what to do about it.
func failed(err error, name string) error {
	if missing, ok := errors.AsType[*workloads.NoWorkerError](err); ok {
		return cli.NewCodeError("no-worker", "No worker runs with the folder "+
			missing.Folder+". Start it with afakt worker start, and run this command again. "+
			"The token still works until it ends.")
	}

	if has, ok := errors.AsType[*workloads.WorkerHasServerError](err); ok {
		return cli.NewCodeError("worker-has-server", "The worker has a server already, "+
			cli.EscapeASCII(has.Server.Address)+" of the trust domain "+
			cli.EscapeASCII(has.Server.TrustDomain)+", and keeps it.")
	}

	if used, ok := errors.AsType[*workloads.WorkerTokenUsedError](err); ok {
		return cli.NewCodeError("worker-token-used", "Another worker has used the token "+
			cli.EscapeASCII(used.TokenID)+", so somebody else may have been first. On the "+
			"server's computer, afakt worker token list shows which worker it was, and "+
			"afakt worker remove ends that one.")
	}

	for _, known := range refusals(name) {
		if errors.Is(err, known.cause) {
			return cli.NewCodeError(known.code, known.message)
		}
	}

	return errors.Join(err)
}

// refusal is a reason why a worker didn't join, and what the command says about it.
type refusal struct {
	cause         error
	code, message string
}

// refusals is what the command says for a worker that was to have the name name.
func refusals(name string) []refusal {
	return []refusal{
		{
			workloads.ErrWorkerWrongServer, "wrong-server",
			"The server at the address isn't the one of the string, so the worker didn't " +
				"send it the token.",
		},
		{
			workloads.ErrNameInUse, "name-in-use",
			"Another worker has the name " + name + ". Pick one with --name, and run the " +
				"command again. The token still works.",
		},
		{
			workloads.ErrWorkerTokenEnded, "worker-token-ended",
			"The token has ended. Get a new command on the server's computer with: " +
				"afakt worker token create",
		},
		{
			workloads.ErrWorkerNoKeyStore, "no-key-store",
			"The worker found no store for its key, as after a logon over SSH on Windows. " +
				"Start the worker with --key-in-file or AFAKT_NEXT_WORKER_KEY_IN_FILE=true, " +
				"which keeps the key as a file in its folder, and run the command again. " +
				"The token still works.",
		},
		{
			workloads.ErrWorkerKeychain, "keychain-unavailable",
			"The keychain of the worker's computer doesn't answer, so the worker didn't " +
				"join. Unlock it, and run the command again. The token still works.",
		},
		{
			workloads.ErrWorkerServerAway, "server-unavailable",
			"The worker got no answer from the server. Check that it runs and that this " +
				"computer can reach it, and run the command again. The token works until it " +
				"ends.",
		},
		{
			workloads.ErrInvalidJoinString, "invalid-join-string",
			"The worker can't use this string. Copy the whole command that the server printed.",
		},
	}
}
