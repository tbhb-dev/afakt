// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package check defines the af kb check command.
package check

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/lint"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

var errRoot = errors.New("--root requires a directory")

// Load checks the repository and returns its report and current view.
// With changed, only those pages are checked against the schemas.
type Load func(
	ctx context.Context, dir, tree string, pages []string, changed func(page string) bool,
) (lint.Report, *domain.Corpus, error)

// Options holds the dependencies of the check command.
type Options struct {
	Stdout  io.Writer
	Getenv  func(string) string
	Mode    func() (cli.OutputMode, error)
	Load    Load
	Changed Changed
	Rules   *lint.Set
}

// NewCmdCheck constructs the check command.
func NewCmdCheck(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "check [PAGE...]", "Find mistakes in knowledge base pages"
	cmd.Long = "Check every page and report findings touching the selected pages.\n" +
		"Exit 1 for error findings or a failed check, 0 for advice or no findings, and 2 for interruption.\n" +
		"With --format hook, answer the post-edit hook of an agent's harness instead."
	cmd.Example = "  af kb check"
	all := cmd.Flags().Bool("all", false, "Show every finding")
	tree := cmd.Flags().String("root", "", "Check an unpacked source tree without Git")
	run := func(command *cobra.Command, args []string) error {
		output, err := opts.Mode()
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		if command.Flags().Changed("root") && *tree == "" {
			return cli.FlagErrorFunc(command, errRoot)
		}

		dir := cli.StartDir(opts.Getenv)

		got, now, err := opts.Load(command.Context(), dir, *tree, args, nil)
		if err != nil {
			return fmt.Errorf("check pages: %w", err)
		}

		result := summarize(got, now, opts.Rules)

		err = result.write(opts.Stdout, output.Format, *all)
		if err != nil {
			return fmt.Errorf("write findings: %w", err)
		}

		if result.Errors > 0 {
			return &cli.FindingsError{}
		}

		return nil
	}
	cmd.RunE = withHook(opts, run)

	return cmd
}

const (
	hookEvent = "PostToolUse"
	hookLimit = 4000
	// No finding takes fewer bytes in the text.
	findingSize = 10
	namesLimit  = 10
	rootLimit   = 1000
	// Commands don't say what they changed, and only some harnesses send how
	// long they ran.
	recently = 5 * time.Second
	// A schema finding is always about its own page, and checking all of them takes time.
	othersNote = "On pages that didn't change, this covers links, relations, IDs, " +
		"and rule citations, but not fields and sections.\n"
)

var (
	errHookArgs  = errors.New("--format hook takes no other flags and no pages")
	errHookInput = errors.New(
		"--format hook needs the JSON of a post-edit hook on standard input",
	)
)

// Changed returns the root of the checkout where file changed, and whether a
// page there is part of the change. Without file, that's what changed after
// since in the checkout of dir. An empty root means that there's nothing to check.
type Changed func(ctx context.Context, dir, file string, since time.Time) (
	root string, touched func(page string) bool,
)

type hook struct {
	load    Load
	changed Changed
	rules   *lint.Set
	out     io.Writer
}

// hookCall has the fields of all harnesses. Claude Code and Codex share theirs.
//
//nolint:tagliatelle // The harnesses chose these names.
type hookCall struct {
	Dir          string  `json:"cwd"`
	Milliseconds float64 `json:"duration_ms"`
	Event        string  `json:"hook_event_name"`
	Input        struct {
		File string `json:"file_path"`
	} `json:"tool_input"`

	// Only Antigravity sends these.
	Tool *struct {
		Args struct {
			File string `json:"Path"`
		} `json:"args"`
	} `json:"toolCall"`
	ToolEvent string  `json:"hookEventName"`
	Result    *string `json:"result"`
	Error     string  `json:"error"`
}

func readCall(input io.Reader) (hookCall, error) {
	var call hookCall

	if file, ok := input.(*os.File); ok {
		info, err := file.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice != 0 {
			return call, errHookInput // Reading would wait for somebody to type.
		}
	}

	data, err := io.ReadAll(input)
	if err != nil || json.Unmarshal(data, &call) != nil {
		return call, errHookInput
	}

	if call.Tool != nil {
		call.Event, call.Input.File = call.ToolEvent, call.Tool.Args.File
	}

	if call.Event != hookEvent {
		return call, errHookInput
	}

	return call, nil
}

// withHook answers a harness for --format hook, and otherwise calls run.
func withHook(
	opts Options,
	run func(*cobra.Command, []string) error,
) func(*cobra.Command, []string) error {
	answerer := hook{load: opts.Load, changed: opts.Changed, rules: opts.Rules, out: opts.Stdout}

	return func(command *cobra.Command, args []string) error {
		format, err := command.Flags().GetString("format")
		if err != nil || format != "hook" {
			return run(command, args)
		}

		if len(args) > 0 || command.Flags().NFlag() > 1 {
			return cli.FlagErrorFunc(command, errHookArgs)
		}

		call, err := readCall(command.InOrStdin())
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		return answerer.answer(command.Context(), call)
	}
}

// answer succeeds even if the check fails, because a harness gives exit
// status 2 a meaning of its own.
func (h hook) answer(ctx context.Context, call hookCall) error {
	answer := map[string]any{}

	text := h.check(ctx, call)
	switch {
	case text == "":
	case call.Tool == nil:
		answer["hookSpecificOutput"] = map[string]string{
			"additionalContext": text,
			"hookEventName":     hookEvent,
		}
	case *call.Result == "":
		answer["overwriteResult"] = text
	default:
		answer["overwriteResult"] = *call.Result + "\n\n" + text
	}

	err := cli.WriteJSON(h.out, answer)
	if err != nil {
		return fmt.Errorf("answer hook: %w", err)
	}

	return nil
}

// check returns no text if there's nothing to say, or no way to say it.
func (h hook) check(ctx context.Context, call hookCall) string {
	// Antigravity's answer replaces the tool's output, so it has to repeat it.
	if call.Tool != nil && (call.Result == nil || call.Error != "") {
		return ""
	}

	ran := time.Duration(call.Milliseconds * float64(time.Millisecond))

	root, touched := h.changed(ctx, call.Dir, call.Input.File, time.Now().Add(-recently-ran))
	if root == "" {
		return ""
	}

	return h.text(ctx, root, touched)
}

func (h hook) text(ctx context.Context, root string, touched func(string) bool) string {
	report, now, err := h.load(ctx, root, "", nil, touched)
	if err != nil {
		return "af kb check failed, so nothing checked your change: " + excerpt(err.Error()) +
			"\nRun `bazel test //docs:kb_check_test` instead.\n"
	}

	findings, shown := arrange(report.Findings, touched)
	if len(findings) == 0 {
		return fmt.Sprintf("af kb check: no mistakes. Checked the links, relations, IDs, "+
			"and rule citations of %d %s, and the fields and sections of the changed ones.\n",
			report.Pages, cli.Plural(report.Pages, "page"))
	}

	if now == nil {
		now = new(domain.Corpus) // nilaway doesn't know that only an error comes without pages.
	}

	report.Findings = findings

	return summarize(report, now, h.rules).fit(shown, root)
}

// fit lists the first findings, at most shown, that keep the text under the
// limit. It counts the others, and names fewer of their pages if one finding
// doesn't fit otherwise.
func (s summary) fit(shown int, root string) string {
	all, names := s.Findings, namesLimit

	for shown = min(shown, hookLimit/findingSize); ; {
		s.Findings = all[:shown]

		text := "af kb check: " + string(s.text()) + othersNote + notShown(all[shown:], names, root)

		switch {
		case len(text) <= hookLimit || shown+names == 0:
			return text
		case shown > 1 || names == 0:
			shown--
		default:
			names--
		}
	}
}

// arrange puts the findings that concern a touched page first, and returns
// their number. It drops advice on other pages.
func arrange(findings []lint.Finding, touched func(string) bool) ([]lint.Finding, int) {
	var mistakes, advice, others []lint.Finding

	for _, item := range findings {
		concerned := touched(item.Page) ||
			slices.ContainsFunc(item.Related, func(r lint.Related) bool {
				return touched(r.Page)
			})

		switch {
		case concerned && item.Level == lint.Error:
			mistakes = append(mistakes, item)
		case concerned:
			advice = append(advice, item)
		case item.Level == lint.Error:
			others = append(others, item)
		}
	}

	return slices.Concat(mistakes, advice, others), len(mistakes) + len(advice)
}

func notShown(findings []finding, limit int, root string) string {
	if len(findings) == 0 {
		return ""
	}

	var names []string

	for _, item := range findings {
		if slices.Contains(names, item.Page) {
			continue
		}

		if len(names) == limit {
			names = append(names, "and others")

			break
		}

		names = append(names, item.Page)
	}

	pages := ""
	if limit > 0 {
		pages = " on " + strings.Join(names, ", ")
	}

	root = cli.Escape(root)
	if len(root) > rootLimit {
		root = "the checkout of the change"
	}

	return fmt.Sprintf("Not shown here: %d %s%s.\n"+
		"The check can't tell whether your last change caused them. "+
		"If the total is higher than in the answer before, something since then did.\n"+
		"`af kb check --plain --all` in %s shows them.\n",
		len(findings), cli.Plural(len(findings), "finding"), pages, root)
}

const (
	excerptLimit = 200
	reportLimit  = 8000
)

type position struct {
	Line   int `json:"line,omitempty"`
	Column int `json:"column,omitempty"`
}

type place struct {
	position

	Page string    `json:"page"`
	End  *position `json:"end,omitempty"`
}

type related struct {
	place

	Note string `json:"note"`
}

//nolint:tagliatelle // The CLI schema requires snake_case fields.
type finding struct {
	place

	Rule    lint.Name  `json:"rule"`
	Level   lint.Level `json:"level"`
	Key     string     `json:"key"`
	Message string     `json:"message"`
	Fix     string     `json:"fix"`
	Value   string     `json:"value"`
	Allowed []string   `json:"allowed_values"`
	Related []related  `json:"related"`
}

//nolint:tagliatelle // The CLI schema requires snake_case fields.
type summary struct {
	SchemaVersion string    `json:"schema_version"`
	PagesChecked  int       `json:"pages_checked"`
	Errors        int       `json:"errors"`
	Advice        int       `json:"advice"`
	Shown         int       `json:"findings_shown"`
	Total         int       `json:"findings_total"`
	Hint          string    `json:"hint,omitempty"`
	Findings      []finding `json:"findings"`
	pages         int
}

func excerpt(value string) string {
	var out strings.Builder

	count := 0
	for _, char := range value {
		if count == excerptLimit {
			break
		}

		if unicode.IsControl(char) || unicode.IsSpace(char) || unicode.Is(unicode.Cf, char) {
			char = ' '
		}

		out.WriteRune(char)

		count++
	}

	return out.String()
}

func locate(path string, span domain.Span, now *domain.Corpus) place {
	result := place{Page: excerpt(path), Line: 0, Column: 0, End: nil}

	page := now.At(path)

	if page != nil && span.End > 0 && span.Start >= 0 &&
		span.End >= span.Start && span.End <= len(page.Source) {
		result.position = coordinates(page.Source[:span.Start])
		end := coordinates(page.Source[:span.End])
		result.End = &end
	}

	return result
}

func coordinates(prefix []byte) position {
	return position{
		Line:   bytes.Count(prefix, []byte{'\n'}) + 1,
		Column: utf8.RuneCount(prefix[bytes.LastIndexByte(prefix, '\n')+1:]) + 1,
	}
}

func describe(item lint.Finding, now *domain.Corpus, rules *lint.Set) finding {
	rule, _ := rules.Get(item.Rule)

	got := finding{
		place: locate(item.Page, item.At, now),
		Rule:  item.Rule, Level: item.Level, Key: excerpt(item.Key),
		Message: excerpt(item.Message), Fix: rule.Fix, Value: excerpt(item.Got),
		Allowed: []string{}, Related: []related{},
	}

	if item.Rule == "page.unreadable" {
		if got.Line == 0 {
			got.position = position{Line: 1, Column: 1}
		}

		got.Message = strings.TrimRight(strings.TrimSpace(got.Message), ".") + "."
	}

	for _, value := range item.Allowed {
		got.Allowed = append(got.Allowed, excerpt(value))
	}

	if len(got.Allowed) > 0 {
		got.Fix = "Use one of: " + strings.Join(got.Allowed, ", ") + "."
	}

	for _, r := range item.Related {
		location := locate(r.Page, r.At, now)
		got.Related = append(got.Related, related{place: location, Note: excerpt(r.Note)})
	}

	return got
}

func summarize(report lint.Report, now *domain.Corpus, rules *lint.Set) summary {
	result := summary{
		SchemaVersion: "v1", PagesChecked: report.Pages,
		Findings: make([]finding, 0, len(report.Findings)),
		Errors:   0, Advice: 0, Shown: len(report.Findings),
		Total: len(report.Findings), Hint: "", pages: 0,
	}

	pages := make(map[string]bool)
	for _, item := range report.Findings {
		pages[item.Page] = true
		if item.Level == lint.Error {
			result.Errors++
		} else {
			result.Advice++
		}

		result.Findings = append(result.Findings, describe(item, now, rules))
	}

	result.pages = len(pages)

	return result
}

func (s summary) write(out io.Writer, format string, all bool) error {
	limit := reportLimit
	if all {
		limit = 0
	}

	return cli.WriteBounded(out, s.Total, limit, func(shown int) ([]byte, error) {
		part := s
		part.Findings, part.Shown = s.Findings[:shown], shown

		if shown < s.Total {
			part.Hint = "Use --all to show every finding."
		}

		return part.encode(format)
	})
}

func (s summary) encode(format string) ([]byte, error) {
	if format == cli.ModeJSON {
		var out bytes.Buffer

		err := json.NewEncoder(&out).Encode(s)

		return out.Bytes(), err
	}

	return s.text(), nil
}

func (s summary) text() []byte {
	var out bytes.Buffer

	plural := cli.Plural
	fmt.Fprintf(&out, "%d %s and %d advice on %d %s. Checked %d %s.",
		s.Errors, plural(s.Errors, "error"), s.Advice, s.pages, plural(s.pages, "page"),
		s.PagesChecked, plural(s.PagesChecked, "page"))

	if s.Hint != "" {
		fmt.Fprintf(&out, " Showing %d of %d findings. %s", s.Shown, s.Total, s.Hint)
	}

	out.WriteByte('\n')

	var previous string
	for _, item := range s.Findings {
		if item.Page != previous {
			fmt.Fprintln(&out, item.Page)
			previous = item.Page
		}

		out.WriteString("  ")

		if item.Line != 0 {
			fmt.Fprintf(&out, "%d:%d ", item.Line, item.Column)
		}

		fmt.Fprintf(&out, "%s %s: %s %s\n", item.Level, item.Rule, item.Message, item.Fix)
	}

	return out.Bytes()
}
