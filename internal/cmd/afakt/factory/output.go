// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package factory

import (
	"errors"
	"io"
	"os"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/cmdutil"
)

// ReadOutput is the output selection of one data read.
type ReadOutput struct {
	cmdutil.OutputMode

	Width int // The terminal's columns, or zero when the output isn't a terminal.
}

// ReadOutput resolves the output of a data read that writes to out.
func (deps Factory) ReadOutput(flags *cmdutil.OutputFlags, out io.Writer) (ReadOutput, error) {
	var result ReadOutput

	file, ok := out.(*os.File)

	terminal := ok && term.IsTerminal(int(file.Fd()))
	if terminal {
		result.Width, _, _ = term.GetSize(int(file.Fd()))
	}

	mode, err := flags.Mode(func(key string) string {
		value, _ := deps.LookupEnv(key)

		return value
	}, terminal)
	result.OutputMode = mode

	return result, errors.Join(err)
}

// Interactive reports whether a command may ask questions: a person sees them on stderr
// and can answer on stdin, in human mode, and neither an agent nor CI runs the command.
func Interactive(stdin *os.File, stderr io.Writer, getenv func(string) string) bool {
	screen, ok := stderr.(*os.File)

	return ok && term.IsTerminal(int(stdin.Fd())) && term.IsTerminal(int(screen.Fd())) &&
		!cmdutil.IsAgent(getenv) && getenv("CI") == "" &&
		(getenv("AFAKT_OUTPUT") == "" || getenv("AFAKT_OUTPUT") == cmdutil.ModeHuman)
}

var (
	errNoInput = errors.New("-t needs -i too: give -it")
	errNoTTY   = errors.New("-t needs a terminal on standard input: in a script, leave -t out")
)

// CheckTerminal refuses -t without the input and the terminal that it needs.
func CheckTerminal(command *cobra.Command, input bool) error {
	if !input {
		return errors.Join(cmdutil.FlagErrorFunc(command, errNoInput))
	}

	stdin, ok := command.InOrStdin().(*os.File)
	if !ok || !term.IsTerminal(int(stdin.Fd())) {
		return errors.Join(cmdutil.FlagErrorFunc(command, errNoTTY))
	}

	return nil
}
