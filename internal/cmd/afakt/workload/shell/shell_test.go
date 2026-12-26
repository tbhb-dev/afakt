// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package shell_test

import (
	"context"
	"io"
	"os"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/shell"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

type killed struct {
	factory.LocalWorkloads //exhaustruct:optional

	reason error
}

func (k killed) Terminal(
	context.Context, string, string, []string, *os.File, io.Writer, io.Writer,
) (int, error) {
	return 137, k.reason
}

func TestExitStatus(t *testing.T) {
	t.Parallel()

	const message = "the workload's main process ended with status 0, and that ends every command in the workload"

	for _, test := range []struct {
		reason error
		stderr string
	}{
		{reason: nil, stderr: ""},
		{
			reason: cmdutil.NewCodeError("main-process-ends-first", message),
			stderr: "error: main-process-ends-first: " + message + "\n",
		},
	} {
		var (
			stderr strings.Builder
			mode   cmdutil.OutputMode
		)

		err := shell.Run(
			t.Context(),
			killed{reason: test.reason},
			"demo",
			"",
			nil,
			io.Discard,
			io.Discard,
		)
		status := cmdutil.Exit(err, &stderr, mode)

		if status != 137 || stderr.String() != test.stderr {
			t.Errorf("status %d, stderr %q", status, &stderr)
		}
	}
}
