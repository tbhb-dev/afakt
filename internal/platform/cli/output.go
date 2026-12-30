// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"errors"
	"fmt"
	"strings"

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
	prefix      string // Of the program's environment variables.
}

// RegisterOutputFlags adds selectors inherited by all commands. The program's environment
// variables start with prefix, such as AFAKT_.
func RegisterOutputFlags(root *cobra.Command, prefix string) *OutputFlags {
	opts := new(OutputFlags)
	opts.root, opts.prefix = root, prefix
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
	format, err := opts.resolveFormat(getenv(opts.variable()), agent, stdoutTTY)

	return OutputMode{Format: format, Agent: agent}, err
}

// LenientMode is Mode for a command that has to work with a broken setting, such as
// version: a variable with an unknown format counts as unset.
func (opts *OutputFlags) LenientMode(
	getenv func(string) string, stdoutTTY bool,
) (OutputMode, error) {
	return opts.Mode(func(key string) string {
		value := getenv(key)

		_, err := validateFormat(key, value)
		if key == opts.variable() && err != nil {
			return ""
		}

		return value
	}, stdoutTTY)
}

// UsageMode returns the output format for err, a usage error of the command ran. A
// command without output flags reports its errors as text.
func (opts *OutputFlags) UsageMode(
	ran *cobra.Command, err error, args []string, getenv func(string) string,
) OutputMode {
	// If the error is about the output flags themselves, the command chose no format.
	if ran.Flag(ModeJSON) == nil || errors.Is(err, errConflict) || errors.Is(err, errFormat) {
		return OutputMode{Format: "", Agent: false}
	}

	// A terminal makes no difference, because human and plain errors are the same. Flags
	// that contradict each other choose no format, so their error is text.
	mode, _ := readOutputFlags(ran, args, opts.prefix).Mode(getenv, false)

	return mode
}

// variable names the environment variable that selects the format.
func (opts *OutputFlags) variable() string { return opts.prefix + "OUTPUT" }

// readOutputFlags finds the output flags in args and skips what's wrong with the rest,
// because Cobra stops at the first wrong flag of the command ran.
func readOutputFlags(ran *cobra.Command, args []string, prefix string) *OutputFlags {
	cmd := new(cobra.Command)
	flags := RegisterOutputFlags(cmd, prefix)

	for len(args) > 0 && args[0] != "--" {
		word, long := strings.CutPrefix(args[0], "--")
		name, _, attached := strings.Cut(word, "=")
		flag := ran.Flag(name)
		used := 1

		// The next word is this flag's value, even if it looks like a flag.
		if long && flag != nil && !attached && flag.NoOptDefVal == "" && len(args) > used {
			used++
		}

		// This only succeeds for an output flag.
		_ = cmd.ParseFlags(args[:used])
		args = args[used:]
	}

	return flags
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
		return validateFormat(opts.variable(), output)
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
