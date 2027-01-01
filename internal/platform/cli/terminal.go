// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"errors"
	"io"
	"os"

	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/platform/agentdetect"
)

// ReadOutput is the output selection of one data read.
type ReadOutput struct {
	OutputMode

	Width int // The terminal's columns, or zero when the output isn't a terminal.
}

// ReadOutput resolves the output of a data read that writes to out.
func (p Process) ReadOutput(flags *OutputFlags, out io.Writer) (ReadOutput, error) {
	var result ReadOutput

	terminal := IsTerminal(out)
	if file, ok := out.(*os.File); ok && terminal {
		result.Width, _, _ = term.GetSize(int(file.Fd()))
	}

	mode, err := flags.Mode(p.Getenv, terminal)
	result.OutputMode = mode

	return result, errors.Join(err)
}

// IsTerminal reports whether stream, an input or an output of a command, is a terminal.
func IsTerminal(stream any) bool {
	file, ok := stream.(*os.File)

	return ok && term.IsTerminal(int(file.Fd()))
}

// Interactive reports whether a command may ask questions: a person sees them on stderr
// and can answer on stdin, in human mode, and neither an agent nor CI runs the command.
func (opts *OutputFlags) Interactive(
	stdin io.Reader, stderr io.Writer, getenv func(string) string,
) bool {
	output := getenv(opts.variable())

	return IsTerminal(stdin) && IsTerminal(stderr) && !agentdetect.Marked(getenv) &&
		getenv("CI") == "" && (output == "" || output == ModeHuman)
}
