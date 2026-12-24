// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kb"
	"go.tbhb.dev/afakt/internal/domain/kblint"
)

const (
	hookEvent = "PostToolUse"
	hookLimit = 4000
	// No finding takes fewer bytes in the text.
	findingSize = 10
	namesLimit  = 10
)

var (
	errHookArgs  = errors.New("--format hook takes no other flags and no pages")
	errHookInput = errors.New(
		"--format hook needs the JSON of a post-edit hook on standard input",
	)
)

// Changed returns the root of the checkout that has file, and whether a page
// there is that file. An empty root means that there's nothing to check.
type Changed func(ctx context.Context, file string) (root string, touched func(page string) bool)

type hook struct {
	load    Load
	changed Changed
	rules   *kblint.Set
	out     io.Writer
}

//nolint:tagliatelle // Claude Code chose these names.
type hookCall struct {
	Event string `json:"hook_event_name"`
	Input struct {
		File string `json:"file_path"`
	} `json:"tool_input"`
}

// withHook answers a harness for --format hook, and otherwise calls run.
func withHook(
	deps factory.Factory, load Load, changed Changed, rules *kblint.Set,
	run func(*cobra.Command, []string) error,
) func(*cobra.Command, []string) error {
	answerer := hook{load: load, changed: changed, rules: rules, out: deps.Stdout}

	return func(command *cobra.Command, args []string) error {
		format, err := command.Flags().GetString("format")
		if err != nil || format != "hook" {
			return run(command, args)
		}

		if len(args) > 0 || command.Flags().NFlag() > 1 {
			return cmdutil.FlagErrorFunc(command, errHookArgs)
		}

		var call hookCall

		data, err := io.ReadAll(command.InOrStdin())
		if err != nil || json.Unmarshal(data, &call) != nil || call.Event != hookEvent {
			return cmdutil.FlagErrorFunc(command, errHookInput)
		}

		return answerer.answer(command.Context(), call.Input.File)
	}
}

// answer succeeds even if the check fails, because a harness gives exit
// status 2 a meaning of its own.
func (h hook) answer(ctx context.Context, file string) error {
	answer := map[string]map[string]string{}

	root, touched := h.changed(ctx, file)
	if root != "" {
		answer["hookSpecificOutput"] = map[string]string{
			"additionalContext": h.text(ctx, root, touched),
			"hookEventName":     hookEvent,
		}
	}

	err := cmdutil.WriteJSON(h.out, answer)
	if err != nil {
		return fmt.Errorf("answer hook: %w", err)
	}

	return nil
}

func (h hook) text(ctx context.Context, root string, touched func(string) bool) string {
	report, now, base, err := h.load(ctx, root, "", "", false, nil)
	if err != nil {
		return "af kb check failed, so nothing checked your change: " + excerpt(err.Error()) +
			"\nRun `bazel test //docs:kb_check_test` instead.\n"
	}

	findings, shown := arrange(report.Findings, touched)
	if len(findings) == 0 {
		return fmt.Sprintf("af kb check: no mistakes on any of %d %s.\n",
			report.Pages, plural(report.Pages, "page"))
	}

	if now == nil {
		now = new(kb.Corpus) // nilaway doesn't know that only an error comes without pages.
	}

	report.Findings, report.Skipped = findings, nil

	return summarize(report, now, base, h.rules).fit(shown, root)
}

// fit lists the first findings, at most shown, that keep the text under the
// limit. It counts the others.
func (s summary) fit(shown int, root string) string {
	all := s.Findings

	for shown = min(shown, hookLimit/findingSize); ; shown-- {
		s.Findings = all[:shown]

		text := "af kb check: " + string(s.text()) + notShown(all[shown:], root)
		if len(text) <= hookLimit || shown == 0 {
			return text
		}
	}
}

// arrange puts the findings that concern a touched page first, and returns
// their number. It drops advice on other pages.
func arrange(findings []kblint.Finding, touched func(string) bool) ([]kblint.Finding, int) {
	var mistakes, advice, others []kblint.Finding

	for _, item := range findings {
		concerned := touched(item.Page) ||
			slices.ContainsFunc(item.Related, func(r kblint.Related) bool {
				return touched(r.Page)
			})

		switch {
		case concerned && item.Level == kblint.Error:
			mistakes = append(mistakes, item)
		case concerned:
			advice = append(advice, item)
		case item.Level == kblint.Error:
			others = append(others, item)
		}
	}

	return slices.Concat(mistakes, advice, others), len(mistakes) + len(advice)
}

func notShown(findings []finding, root string) string {
	if len(findings) == 0 {
		return ""
	}

	var names []string

	for _, item := range findings {
		if slices.Contains(names, item.Page) {
			continue
		}

		if len(names) == namesLimit {
			names = append(names, "and others")

			break
		}

		names = append(names, item.Page)
	}

	return fmt.Sprintf("Not shown here: %d %s on %s.\n"+
		"The check can't tell whether your last change caused them. "+
		"If the total is higher than in the answer before, something since then did.\n"+
		"`af kb check --base \"\" --plain --all` in %s shows them.\n",
		len(findings), plural(len(findings), "finding"), strings.Join(names, ", "),
		cmdutil.Escape(root))
}
