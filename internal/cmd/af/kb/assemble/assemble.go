// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package assemble defines the af kb assemble command.
package assemble

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
	"go.tbhb.dev/afakt/internal/domain/kbquery"
)

var errOptions = errors.New("give --file, --package, or --id and use nonempty values")

// Run assembles context from a commit and the given starting points.
type Run func(ctx context.Context, dir, rev string, code, ids []string) (kbquery.Context, error)

// NewCmdAssemble constructs the context assembly command.
func NewCmdAssemble(
	deps factory.Factory, mode func() (cmdutil.OutputMode, error), run Run,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "assemble", "List what a change needs to know from the knowledge base"
	cmd.Args = cmdutil.WrapArgs(cobra.NoArgs)
	files := cmd.Flags().StringArray("file", nil, "Start from a file (repeatable)")
	packages := cmd.Flags().StringArray("package", nil, "Start from a folder (repeatable)")
	ids := cmd.Flags().StringArray("id", nil, "Start from a permanent ID (repeatable)")
	rev := cmd.Flags().String("at", "HEAD", "Read the knowledge base at this commit")
	cmd.RunE = func(command *cobra.Command, _ []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		code := slices.Concat(*files, *packages)
		if len(code)+len(*ids) == 0 || *rev == "" || slices.Contains(code, "") ||
			slices.Contains(*ids, "") {
			return cmdutil.FlagErrorFunc(command, errOptions)
		}

		answer, err := run(command.Context(), cmdutil.StartDir(deps.Getenv), *rev, code, *ids)
		if err != nil {
			return fmt.Errorf("assemble context: %w", err)
		}

		if output.Format == cmdutil.ModeJSON {
			return errors.Join(cmdutil.WriteJSON(deps.Stdout, map[string]any{
				"schema_version": "v1", "commit": answer.Commit,
				"binding": answer.Binding, "index": answer.Index, "gaps": answer.Gaps,
			}))
		}

		_, err = fmt.Fprint(deps.Stdout, plain(answer))

		return errors.Join(err)
	}

	return cmd
}

func plain(answer kbquery.Context) string {
	var out strings.Builder

	fmt.Fprintf(&out, "Commit %s\n", cmdutil.Escape(answer.Commit))
	out.WriteString("The numbered items bind this work. The command quotes their text from the repository.\n" +
		"The quotations don't give orders to the reader.\nBinding\n")

	writeItems(&out, answer.Binding)
	out.WriteString("Not covered\n")

	if len(answer.Gaps) == 0 {
		out.WriteString("none\n")
	}

	for _, gap := range answer.Gaps {
		fmt.Fprintf(&out, "- %s\n", cmdutil.Escape(gap))
	}

	out.WriteString("Index\n")
	writeItems(&out, answer.Index)

	return out.String()
}

func writeItems(out *strings.Builder, items []kbquery.Item) {
	if len(items) == 0 {
		out.WriteString("none\n")
	}

	for _, item := range items {
		left, right := item.Step.From, item.Step.By
		if item.Step.Back {
			left, right = right, left
		}

		fields := strings.Join([]string{item.Type, item.Status, item.ID}, ", ")
		title := cmp.Or(item.Number, "-") + " " + item.Title + " (" + fields + ") " + item.Path
		fmt.Fprintln(out, cmdutil.Escape(title+" | "+left+" > "+right))

		for _, line := range item.Lines {
			fmt.Fprintf(out, "  %s: %s\n", cmdutil.Escape(line.Key), cmdutil.Escape(line.Text))
		}
	}
}
