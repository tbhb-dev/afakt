// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package factory

import (
	"errors"
	"io"
	"os"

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

	mode, err := flags.Mode(deps.Getenv, terminal)
	result.OutputMode = mode

	return result, errors.Join(err)
}

// Getenv returns a variable of the environment, and nothing if it isn't set.
func (deps Factory) Getenv(key string) string {
	value, _ := deps.LookupEnv(key)

	return value
}

// Interactive reports whether a command may ask questions: a person sees them on stderr
// and can answer on stdin, in human mode, and neither an agent nor CI runs the command.
func Interactive(stdin *os.File, stderr io.Writer, getenv func(string) string) bool {
	screen, ok := stderr.(*os.File)

	return ok && term.IsTerminal(int(stdin.Fd())) && term.IsTerminal(int(screen.Fd())) &&
		!cmdutil.IsAgent(getenv) && getenv("CI") == "" &&
		(getenv("AFAKT_OUTPUT") == "" || getenv("AFAKT_OUTPUT") == cmdutil.ModeHuman)
}

// Animates reports whether a command may overwrite a line on stderr: a person watches it,
// in a terminal that can show that, and hasn't asked for less motion.
func Animates(stdin *os.File, stderr io.Writer, getenv func(string) string) bool {
	kind := getenv("TERM")

	return Interactive(stdin, stderr, getenv) && kind != "" && kind != "dumb" &&
		getenv("ACCESSIBLE")+getenv("REDUCED_MOTION")+getenv("PREFERS_REDUCED_MOTION") == ""
}
