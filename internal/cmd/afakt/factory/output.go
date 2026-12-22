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
	env := make(map[string]string)

	for _, key := range []string{"AFAKT_OUTPUT", "AI_AGENT", "CLAUDECODE"} {
		env[key], _ = deps.LookupEnv(key)
	}

	var result ReadOutput

	file, ok := out.(*os.File)

	terminal := ok && term.IsTerminal(int(file.Fd()))
	if terminal {
		result.Width, _, _ = term.GetSize(int(file.Fd()))
	}

	mode, err := flags.Mode(env, terminal)
	result.OutputMode = mode

	return result, errors.Join(err)
}
