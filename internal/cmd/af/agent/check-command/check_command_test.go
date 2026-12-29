// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package checkcommand_test

import (
	"context"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	checkcommand "go.tbhb.dev/afakt/internal/cmd/af/agent/check-command"
	"go.tbhb.dev/afakt/internal/cmd/af/factory"
	"go.tbhb.dev/afakt/internal/cmdutil"
)

const cancelled = "cancelled"

const hook = `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"make"}}`

func TestHookDeadline(t *testing.T) {
	t.Parallel()

	for _, stall := range []string{"input", "parser", "log", "output", cancelled} {
		t.Run(stall, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) { stalledHook(t, stall) })
		})
	}
}

func stalledHook(t *testing.T, stall string) {
	t.Helper()

	reader, writer := io.Pipe()
	defer func() {
		_ = reader.Close()
		_ = writer.Close()
	}()

	var deps factory.Factory

	var stderr strings.Builder

	deps.Stderr, deps.Stdout = &stderr, io.Discard
	deps.Getenv = func(string) string { return "" }
	deps.Refused = func(string, string) (string, error) {
		if stall == "parser" {
			_, _ = reader.Read(make([]byte, 1))
		}

		return "make", nil
	}
	deps.LogRefusal = func(string) {
		if stall == "log" {
			_, _ = writer.Write([]byte("line"))
		}
	}

	var input io.Reader = strings.NewReader(hook)

	switch stall {
	case "input", cancelled:
		input = reader
	case "output":
		deps.Stdout = writer
	}

	want := "timed out after 5 seconds"
	if stall == cancelled {
		want = "interrupted"
	}

	checkDeadline(t, deps, input, stall == cancelled)

	if !strings.Contains(stderr.String(), want) {
		t.Errorf("missing %q on stderr: %q", want, stderr.String())
	}
}

func checkDeadline(t *testing.T, deps factory.Factory, input io.Reader, interrupt bool) {
	t.Helper()

	var output cmdutil.OutputMode

	cmd := checkcommand.NewCmdCheckCommand(deps)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{})
	cmd.SetIn(input)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	want := 5 * time.Second

	if interrupt {
		cancel()

		want = 0
	}

	start := time.Now()
	err := cmd.ExecuteContext(ctx)
	status := cmdutil.Exit(err, deps.Stderr, output)

	synctest.Wait()

	if elapsed := time.Since(start); status != 2 || elapsed != want {
		t.Fatalf("exit %d after %v", status, elapsed)
	}
}
