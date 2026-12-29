// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package checkcommand answers shell hooks for Claude Code and Codex.
package checkcommand

import (
	"encoding/json"
	"errors"
	"io"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	block = 2
	limit = 5 * time.Second
)

var (
	errInput   = errors.New("expected a hook call for a shell command on standard input")
	errTimeout = errors.New("command check timed out after 5 seconds")
)

// NewCmdCheckCommand constructs the hook command.
func NewCmdCheckCommand(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check-command", "Check every Bash command against a list"
	cmd.Long = cmd.Short + ". Exit 0 for silence or a JSON denial, and 2 to block on error" +
		" or after 5 seconds."
	cmd.Example = `  echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"cat a"}}' |
    AFAKT_ALLOWED_COMMANDS='[{"command":"cat"}]' af agent check-command`
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		err := run(deps, command.InOrStdin(), command.Context().Done())
		if err != nil {
			return cmdutil.ChildExit(block, cmdutil.NewCodeError("check-failed", err.Error()))
		}

		return nil
	}

	return cmd
}

// Even opening the log can block. The process exits without waiting for
// the worker, and a late answer never blocks the worker on the send.
func run(deps factory.Factory, input io.Reader, cancelled <-chan struct{}) error {
	done := make(chan error, 1)

	go func() { done <- answer(deps, input) }()

	select {
	case err := <-done:
		return err
	case <-cancelled:
		return &cmdutil.CancelError{}
	case <-time.After(limit):
		return errTimeout
	}
}

func answer(deps factory.Factory, input io.Reader) error {
	event, refused, err := check(deps, input)
	if err != nil || refused == "" {
		return err
	}

	reason := "af: refused: " + cmdutil.Escape(refused)
	deps.LogRefusal(reason + "\n")

	return cmdutil.WriteJSON(deps.Stdout, map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName": event, "permissionDecision": "deny", "permissionDecisionReason": reason,
	}})
}

func check(deps factory.Factory, input io.Reader) (string, string, error) {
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

	refused, err := deps.Refused(deps.Getenv("AFAKT_ALLOWED_COMMANDS"), text)
	if err == nil && name != "Bash" {
		refused = name
	}

	return event, refused, err
}
