// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"errors"
	"io"
	"os"

	"golang.org/x/term"
)

// ReadOutput is the output selection of one data read.
type ReadOutput struct {
	OutputMode

	Width int // The terminal's columns, or zero when the output isn't a terminal.
}

// ReadOutput resolves the output of a data read that writes to out.
func (p Process) ReadOutput(flags *OutputFlags, out io.Writer) (ReadOutput, error) {
	var result ReadOutput

	file, ok := out.(*os.File)

	terminal := ok && term.IsTerminal(int(file.Fd()))
	if terminal {
		result.Width, _, _ = term.GetSize(int(file.Fd()))
	}

	mode, err := flags.Mode(p.Getenv, terminal)
	result.OutputMode = mode

	return result, errors.Join(err)
}

// Interactive reports whether a command may ask questions: a person sees them on stderr
// and can answer on stdin, in human mode, and neither an agent nor CI runs the command.
func Interactive(stdin io.Reader, stderr io.Writer, getenv func(string) string) bool {
	keys, typed := stdin.(*os.File)
	screen, seen := stderr.(*os.File)

	return typed && seen && term.IsTerminal(int(keys.Fd())) && term.IsTerminal(int(screen.Fd())) &&
		!IsAgent(getenv) && getenv("CI") == "" &&
		(getenv("AFAKT_OUTPUT") == "" || getenv("AFAKT_OUTPUT") == ModeHuman)
}
