// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package exec_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/cmd/afakt/factory"
	"go.tbhb.dev/afakt/internal/cmd/afakt/workload/exec"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

var errMemory = errors.New(
	"if nobody killed the command, the workload may have run out of memory; " +
		"run 'afakt workload exec --local demo -- dmesg' to check",
)

type killed struct {
	factory.LocalWorkloads //exhaustruct:optional

	reason error
}

func (k killed) Exec(
	context.Context, string, []string, io.Reader, io.Writer, io.Writer,
) (int, error) {
	return 137, k.reason
}

func TestExitStatus(t *testing.T) {
	t.Parallel()

	var (
		stderr strings.Builder
		mode   cmdutil.OutputMode
	)

	err := exec.Run(
		t.Context(),
		killed{reason: errMemory},
		"demo",
		[]string{"true"},
		nil,
		io.Discard,
		io.Discard,
	)
	status := cmdutil.Exit(err, &stderr, mode)

	if status != 137 ||
		stderr.String() != "error: child-exit: "+errMemory.Error()+": child exited with status 137\n" {
		t.Fatalf("status %d, stderr %q", status, &stderr)
	}
}
