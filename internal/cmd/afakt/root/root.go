// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package root constructs the afakt command tree.
package root

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	configcmd "go.tbhb.dev/afakt/internal/cmd/afakt/config"
	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/server"
	"go.tbhb.dev/afakt/internal/cmd/afakt/version"
	"go.tbhb.dev/afakt/internal/cmd/afakt/worker"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/config"
)

// NewCmdRoot builds the service command tree.
func NewCmdRoot(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "afakt", "Run afakt services"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	showVersion := cmd.Flags().Bool("version", false, "Print the afakt version")
	cmd.RunE = func(c *cobra.Command, _ []string) error {
		if *showVersion {
			return version.Run(c.OutOrStdout(), deps.Version)
		}

		return c.Help()
	}
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetOut(deps.Stdout)
	cmd.SetErr(deps.Stderr)
	cmd.SetFlagErrorFunc(cmdutil.FlagErrorFunc)
	cmd.CompletionOptions.DisableDefaultCmd = true
	help := new(cobra.Command)
	help.Hidden = true
	cmd.SetHelpCommand(help)

	cmd.AddCommand(server.NewCmdServer(deps))
	cmd.AddCommand(worker.NewCmdWorker(deps))
	cmd.AddCommand(configcmd.NewCmdConfig(deps))
	cmd.AddCommand(workload.NewCmdWorkload(deps))
	cmd.AddCommand(version.NewCmdVersion(deps, version.Run))

	return cmd
}

var errCompletion = errors.New("shell completion is unavailable")

// Execute takes credentials out of an error before it reports it, and keeps its
// exit status, format and hint.
func Execute(ctx context.Context, cmd *cobra.Command, args []string) int {
	var mode cmdutil.OutputMode

	request := completionArgs(args)

	// Cobra can skip leading flags and write completion errors directly to os.Stderr.
	if len(args) > 0 && args[0] != "server" && args[0] != "worker" &&
		(slices.Contains(request, cobra.ShellCompRequestCmd) || slices.Contains(request, cobra.ShellCompNoDescRequestCmd)) {
		return cmdutil.Exit(cmdutil.FlagErrorFunc(cmd, errCompletion), cmd.ErrOrStderr(), mode)
	}

	cmd.SetArgs(append([]string{}, args...))

	ran, err := cmd.ExecuteContextC(ctx)

	return cmdutil.Exit(printable(ran, err), cmd.ErrOrStderr(), mode)
}

// safeError replaces the text of an error. Exit still finds the status and the
// format of the original.
type safeError struct {
	text string
	err  error
}

func (e *safeError) Error() string { return e.text }
func (e *safeError) Unwrap() error { return e.err }

// printable takes credentials out of the text of err.
func printable(ran *cobra.Command, err error) error {
	flag, usage := errors.AsType[*cmdutil.FlagError](err)
	if usage {
		flag.Err = config.SafeFlagError(flag.Err)
	}

	// Exit writes only the message of a coded error, even from inside a safeError.
	if _, coded := cmdutil.ErrorCode(err); err == nil || coded {
		return err
	}

	text := cutURLs(err.Error())
	if usage || service(ran) {
		text = config.SafeFlagError(err).Error()
	}

	return &safeError{text: text, err: err}
}

// service reports whether ran belongs to the server or the worker. The root
// command counts too, because it doesn't tell which command was meant.
func service(ran *cobra.Command) bool {
	path := strings.Fields(ran.CommandPath())

	return len(path) < 2 || path[1] == "server" || path[1] == "worker"
}

var (
	// A URL ends at a space. The punctuation before that belongs to the sentence.
	urls = regexp.MustCompile(`(\w*)://(\S*?)(["'):;,.\]]*(?:\s|$))`)
	// An address can have a user and a query, and an image can have a digest.
	// Any other at sign can be part of a password that nobody escaped.
	clearAddress = regexp.MustCompile(`^(?:[^/?#@]*@)?([^?#@]*(?:@sha\d+:[^?#@]*)?)(?:[?#][^@]*)?$`)
)

// cutURLs removes the user, the password, the query and the fragment of each URL.
// It hides the whole address when it can't tell where the password ends.
func cutURLs(text string) string {
	return urls.ReplaceAllStringFunc(text, func(match string) string {
		found := urls.FindStringSubmatch(match)
		scheme, address, end := found[1], found[2], found[3]

		if scheme == "file" && !strings.Contains(address, "://") {
			return match
		}

		if kept := clearAddress.FindStringSubmatch(address); kept != nil {
			return scheme + "://" + kept[1] + end
		}

		return scheme + "://[hidden]" + end
	})
}

// Guest arguments after the separator are passed through unchanged.
func completionArgs(args []string) []string {
	if len(args) > 1 && args[0] == "workload" &&
		slices.Contains([]string{"create", "exec", "run"}, args[1]) {
		if dash := slices.Index(args, "--"); dash >= 0 {
			return args[:dash]
		}
	}

	return args
}
