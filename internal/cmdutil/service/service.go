// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package service builds the command that runs a long-running service.
package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/config"
	"go.tbhb.dev/afakt/internal/driver/service/host"
)

// The services, and the ports that they use by default.
const (
	Server     = "server"
	ServerPort = 8080
	Worker     = "worker"
	WorkerPort = 8081
)

const (
	tryOption  = "try"  // Only the server has it.
	nameOption = "name" // Only the worker has it.
)

// Runner runs a service with its configuration until ctx ends.
type Runner func(context.Context, *slog.Logger, config.Config) error

// Handler starts a service. It gets only the options that a person set, by name
// without dashes.
type Handler func(cmd *cobra.Command, options map[string]string) error

// Streams holds a command's output and its environment.
type Streams struct {
	Stdout, Stderr io.Writer
	LookupEnv      func(string) (string, bool)
}

// NewCmdStart builds the command use, which starts the service name.
func NewCmdStart(use, name string, handle Handler) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = use, "Start the afakt "+name
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	flags := cmd.Flags()
	flags.String("port", "", "Service port (0 chooses a free port)")
	flags.Bool("no-user-config", false, "Skip system and user config")

	options := make(map[string]string)

	names := []string{"temporal-address", "temporal-namespace", "postgres-url", "nats-url"}
	// Only the server takes a lock on the database.
	if name == Server {
		names = append(names, "postgres-direct-url")

		flags.Bool(tryOption, false, "Start on a copy of the database, and stop once ready")
	}

	if name == Worker {
		flags.String(
			nameOption, "", "Worker name (requires --temporal-address and --temporal-namespace)",
		)
	}

	for _, option := range names {
		env := "AFAKT_" + strings.ToUpper(strings.ReplaceAll(option, "-", "_"))
		usage := "--" + option + " (" + env + ")"

		if name == Worker && !strings.HasPrefix(option, "temporal-") {
			usage += ", ignored by the worker"
		}

		flags.Func(option, usage, func(value string) error {
			options[option] = value

			return config.CheckAddressFlag(option, value)
		})
	}

	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		for _, option := range []string{"port", "no-user-config", tryOption, nameOption} {
			if flags.Changed(option) {
				options[option] = flags.Lookup(option).Value.String()
			}
		}

		refusal := host.NamedWorkerRefusal()
		if refusal != nil && options[nameOption] != "" {
			return errors.Join(refusal)
		}

		return handle(cmd, options)
	}

	return cmd
}

// Configured returns a handler that reads the configuration and runs the
// service in this process. version is the version of the program.
func Configured(port uint16, version string, streams Streams, run Runner) Handler {
	return func(cmd *cobra.Command, options map[string]string) error {
		cfg, err := config.LoadFlags(options, streams.LookupEnv, port, streams.Stderr)
		if err != nil {
			return cmd.FlagErrorFunc()(cmd, err)
		}

		cfg.Version = version

		return run(cmd.Context(), slog.New(slog.NewJSONHandler(streams.Stderr, nil)), cfg)
	}
}

// ConfiguredServer is Configured for the server. With --try, it runs try instead
// of run.
func ConfiguredServer(version string, streams Streams, run, try Runner) Handler {
	handleRun := Configured(ServerPort, version, streams, run)
	handleTry := Configured(ServerPort, version, streams, try)

	return func(cmd *cobra.Command, options map[string]string) error {
		if options[tryOption] == "true" {
			return handleTry(cmd, options)
		}

		return handleRun(cmd, options)
	}
}

// Args returns the options as arguments, sorted by name.
func Args(options map[string]string) []string {
	args := make([]string, 0, len(options))
	for _, name := range slices.Sorted(maps.Keys(options)) {
		args = append(args, "--"+name+"="+options[name])
	}

	return args
}

// SafeError replaces the text of an error. cmdutil.Exit still finds the status
// and the format of the original.
type SafeError struct {
	Text string
	Err  error
}

func (e *SafeError) Error() string { return e.Text }
func (e *SafeError) Unwrap() error { return e.Err }

// Redact takes credentials out of the text of err, and keeps its exit status,
// format and hint.
func Redact(err error) error {
	if flag, ok := errors.AsType[*cmdutil.FlagError](err); ok {
		flag.Err = config.SafeFlagError(flag.Err)
	}

	// Exit writes only the message of a coded error, even from inside a SafeError.
	if _, coded := cmdutil.ErrorCode(err); err == nil || coded {
		return err
	}

	return &SafeError{Text: config.SafeFlagError(err).Error(), Err: err}
}

var errCompletion = errors.New("shell completion is unavailable")

// RefuseCompletion returns a usage error if args ask for shell completion. Cobra
// can skip leading flags and write completion errors directly to os.Stderr.
func RefuseCompletion(cmd *cobra.Command, args []string) error {
	if slices.Contains(args, cobra.ShellCompRequestCmd) ||
		slices.Contains(args, cobra.ShellCompNoDescRequestCmd) {
		return errors.Join(cmdutil.FlagErrorFunc(cmd, errCompletion))
	}

	return nil
}

// Main runs the program afakt-NAME, which is one service and has no commands. It
// returns the process status.
func Main(
	ctx context.Context,
	name, version string,
	args []string,
	streams Streams,
	handle Handler,
) int {
	cmd := NewCmdStart("afakt-"+name, name, handle)
	start := cmd.RunE
	showVersion := cmd.Flags().Bool("version", false, "Print the version")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *showVersion {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), version)

			return errors.Join(err)
		}

		return start(cmd, args)
	}
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetOut(streams.Stdout)
	cmd.SetErr(streams.Stderr)
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)
	cmd.SetArgs(append([]string{}, args...))

	err := RefuseCompletion(cmd, args)
	if err == nil {
		err = cmd.ExecuteContext(ctx)
	}

	var mode cmdutil.OutputMode

	return cmdutil.Exit(Redact(err), streams.Stderr, mode)
}
