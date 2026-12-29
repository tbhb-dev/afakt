// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/guest/agent"
)

// diffGuest is a guest whose workspace is a real repository.
type diffGuest struct {
	*machine

	workspace, scratch string
	from               string // The commit that the workspace started from.
}

func git(t *testing.T, folder string, args ...string) string {
	t.Helper()

	command := exec.CommandContext(t.Context(), "git")
	command.Args = append(command.Args, args...)
	command.Dir = folder
	command.Env = append(command.Environ(),
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.invalid",
		"GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.invalid")

	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}

	return strings.TrimSpace(string(out))
}

func write(t *testing.T, folder, name string, content []byte) {
	t.Helper()

	path := filepath.Join(folder, name)

	err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, content, 0o600))
	if err != nil {
		t.Fatal(err)
	}
}

func newDiffGuest(t *testing.T) diffGuest {
	t.Helper()

	workspace, scratch := t.TempDir(), t.TempDir()
	git(t, workspace, "init", "-q")
	write(t, workspace, "a", []byte("one\n"))
	write(t, workspace, ".gitignore", []byte("out/\n"))
	git(t, workspace, "add", "-A")
	git(t, workspace, "commit", "-qm", "start")

	return diffGuest{signIn(t, func(config *agent.Config, _ *guestconn.Config) {
		config.Workload.Workspace, config.Scratch = workspace, scratch
	}), workspace, scratch, git(t, workspace, "rev-parse", "HEAD")}
}

// diff makes a call. It returns the patch, the answer, and why the call failed:
// the guest's reason, or the host's error.
func (g diffGuest) diff(
	ctx context.Context, from string, limit int,
) (string, guestv1.WorkspaceDiffResult, string) {
	var (
		out     bytes.Buffer
		result  guestv1.WorkspaceDiffResult
		refusal *guestconn.GuestError
	)

	err := g.Call(ctx, "workspaceDiff", guestconn.Diff{From: from, Out: &out, Limit: limit}, &result)

	switch {
	case errors.As(err, &refusal):
		return out.String(), result, refusal.Data.Reason + ": " + refusal.Message
	case err != nil:
		return out.String(), result, err.Error()
	default:
		return out.String(), result, ""
	}
}

// end starts process 1, and has it end.
func (g diffGuest) end(t *testing.T) {
	t.Helper()

	_, _ = g.start(t, main, "exit 0")
	<-g.exits
}

// clean waits until the guest has no temporary folder anymore.
func (g diffGuest) clean(t *testing.T) {
	t.Helper()

	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		left, err := os.ReadDir(g.scratch)
		if err == nil && len(left) == 0 {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("the guest left %v: %v", left, err)
		}
	}
}

// The host gets the whole change as one patch that applies to the commit, and
// hears what isn't in it. A size above one frame also needs more than one window.
func TestDiff(t *testing.T) {
	t.Parallel()

	guest := newDiffGuest(t)
	clone := t.TempDir()
	git(t, clone, "clone", "-q", guest.workspace, ".")

	write(t, guest.workspace, "a", []byte("committed\n"))
	git(t, guest.workspace, "commit", "-qam", "checkpoint")

	noise := make([]byte, 0, 1<<20)
	for i := range cap(noise) / 8 {
		noise = fmt.Appendf(noise, "%08x", i*2654435761%(1<<32))
	}

	write(t, guest.workspace, "deep/noise", noise)
	write(t, guest.workspace, "out/ignored", nil)
	git(t, guest.workspace, "init", "-q", "inner")
	write(t, guest.workspace, "inner/file", nil)
	guest.end(t)

	patch, left, failed := guest.diff(t.Context(), guest.from, 8<<20)
	if failed != "" || !slices.Equal(left.NestedRepositories, []string{"inner"}) ||
		left.IgnoredNewFiles != 1 || left.Bytes != len(patch) || len(patch) < len(noise) {
		t.Fatalf("%d bytes, %+v, %s", len(patch), left, failed)
	}

	guest.clean(t)
	write(t, filepath.Dir(clone), "patch", []byte(patch))
	git(t, clone, "apply", "--index", filepath.Join(filepath.Dir(clone), "patch"))

	changed := git(t, clone, "status", "--porcelain")
	if changed != "M  a\nA  deep/noise" {
		t.Errorf("the patch changed %q", changed)
	}

	for _, name := range []string{"a", "deep/noise"} {
		got, _ := os.ReadFile(filepath.Join(clone, name)) //nolint:gosec // The test's own.

		want, err := os.ReadFile(filepath.Join(guest.workspace, name)) //nolint:gosec // As above.
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("%s has %d bytes, want %d: %v", name, len(got), len(want), err)
		}
	}
}

// Property: no patch comes out while a program can run, from anything but a
// commit, over the limit, or after the time. Nothing is left in the guest then.
func TestDiffRefused(t *testing.T) {
	t.Parallel()

	guest := newDiffGuest(t)
	write(t, guest.workspace, "a", []byte("changed\n"))

	expect := func(ctx context.Context, from string, limit int, want string) {
		t.Helper()

		_, _, failed := guest.diff(ctx, from, limit)
		if want == "" && failed != "" || !strings.Contains(failed, want) {
			t.Errorf("got %q, want %q", failed, want)
		}

		guest.clean(t)
	}

	expect(t.Context(), guest.from, 1<<20, "workspace_not_ready")

	first, _ := guest.start(t, main, loop)
	_, _ = first.ReadFrame() // Process 1 now takes the signal.

	expect(t.Context(), guest.from, 1<<20, "container_running")
	guest.ask(t, "signal", guestv1.SignalParams{ //nolint:exhaustruct_v5 // The container.
		Container: new(main), Signal: "TERM",
	})
	<-guest.exits

	expect(t.Context(), guest.from, 1<<20, "")
	expect(t.Context(), guest.from, 10, guestconn.ErrTooLarge.Error())
	expect(t.Context(), "HEAD", 1<<20, "bad_from")
	expect(t.Context(), strings.Repeat("1", 40), 1<<20, "bad_from")
	expect(t.Context(), git(t, guest.workspace, "rev-parse", "HEAD^{tree}"), 1<<20, "bad_from")

	// Git waits for a pipe of the agent's until the guest's time is over.
	write(t, guest.workspace, "deep/file", nil)

	err := syscall.Mkfifo(filepath.Join(guest.workspace, "deep/.gitignore"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	limited, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()

	expect(limited, guest.from, 1<<20, "deadline_exceeded")

	// A caller that leaves cancels the guest's work too, which has no other end.
	leaving, leave := context.WithCancel(t.Context())
	time.AfterFunc(time.Second, leave)
	expect(leaving, guest.from, 1<<20, context.Canceled.Error())

	if got := guest.ask(t, "health", struct{}{}); !strings.Contains(got, "uptime_ms") {
		t.Errorf("the session is over: %s", got)
	}
}
