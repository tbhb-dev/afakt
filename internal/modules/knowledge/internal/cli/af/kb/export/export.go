// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package export defines the af kb export command.
package export

import (
	"context"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	cmdutil "go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/modules/knowledge/internal/domain/kbquery"
)

var errFormat = errors.New("an export is always JSON, so use --json")

var errCommit = errors.New("--at requires a commit")

// Run reads the files of a commit that match every filter. A filter that can't
// be used is a *kbquery.UsageError.
type Run func(ctx context.Context, dir, rev string, filters []string) (kbquery.Export, error)

//nolint:tagliatelle // The first key of an export is schema_version.
type report struct {
	SchemaVersion string `json:"schema_version"`

	//nolint:embeddedstructfieldcheck // The output has to start with the schema version.
	kbquery.Export
}

// NewCmdExport constructs the export command.
func NewCmdExport(
	deps factory.Factory, mode func() (cmdutil.OutputMode, error), run Run,
) *cobra.Command {
	cmd := new(cobra.Command)
	cmd.Use, cmd.Short = "export [NAME:VALUE...]", "Write whole pages and records as JSON"
	cmd.Long = "Write whole files that match the filters of af kb query. Exit 0 ran, 1 failed, 2 interrupted."
	cmd.Example = "  af kb export --json type:Requirement > requirements.json"
	rev := cmd.Flags().String("at", "HEAD", "Export the knowledge base of this commit")
	cmd.RunE = func(command *cobra.Command, filters []string) error {
		output, err := mode()
		if err != nil {
			return cmdutil.FlagErrorFunc(command, err)
		}

		if output.Format != cmdutil.ModeJSON {
			return cmdutil.FlagErrorFunc(command, errFormat)
		}

		if *rev == "" {
			return cmdutil.FlagErrorFunc(command, errCommit)
		}

		export, err := run(command.Context(), cmdutil.StartDir(deps.Getenv), *rev, filters)
		if usage, ok := errors.AsType[*kbquery.UsageError](err); ok {
			return cmdutil.FlagErrorFunc(command, usage)
		}

		if err != nil {
			return fmt.Errorf("export pages: %w", err)
		}

		err = cmdutil.WriteJSON(deps.Stdout, report{SchemaVersion: "v1", Export: export})
		if err != nil {
			return fmt.Errorf("write export: %w", err)
		}

		for _, filter := range export.Unmatched {
			_, _ = fmt.Fprintf(deps.Stderr, "warning: no file has %s\n", cmdutil.Escape(filter))
		}

		return nil
	}

	return cmd
}
