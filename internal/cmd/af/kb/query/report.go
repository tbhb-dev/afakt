// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package query

import (
	"bytes"
	"cmp"
	"fmt"
	"io"

	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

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
//
//nolint:wrapcheck // The command wraps write errors.
func (r report) write(out io.Writer, format string, all bool) error {
	limit := outputLimit
	if all {
		limit = 0
	}

	total := r.UnreadableTotal + r.Total

	return cmdutil.WriteBounded(out, total, limit, func(shown int) ([]byte, error) {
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
	if format == cmdutil.ModeJSON {
		var out bytes.Buffer

		err := cmdutil.WriteJSON(&out, r)

		return out.Bytes(), err
	}

	return r.text(), nil
}

func (r report) text() []byte {
	var out bytes.Buffer

	fmt.Fprintf(&out, "%d %s. Read %d %s.",
		r.Total, cmdutil.Plural(r.Total, "result"), r.Read, cmdutil.Plural(r.Read, "file"))

	if r.Hint != "" {
		fmt.Fprintf(&out, " Showing %d. %s", r.Shown, r.Hint)
	}

	out.WriteByte('\n')

	for _, filter := range r.Unmatched {
		fmt.Fprintf(&out, "No file has %s.\n", cmdutil.Escape(filter))
	}

	if r.UnreadableTotal > 0 {
		fmt.Fprintf(&out, "Can't read %d %s. Run `af kb check` to see why.\n",
			r.UnreadableTotal, cmdutil.Plural(r.UnreadableTotal, "file"))
	}

	for _, path := range r.Unreadable {
		fmt.Fprintf(&out, "  %s\n", cmdutil.Escape(path))
	}

	for _, item := range r.Results {
		fmt.Fprintf(&out, "%s\n  %s, %s, %s\n  %s\n", cmdutil.Escape(item.Title),
			cmp.Or(cmdutil.Escape(item.Type), "no type"),
			cmp.Or(cmdutil.Escape(item.Status), "no status"),
			cmp.Or(cmdutil.Escape(item.ID), "no ID"), cmdutil.Escape(item.Path))

		if item.Description != "" {
			fmt.Fprintf(&out, "  %s\n", cmdutil.Escape(item.Description))
		}

		writeRule(&out, item.Rule)
	}

	return out.Bytes()
}

func writeRule(out *bytes.Buffer, rule *kbquery.Rule) {
	if rule == nil {
		return
	}

	fmt.Fprintf(out, "  %s, %s", cmdutil.Escape(rule.ID), rule.State)

	if rule.State == "active" {
		fmt.Fprintf(out, ", %s: %s", cmdutil.Escape(rule.Level), cmdutil.Escape(rule.Text))
	}

	fmt.Fprintln(out)
}
