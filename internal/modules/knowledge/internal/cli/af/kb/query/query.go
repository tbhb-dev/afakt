// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package query defines the af kb query command.
package query

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

var errRoot = errors.New("--root requires a directory")

// Run finds the files that match every filter. A filter that can't be used is a
// *kbquery.UsageError.
type Run func(ctx context.Context, dir, tree string, filters []string) (kbquery.Answer, error)

// Options holds the dependencies of the query command.
type Options struct {
	Stdout io.Writer
	Getenv func(string) string
	Mode   func() (cli.OutputMode, error)
	Run    Run
}

// NewCmdQuery constructs the query command.
func NewCmdQuery(opts Options) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "query [NAME:VALUE...]", "Find pages and records by their fields"
	cmd.Long = "List the pages and records that match every filter, or all of them without a filter.\n" +
		"id:VALUE takes the permanent ID of a file, or the ID of a rule, and then shows the rule too.\n" +
		"field.KEY:VALUE compares any front matter field, with a dot before each nested name.\n" +
		"Exit 0 with or without results, 1 for a wrong filter or a failed read, and 2 for interruption."
	cmd.Example = "  af kb query type:Policy\n  af kb query id:go-layout-003"
	all := cmd.Flags().Bool("all", false, "Show every result")
	tree := cmd.Flags().String("root", "", "Search an unpacked source tree without Git")
	cmd.RunE = func(command *cobra.Command, filters []string) error {
		output, err := opts.Mode()
		if err != nil {
			return cli.FlagErrorFunc(command, err)
		}

		if command.Flags().Changed("root") && *tree == "" {
			return cli.FlagErrorFunc(command, errRoot)
		}

		answer, err := opts.Run(command.Context(), cli.StartDir(opts.Getenv), *tree, filters)
		if usage, ok := errors.AsType[*kbquery.UsageError](err); ok {
			return cli.FlagErrorFunc(command, usage)
		}

		if err != nil {
			return fmt.Errorf("query pages: %w", err)
		}

		err = newReport(answer).write(opts.Stdout, output.Format, *all)
		if err != nil {
			return fmt.Errorf("write results: %w", err)
		}

		return nil
	}

	return cmd
}

const outputLimit = 8000

//nolint:tagliatelle // The CLI schema requires snake_case fields.
type report struct {
	SchemaVersion   string           `json:"schema_version"`
	Read            int              `json:"files_read"`
	Total           int              `json:"results_total"`
	Shown           int              `json:"results_shown"`
	Hint            string           `json:"hint,omitempty"`
	Unmatched       []string         `json:"unmatched_filters"`
	UnreadableTotal int              `json:"unreadable_total"`
	Unreadable      []string         `json:"unreadable"`
	Results         []kbquery.Result `json:"results"`
}

func newReport(answer kbquery.Answer) report {
	return report{
		SchemaVersion: "v1", Read: answer.Read,
		Total: len(answer.Results), Shown: len(answer.Results), Hint: "",
		Unmatched:       append([]string{}, answer.Unmatched...),
		UnreadableTotal: len(answer.Unreadable),
		Unreadable:      append([]string{}, answer.Unreadable...),
		Results:         append([]kbquery.Result{}, answer.Results...),
	}
}

// write counts the unreadable paths and then the results as items of the
// output, so that neither can take it over the limit.
func (r report) write(out io.Writer, format string, all bool) error {
	limit := outputLimit
	if all {
		limit = 0
	}

	total := r.UnreadableTotal + r.Total

	return cli.WriteBounded(out, total, limit, func(shown int) ([]byte, error) {
		part := r
		paths := min(shown, r.UnreadableTotal)
		part.Unreadable, part.Results = r.Unreadable[:paths], r.Results[:shown-paths]
		part.Shown = len(part.Results)

		if shown < total {
			part.Hint = "Add a filter, or use --all."
		}

		return part.encode(format)
	})
}

func (r report) encode(format string) ([]byte, error) {
	if format == cli.ModeJSON {
		var out bytes.Buffer

		err := cli.WriteJSON(&out, r)

		return out.Bytes(), err
	}

	return r.text(), nil
}

func (r report) text() []byte {
	var out bytes.Buffer

	fmt.Fprintf(&out, "%d %s. Read %d %s.",
		r.Total, cli.Plural(r.Total, "result"), r.Read, cli.Plural(r.Read, "file"))

	if r.Hint != "" {
		fmt.Fprintf(&out, " Showing %d. %s", r.Shown, r.Hint)
	}

	out.WriteByte('\n')

	for _, filter := range r.Unmatched {
		fmt.Fprintf(&out, "No file has %s.\n", cli.Escape(filter))
	}

	if r.UnreadableTotal > 0 {
		fmt.Fprintf(&out, "Can't read %d %s. Run `af kb check` to see why.\n",
			r.UnreadableTotal, cli.Plural(r.UnreadableTotal, "file"))
	}

	for _, path := range r.Unreadable {
		fmt.Fprintf(&out, "  %s\n", cli.Escape(path))
	}

	for _, item := range r.Results {
		fmt.Fprintf(&out, "%s\n  %s, %s, %s\n  %s\n", cli.Escape(item.Title),
			cmp.Or(cli.Escape(item.Type), "no type"),
			cmp.Or(cli.Escape(item.Status), "no status"),
			cmp.Or(cli.Escape(item.ID), "no ID"), cli.Escape(item.Path))

		if item.Description != "" {
			fmt.Fprintf(&out, "  %s\n", cli.Escape(item.Description))
		}

		writeRule(&out, item.Rule)
	}

	return out.Bytes()
}

func writeRule(out *bytes.Buffer, rule *kbquery.Rule) {
	if rule == nil {
		return
	}

	fmt.Fprintf(out, "  %s, %s", cli.Escape(rule.ID), rule.State)

	if rule.State == "active" {
		fmt.Fprintf(out, ", %s: %s", cli.Escape(rule.Level), cli.Escape(rule.Text))
	}

	fmt.Fprintln(out)
}
