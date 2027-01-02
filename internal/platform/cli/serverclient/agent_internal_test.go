// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverclient

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/pflag"

	"go.tbhb.dev/afakt/internal/platform/agentdetect"
	"go.tbhb.dev/afakt/internal/platform/cli"
)

func noVariables(string) string { return "" }

// codex is a detector that finds an agent with its harness only.
func codex(func(string) string) (agentdetect.Agent, bool) {
	var agent agentdetect.Agent

	agent.Harness = "codex"

	return agent, true
}

// found is a detector that finds this, as the values of a harness.
func found(agent agentdetect.Agent, ok bool) detector {
	return func(func(string) string) (agentdetect.Agent, bool) { return agent, ok }
}

// A plain terminal has no header, whatever variables it inherits.
func TestAgentHeader(t *testing.T) {
	t.Parallel()

	agent := agentdetect.Agent{
		Harness: "codex:0.180.0", Session: "s", Subagent: "t", Model: "openai:m",
		Effort: "high", Surface: "cli",
	}
	want := "harness=codex:0.180.0;session=s;subagent=t;model=openai:m;effort=high;surface=cli"

	if got := agentHeader(noVariables, found(agent, true)); got != want {
		t.Errorf("the header is %q, want %q", got, want)
	}

	if got := agentHeader(noVariables, found(agent, false)); got != "" {
		t.Errorf("without an agent, the header is %q", got)
	}
}

// A detection that fails or hangs leaves the header out, and holds up no command.
func TestAgentHeaderFails(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})

	t.Cleanup(func() { close(release) })

	for name, detect := range map[string]detector{
		"panic": func(func(string) string) (agentdetect.Agent, bool) { panic("a test") },
		"hang": func(getenv func(string) string) (agentdetect.Agent, bool) {
			<-release

			return codex(getenv)
		},
	} {
		started := time.Now()
		got := agentHeader(noVariables, detect)

		// Far over the limit, so that a busy machine doesn't fail it.
		if waited := time.Since(started); got != "" || waited > 20*detectLimit {
			t.Errorf("with a %s, the header is %q after %s", name, got, waited)
		}
	}

	if detectLimit != 50*time.Millisecond {
		t.Errorf("a command can wait %s for the detection", detectLimit)
	}
}

// Detection runs once for a command, and only for one that calls the server.
func TestDetectsOnce(t *testing.T) {
	t.Parallel()

	var process cli.Process

	process.LookupEnv = func(string) (string, bool) {
		return filepath.Join(t.TempDir(), "server.sock"), true
	}
	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	AddFlags(flags)

	detections := 0

	session := newSession(process, flags,
		func(getenv func(string) string) (agentdetect.Agent, bool) {
			detections++

			return codex(getenv)
		})

	_ = session.Invocation()

	if detections != 0 {
		t.Error("a message detects the agent")
	}

	for range 2 {
		_, err := session.Client()
		if err != nil {
			t.Fatal(err)
		}
	}

	if detections != 1 {
		t.Errorf("two clients detect %d times", detections)
	}
}
