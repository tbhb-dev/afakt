// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package checkcommand answers shell hooks for Claude Code and Codex.
package checkcommand

import (
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/agent"
)

const block = 2

var (
	errUsage = errors.New("give --hook claude or --hook codex and --list FILE")
	errInput = errors.New("expected a Bash hook on standard input")
)

// NewCmdCheckCommand constructs the hook command.
func NewCmdCheckCommand(deps factory.Factory, refusal func(string, string) string) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use = "check-command --hook NAME --list FILE"
	cmd.Short = "Check every Bash command against a list"
	cmd.Long = cmd.Short + ". Exit 0 for silence or a JSON denial, and 2 to block on error."
	cmd.Example = `  echo '{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"cat a"}}' |
    af agent check-command --hook codex --list commands.json`
	hook := cmd.Flags().String("hook", "", "Harness (claude or codex)")
	list := cmd.Flags().String("list", "", "JSON file of allowed commands")
	cmd.SetFlagErrorFunc(usage)
	cmd.RunE = func(command *cobra.Command, args []string) error {
		if len(args) != 0 || *list == "" || (*hook != agent.Claude && *hook != agent.Codex) {
			return usage(command, errUsage)
		}

		event, text := read(command.InOrStdin())
		if event != "PreToolUse" && (event != "PreSkillShellCommand" || *hook != agent.Claude) {
			return usage(command, errInput)
		}

		reason := refusal(*list, text)
		if reason == "" {
			return nil
		}

		deps.LogRefusal("af: refused: " + cmdutil.Escape(text) + "\n")

		decision := map[string]string{
			"hookEventName": event, "permissionDecision": "deny",
			"permissionDecisionReason": cmdutil.Escape(reason),
		}

		err := cmdutil.WriteJSON(deps.Stdout, map[string]any{"hookSpecificOutput": decision})
		if err != nil {
			return cmdutil.ChildExit(block, err)
		}

		return nil
	}

	return cmd
}

func usage(cmd *cobra.Command, err error) error {
	hint := cmdutil.NewCodeError("usage", err.Error()+". Run "+cmd.CommandPath()+" --help")

	return cmdutil.ChildExit(block, cmdutil.FlagErrorFunc(cmd, hint))
}

func read(input io.Reader) (string, string) {
	var call map[string]any

	data, err := io.ReadAll(input)
	if err != nil || !utf8.Valid(data) || json.Unmarshal(data, &call) != nil ||
		call["tool_name"] != "Bash" {
		return "", ""
	}

	event, _ := call["hook_event_name"].(string)
	tool, _ := call["tool_input"].(map[string]any)
	text, _ := tool["command"].(string)

	if strings.TrimSpace(text) == "" {
		return "", ""
	}

	return event, text
}
