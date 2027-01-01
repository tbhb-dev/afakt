// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hosttest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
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

	err := g.Call(
		ctx,
		"workspaceDiff",
		guestconn.Diff{From: from, Out: &out, Limit: limit},
		&result,
	)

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

	same(t, clone, guest.workspace, "a", "deep/noise")
}

// same compares files of two folders.
func same(t *testing.T, one, other string, names ...string) {
	t.Helper()

	for _, name := range names {
		got, failed := fs.ReadFile(os.DirFS(one), name)
		want, err := fs.ReadFile(os.DirFS(other), name)

		if errors.Join(failed, err) != nil || !bytes.Equal(got, want) {
			t.Errorf("%s has %d bytes, want %d", name, len(got), len(want))
		}
	}
}

// refused makes a call that has to fail with want, or to work without one. Nothing
// is left in the guest then.
func (g diffGuest) refused(ctx context.Context, t *testing.T, from string, limit int, want string) {
	t.Helper()

	_, _, failed := g.diff(ctx, from, limit)
	if want == "" && failed != "" || !strings.Contains(failed, want) {
		t.Errorf("got %q, want %q", failed, want)
	}

	g.clean(t)
}

// Property: no patch comes out while a program can run, from anything but a
// commit, or over the limit.
func TestDiffRefused(t *testing.T) {
	t.Parallel()

	guest := newDiffGuest(t)
	write(t, guest.workspace, "a", []byte("changed\n"))

	guest.refused(t.Context(), t, guest.from, 1<<20, "workspace_not_ready")

	first, _ := guest.start(t, main, loop)
	_, _ = first.ReadFrame() // Process 1 now takes the signal.

	guest.refused(t.Context(), t, guest.from, 1<<20, "container_running")
	guest.ask(t, "signal", guestv1.SignalParams{
		UnderscoreMeta: nil, Container: new(main), Signal: guestv1.SignalNameTERM, TaskId: nil,
	})
	<-guest.exits

	guest.refused(t.Context(), t, guest.from, 1<<20, "")
	guest.refused(t.Context(), t, guest.from, 10, guestconn.ErrTooLarge.Error())

	tree := git(t, guest.workspace, "rev-parse", "HEAD^{tree}")
	for _, from := range []string{"HEAD", strings.Repeat("1", 40), tree} {
		guest.refused(t.Context(), t, from, 1<<20, "bad_from")
	}

	write(t, guest.workspace, ".git/HEAD", []byte("ref: refs/heads/.invalid\n"))
	guest.refused(t.Context(), t, guest.from, 1<<20, "bad_head")
}

func pipe(t *testing.T, folder, name string) {
	t.Helper()

	err := syscall.Mkfifo(filepath.Join(folder, name), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

// deletes makes a patch, which has to delete a file and to have nothing of the
// secret.
func (g diffGuest) deletes(t *testing.T) {
	t.Helper()

	patch, _, failed := g.diff(t.Context(), g.from, 1<<20)
	deleted := strings.Contains(patch, "deleted file")

	if failed != "" || !deleted || strings.Contains(patch, "root:") {
		t.Errorf("got %q, %q", patch, failed)
	}
}

// Property: the call ends by its time, and when its caller leaves. What Git can't
// add in place of a tracked file is left out, and the session goes on.
func TestDiffEnds(t *testing.T) {
	t.Parallel()

	guest := newDiffGuest(t)
	guest.end(t)

	for _, replace := range []func(){
		func() { pipe(t, guest.workspace, "a") },
		func() { git(t, guest.workspace, "init", "-q", "a") },
	} {
		err := os.RemoveAll(filepath.Join(guest.workspace, "a"))
		if err != nil {
			t.Fatal(err)
		}

		replace()
		guest.deletes(t)
	}

	// Git refuses a link with this name, and the host gets nothing of its target.
	outside := t.TempDir()
	link := filepath.Join(guest.workspace, ".gitmodules")

	write(t, outside, "secret", []byte("root:secret"))

	err := errors.Join(os.RemoveAll(filepath.Join(guest.workspace, "a")),
		os.Symlink(filepath.Join(outside, "secret"), link))
	if err != nil {
		t.Fatal(err)
	}

	guest.deletes(t)

	err = os.Remove(link)
	if err != nil {
		t.Fatal(err)
	}

	// Git waits for a pipe of the agent's until the guest's time is over.
	write(t, guest.workspace, "deep/file", nil)
	pipe(t, guest.workspace, "deep/.gitignore")

	limited, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()

	guest.refused(limited, t, guest.from, 1<<20, "deadline_exceeded")

	// A caller that leaves cancels the guest's work too, which has no other end.
	leaving, leave := context.WithCancel(t.Context())
	time.AfterFunc(time.Second, leave)
	guest.refused(leaving, t, guest.from, 1<<20, context.Canceled.Error())

	if got := guest.ask(t, "health", struct{}{}); !strings.Contains(got, "uptime_ms") {
		t.Errorf("the session is over: %s", got)
	}
}
