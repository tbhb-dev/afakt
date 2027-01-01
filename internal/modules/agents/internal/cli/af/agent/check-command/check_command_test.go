// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package checkcommand_test

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	checkcommand "go.tbhb.dev/afakt/internal/modules/agents/internal/cli/af/agent/check-command"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

const (
	cancelled = "cancelled"
	hook      = `{"hook_event_name":"PreToolUse","tool_name":"Bash","tool_input":{"command":"make"}}`
)

// options refuses every command with the same two lines, and has an empty environment.
func options() checkcommand.Options {
	var process cli.Process

	process.LookupEnv = func(string) (string, bool) { return "", false }

	return checkcommand.Options{
		Process:    process,
		Refused:    func(string, string) (string, error) { return "make\ntest", nil },
		LogRefusal: func(string) {},
	}
}

// Liveness: the command blocks by 5 seconds, whatever stalls.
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

	opts := options()
	if stall == "parser" {
		opts.Refused = func(string, string) (string, error) {
			_, _ = reader.Read(make([]byte, 1))

			return "make", nil
		}
	}

	if stall == "log" {
		opts.LogRefusal = func(string) { _, _ = writer.Write([]byte("line")) }
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	cmd := checkcommand.NewCmdCheckCommand(opts, checkcommand.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs([]string{})
	cmd.SetIn(strings.NewReader(hook))
	cmd.SetOut(io.Discard)

	want, message := 5*time.Second, "timed out after 5 seconds"

	switch stall {
	case "input":
		cmd.SetIn(reader)
	case "output":
		cmd.SetOut(writer)
	case cancelled:
		cmd.SetIn(reader)
		cancel()

		want, message = 0, "interrupted"
	}

	var stderr strings.Builder

	start := time.Now()
	status := cli.Exit(cmd.ExecuteContext(ctx), &stderr, cli.OutputMode{Format: "", Agent: false})

	synctest.Wait()

	if elapsed := time.Since(start); status != 2 || elapsed != want ||
		!strings.Contains(stderr.String(), message) {
		t.Fatalf("exit %d after %v: %q", status, elapsed, stderr.String())
	}
}

// Safety: a hook whose list refuses everything never passes silently, and malformed
// JSON blocks the call without an answer.
func FuzzHook(f *testing.F) {
	f.Add(hook)
	f.Add("not a hook call")
	f.Add(hook + "}") // A lenient decoder stops before the brace.
	f.Fuzz(func(t *testing.T, input string) {
		var out, log strings.Builder

		opts := options()
		opts.LogRefusal = func(line string) { log.WriteString(line) }
		cmd := checkcommand.NewCmdCheckCommand(opts, checkcommand.Run)
		cmd.SilenceErrors, cmd.SilenceUsage = true, true
		cmd.SetArgs([]string{})
		cmd.SetIn(strings.NewReader(input))
		cmd.SetOut(&out)

		status := cli.Exit(cmd.Execute(), io.Discard, cli.OutputMode{Format: "", Agent: false})
		line, logged := strings.CutPrefix(log.String(), "af: refused: ")
		denied := logged && strings.Count(line, "\n") == 1 &&
			strings.Contains(out.String(), `"permissionDecision":"deny"`)

		if (status != 0 || !denied) && (status != 2 || out.Len() != 0) {
			t.Errorf("exit %d, output %q, log %q", status, out.String(), log.String())
		}

		if !json.Valid([]byte(input)) && (status != 2 || out.Len() != 0) {
			t.Errorf("malformed JSON: exit %d, output %q", status, out.String())
		}
	})
}
