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
func (opts *OutputFlags) Mode(getenv func(string) string, stdoutTTY bool) (OutputMode, error) {
	agent := IsAgent(getenv)
	format, err := opts.resolveFormat(getenv("AFAKT_OUTPUT"), agent, stdoutTTY)

	return OutputMode{Format: format, Agent: agent}, err
}

// UsageMode returns the output format for a usage error of the command ran. Cobra stops
// at the first wrong flag, so UsageMode reads args again without the flags that it
// doesn't know. A command without output flags reports its errors as text.
func UsageMode(ran *cobra.Command, args []string, getenv func(string) string) OutputMode {
	if ran.Flag(ModeJSON) == nil {
		return OutputMode{Format: "", Agent: false}
	}

	again := new(cobra.Command)
	again.FParseErrWhitelist.UnknownFlags = true
	flags := RegisterOutputFlags(again)
	_ = again.ParseFlags(args)

	// A terminal makes no difference, because human and plain errors are the same. Flags
	// that contradict each other choose no format, so their error is text.
	mode, _ := flags.Mode(getenv, false)

	return mode
}

// IsAgent reports whether the environment has a variable that agents set.
func IsAgent(getenv func(string) string) bool {
	return getenv("AI_AGENT")+getenv("CLAUDECODE")+getenv("CODEX_THREAD_ID") != ""
}

func (opts *OutputFlags) resolveFormat(output string, agent, stdoutTTY bool) (string, error) {
	explicit := opts.root.PersistentFlags().Changed("format")
	if opts.conflict(explicit) {
		return "", &FlagError{Err: errConflict, hint: opts.root.CommandPath() + " --help"}
	}

	switch {
	case opts.json:
		return ModeJSON, nil
	case opts.plain:
		return ModePlain, nil
	case explicit:
		return validateFormat("--format", opts.format)
	case output != "":
		return validateFormat("AFAKT_OUTPUT", output)
	case agent:
		return ModeJSON, nil
	case stdoutTTY:
		return ModeHuman, nil
	default:
		return ModePlain, nil
	}
}

func (opts *OutputFlags) conflict(explicit bool) bool {
	return opts.json && opts.plain ||
		explicit && opts.json && opts.format != ModeJSON ||
		explicit && opts.plain && opts.format != ModePlain
}

func validateFormat(source, format string) (string, error) {
	switch format {
	case ModeHuman, ModePlain, ModeJSON:
		return format, nil
	default:
		err := new(FlagError)
		err.Err = fmt.Errorf("%s: %w", source, errFormat)

		return "", err
	}
}
