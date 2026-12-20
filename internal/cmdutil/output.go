// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cmdutil

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"
)

// Supported output formats.
const (
	ModeJSON  = "json"
	ModeHuman = "human"
	ModePlain = "plain"
)

var errConflict = errors.New("--json, --plain and --format must agree")

var errFormat = errors.New("output format must be human, plain or json")

// OutputFlags holds the root's persistent output selectors.
type OutputFlags struct {
	json, plain bool
	format      string
	root        *cobra.Command
}

// RegisterOutputFlags adds selectors inherited by all commands.
func RegisterOutputFlags(root *cobra.Command) *OutputFlags {
	opts := new(OutputFlags)
	opts.root = root
	flags := root.PersistentFlags()
	flags.BoolVar(&opts.json, ModeJSON, false, "Write JSON")
	flags.BoolVar(&opts.plain, ModePlain, false, "Write plain text")
	flags.StringVar(&opts.format, "format", "", "Output format (human, plain, json)")

	return opts
}

// OutputMode keeps agent restrictions independent of the selected format.
type OutputMode struct {
	Format string
	Agent  bool
}

// Mode resolves output for a structured read from flags, environment and stdout.
func (opts *OutputFlags) Mode(env map[string]string, stdoutTTY bool) (OutputMode, error) {
	mode := OutputMode{Agent: env["AI_AGENT"] != "" || env["CLAUDECODE"] != ""}
	explicit := opts.root.PersistentFlags().Changed("format")
	switch {
	case opts.json && opts.plain,
		explicit && opts.json && opts.format != ModeJSON,
		explicit && opts.plain && opts.format != ModePlain:
		return mode, &FlagError{Err: errConflict}
	case opts.json:
		mode.Format = ModeJSON
	case opts.plain:
		mode.Format = ModePlain
	case explicit:
		mode.Format = opts.format
	case env["AFAKT_OUTPUT"] != "":
		mode.Format = env["AFAKT_OUTPUT"]
	case mode.Agent:
		mode.Format = ModeJSON
	case stdoutTTY:
		mode.Format = ModeHuman
	default:
		mode.Format = ModePlain
	}

	switch mode.Format {
	case ModeHuman, ModePlain, ModeJSON:
		return mode, nil
	default:
		source := "AFAKT_OUTPUT"
		if explicit {
			source = "--format"
		}

		mode.Format = ""
		return mode, &FlagError{Err: fmt.Errorf("%s: %w", source, errFormat)}
	}
}
