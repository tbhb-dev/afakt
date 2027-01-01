// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package checkcommand answers shell hooks for Claude Code and Codex.
package checkcommand

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	block = 2
	limit = 5 * time.Second
)

var (
	errInput   = errors.New("expected a hook call for a shell command on standard input")
	errTimeout = errors.New("command check timed out after 5 seconds")
)

// Options is what the command gets from its program.
type Options struct {
	Process cli.Process
	// Refused returns the first call that the list doesn't allow, or an empty string.
	Refused func(list, text string) (string, error)
	// LogRefusal appends a line to the workload's log.
	LogRefusal func(line string)
}

// Runner answers one hook call.
type Runner func(context.Context, Options, io.Reader, io.Writer) error

// NewCmdCheckCommand constructs the hook command.
func NewCmdCheckCommand(opts Options, run Runner) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check-command", "Check every Bash command against a list"
	cmd.Long = cmd.Short + ". Exit 0 for silence or a JSON denial, and 2 to block on error" +
		" or after 5 seconds."
	cmd.Example = `  echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"cat a"}}' |
    AFAKT_ALLOWED_COMMANDS='[{"command":"cat"}]' af agent check-command`
	cmd.Args = cli.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		err := run(command.Context(), opts, command.InOrStdin(), command.OutOrStdout())
		if err != nil {
			return cli.ChildExit(block, cli.NewCodeError("check-failed", err.Error()))
		}

		return nil
	}

	return cmd
}

// Run reads the hook call and writes a denial, within 5 seconds.
//
// Even opening the log can block. The process exits without waiting for
// the worker, and a late answer never blocks the worker on the send.
func Run(ctx context.Context, opts Options, input io.Reader, out io.Writer) error {
	done := make(chan error, 1)

	go func() { done <- opts.answer(input, out) }()

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return new(cli.CancelError)
	case <-time.After(limit):
		return errTimeout
	}
}

func (opts Options) answer(input io.Reader, out io.Writer) error {
	event, refused, err := opts.check(input)
	if err != nil || refused == "" {
		return err
	}

	reason := "af: refused: " + cli.Escape(refused)
	opts.LogRefusal(reason + "\n")

	return cli.WriteJSON(out, map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName": event, "permissionDecision": "deny", "permissionDecisionReason": reason,
	}})
}

func (opts Options) check(input io.Reader) (string, string, error) {
	var call map[string]any

	data, err := io.ReadAll(input)
	if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &call) != nil {
		return "", "", errInput
	}

	event, _ := call["hook_event_name"].(string)
	name, _ := call["tool_name"].(string)
	tool, _ := call["tool_input"].(map[string]any)
	text, found := tool["command"].(string)

	if !slices.Contains([]string{"PreToolUse", "PreSkillShellCommand"}, event) || name == "" ||
		name == "Bash" && !found {
		return "", "", errInput
	}

	refused, err := opts.Refused(opts.Process.Getenv("AFAKT_ALLOWED_COMMANDS"), text)
	if err == nil && name != "Bash" {
		refused = name
	}

	return event, refused, err
}
