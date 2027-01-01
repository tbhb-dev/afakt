// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli

import (
	"errors"
	"io"
	"os"
	"strings"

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

	terminal := IsTerminal(out)
	result.Width = TerminalWidth(out)

	mode, err := flags.Mode(p.Getenv, terminal)
	result.OutputMode = mode

	return result, errors.Join(err)
}

// TerminalWidth returns the columns of a terminal, or zero for another stream.
func TerminalWidth(stream any) int {
	file, ok := stream.(*os.File)
	if !ok || !IsTerminal(file) {
		return 0
	}

	width, _, _ := term.GetSize(int(file.Fd()))

	return width
}

// Field formats a line of terminal data. Longer values continue on indented lines
// when the stream has a width. Control characters in the value are spelled out.
func Field(width int, label, raw string) string {
	const indent = "  "

	value := EscapeASCII(raw)
	line := label + ": " + value

	if width <= len(indent) || len(line) <= width {
		return line + "\n"
	}

	var shown strings.Builder

	shown.WriteString(label + ":\n")

	for len(value) > 0 {
		count := min(len(value), width-len(indent))
		shown.WriteString(indent + value[:count] + "\n")
		value = value[count:]
	}

	return shown.String()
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

	return IsTerminal(stdin) && IsTerminal(stderr) && !marked(getenv) && getenv("CI") == "" &&
		(output == "" || output == ModeHuman)
}
