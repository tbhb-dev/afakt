// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cmdutil

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"

	"github.com/spf13/cobra"
)

// Supported output formats.
const (
	ModeJSON  = "json"
	ModeHuman = "human"
	ModePlain = "plain"
)

var errConflict = errors.New("choose only one of --json, --plain and --format")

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

// Mode resolves output for a structured read from flags, environment and stdout.
func (opts *OutputFlags) Mode(env map[string]string, stdoutTTY bool) (string, error) {
	explicit := opts.root.PersistentFlags().Changed("format")
	switch {
	case opts.json && opts.plain || explicit && (opts.json || opts.plain):
		return "", &FlagError{Err: errConflict}
	case opts.json:
		return ModeJSON, nil
	case opts.plain:
		return ModePlain, nil
	case explicit:
		return validateMode(opts.format)
	}

	return defaultMode(env, stdoutTTY)
}

func defaultMode(env map[string]string, stdoutTTY bool) (string, error) {
	switch {
	case env["AFAKT_OUTPUT"] != "":
		return validateMode(env["AFAKT_OUTPUT"])
	case env["AI_AGENT"] != "" || env["CLAUDECODE"] != "":
		return ModeJSON, nil
	case stdoutTTY:
		return ModeHuman, nil
	default:
		return ModePlain, nil
	}
}

func validateMode(mode string) (string, error) {
	switch mode {
	case ModeHuman, ModePlain, ModeJSON:
		return mode, nil
	default:
		return "", &FlagError{Err: errFormat}
	}
}

// WriteJSON writes one versioned result without modifying the caller's fields.
func WriteJSON(w io.Writer, version string, fields map[string]any) error {
	result := make(map[string]any, len(fields)+1)
	maps.Copy(result, fields)
	result["schema_version"] = version

	err := json.NewEncoder(w).Encode(result)
	if err != nil {
		return fmt.Errorf("write JSON: %w", err)
	}

	return nil
}
