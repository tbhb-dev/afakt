// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package checkcommand answers shell hooks for Claude Code and Codex.
package checkcommand

import (
	"encoding/json"
	"errors"
	"io"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const (
	block  = 2
	failed = "check-failed"
)

var errInput = errors.New("expected a hook call for a shell command on standard input")

type answer struct {
	event, refused string
	err            error
}

// NewCmdCheckCommand constructs the hook command.
func NewCmdCheckCommand(deps factory.Factory) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "check-command"
	cmd.Short = "Check every Bash command against a list"
	cmd.Long = cmd.Short + ". Exit 0 for silence or a JSON denial, and 2 to block on error."
	cmd.Example = `  echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"cat a"}}' |
    AFAKT_ALLOWED_COMMANDS='[{"command":"cat"}]' af agent check-command`
	cmd.Args = func(command *cobra.Command, args []string) error {
		return blocked("usage", cobra.NoArgs(command, args))
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return blocked("usage", err) })
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		return blocked(failed, reply(deps, check(deps, command.InOrStdin())))
	}

	return cmd
}

func blocked(code string, err error) error {
	if err == nil {
		return nil
	}

	return cmdutil.ChildExit(block, cmdutil.NewCodeError(code, err.Error()))
}

func reply(deps factory.Factory, result answer) error {
	if result.err != nil || result.refused == "" {
		return result.err
	}

	reason := "af: refused: " + cmdutil.Escape(result.refused)
	deps.LogRefusal(reason + "\n")

	return cmdutil.WriteJSON(deps.Stdout, map[string]any{"hookSpecificOutput": map[string]string{
		"hookEventName":            result.event,
		"permissionDecision":       "deny",
		"permissionDecisionReason": reason,
	}})
}

func check(deps factory.Factory, input io.Reader) answer {
	var call map[string]any

	data, err := io.ReadAll(input)
	if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &call) != nil {
		return answer{event: "", refused: "", err: errInput}
	}

	event, _ := call["hook_event_name"].(string)
	name, _ := call["tool_name"].(string)
	tool, _ := call["tool_input"].(map[string]any)
	text, found := tool["command"].(string)

	if event != "PreToolUse" && event != "PreSkillShellCommand" || name == "" ||
		name == "Bash" && !found {
		return answer{event: "", refused: "", err: errInput}
	}

	refused, err := deps.Refused(deps.Getenv("AFAKT_ALLOWED_COMMANDS"), text)
	if err == nil && name != "Bash" {
		refused = name
	}

	return answer{event: event, refused: refused, err: err}
}
