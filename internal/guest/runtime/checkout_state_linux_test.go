// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package runtime //nolint:testpackage // Uses the made-up containerd's types.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

const (
	// reads takes the whole bundle, and fails if there's a file fail.
	reads   = `cat >/dev/null; [ ! -e "$1/fail" ] || exit 5; exit 0;`
	startIt = `{"name":"main"}`
	// byShutdown names the case and the step that end a checkout with a shutdown.
	byShutdown = "shutdown"
)

// serves makes serve the workload's Serve. The channel closes once it's called,
// which is after the script of a checkout has started.
func serves(subject *Workload, serve serveFunc) <-chan struct{} {
	called := make(chan struct{})
	once := sync.OnceFunc(func() { close(called) })
	subject.Serve = func(id string, tunnel guestv1.ExecTunnel, task *hostconn.Task) error {
		once()

		return serve(id, tunnel, task)
	}

	return called
}

// A cancel, the time limit and a shutdown each end a checkout that runs, and
// block the workload.
func TestCheckoutCut(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		limit  time.Duration
		cut    func(*Workload, context.CancelFunc) error
		reason string
		start  string
	}{
		"canceled": {time.Minute, func(_ *Workload, cancel context.CancelFunc) error {
			cancel()

			return nil
		}, wasCanceled, startBlocked},
		"time limit": {time.Second, func(*Workload, context.CancelFunc) error {
			return nil
		}, outOfTime, startBlocked},
		byShutdown: {time.Minute, func(subject *Workload, _ context.CancelFunc) error {
			return subject.Stop(context.Background())
		}, refusedShutdown, refusedShutdown},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repo, got := source(t, "sha1"), make(chan taken, 1)
			subject, daemon := fresh(t, command)
			running := serves(subject, feeds(repo.bundle, stillOpen, got))

			ctx, cancel := context.WithTimeout(t.Context(), test.limit)
			defer cancel()

			done := make(chan error, 1)

			go func() {
				_, err := subject.WorkspaceCheckout(ctx, repo.params())
				done <- err
			}()

			<-running

			_, during := call(t, subject.ContainerStart, startIt)
			stopped := test.cut(subject, cancel)

			if name == byShutdown && subject.checkout.running() {
				t.Error("Stop returned while the checkout ran")
			}

			reason, _ := failureOf(<-done)
			_, after := call(t, subject.ContainerStart, startIt)
			task := <-got

			if stopped != nil || during != "checkout_running" || reason != test.reason ||
				after != test.start || task.code != nil {
				t.Error(stopped, during, reason, after, task)
			}

			if left := leftovers(t, subject, daemon); left != "" {
				t.Error(left)
			}
		})
	}
}

// A checkout that's canceled before it can run blocks the workload too.
func TestCheckoutCanceledEarly(t *testing.T) {
	t.Parallel()

	repo := source(t, "sha1")
	subject, daemon := fresh(t, command)
	subject.Serve = feeds(repo.bundle, sentEnd, nil)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := subject.WorkspaceCheckout(ctx, repo.params())
	reason, _ := failureOf(err)
	_, after := call(t, subject.ContainerStart, startIt)

	if reason != wasCanceled || after != startBlocked || leftovers(t, subject, daemon) != "" {
		t.Error(reason, after, leftovers(t, subject, daemon))
	}
}

// A host that doesn't read what a checkout prints holds it up until the time
// limit, and no longer.
func TestCheckoutOutputNotRead(t *testing.T) {
	t.Parallel()

	repo := source(t, "sha1")
	subject, daemon := fresh(t, command)
	daemon.before[copyContainer] = "head -c 30000000 /dev/zero >&2;"
	release := make(chan struct{})
	read := feeds(repo.bundle, stillOpen, nil)
	subject.Serve = func(id string, tunnel guestv1.ExecTunnel, task *hostconn.Task) error {
		<-release

		return read(id, tunnel, task)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()

	_, err := subject.WorkspaceCheckout(ctx, repo.params())
	reason, _ := failureOf(err)

	close(release)

	if reason != outOfTime {
		t.Error(reason, err)
	}

	// The log goes once the streams have ended.
	for deadline := time.Now().Add(5 * time.Second); leftovers(t, subject, daemon) != ""; {
		if time.Now().After(deadline) {
			t.Fatal(leftovers(t, subject, daemon))
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// A process that the script has left behind has ended before the answer.
func TestCheckoutLeftBehind(t *testing.T) {
	t.Parallel()

	repo := source(t, "sha1")
	subject, daemon := fresh(t, command)
	note := t.TempDir() + "/pid"
	daemon.before[copyContainer] = "sleep 60 & echo $! >" + note + ";"
	subject.Serve = feeds(repo.bundle, sentEnd, nil)

	began := time.Now()
	_, reason, text := checked(t, subject, repo.params())
	data, err := os.ReadFile(note) //nolint:gosec // The test's file.
	pid, number := strconv.Atoi(strings.TrimSpace(string(data)))

	if errors.Join(err, number) != nil || reason != "" || time.Since(began) > 30*time.Second {
		t.Fatal(err, number, reason, text)
	}

	// It's gone, or a zombie that waits for its new parent.
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil || strings.Contains(string(stat), ") Z ") {
			return
		}

		if time.Now().After(deadline) {
			t.Fatal("it still runs:", string(stat))
		}
	}
}

// A repeat gets the first answer, also while the checkout runs, and reads no
// bundle again.
func TestCheckoutRepeat(t *testing.T) {
	t.Parallel()

	for _, fail := range []bool{false, true} {
		got, repo := repeated(t, fail)

		want := " " + repo.commit
		if fail {
			want = failedReason + " "
		}

		if !slices.Equal(got, []string{want, want, want}) {
			t.Error(fail, got)
		}
	}
}

// repeated makes a checkout that fails or not, and a repeat of it while it runs
// and one after it. It returns their answers.
func repeated(t *testing.T, fail bool) ([]string, repository) {
	t.Helper()

	repo := source(t, "sha1")
	subject, daemon := fresh(t, command)
	daemon.before[copyContainer], daemon.before[verifyContainer] = reads, "exit 0;"
	release, served := make(chan struct{}), 0
	whole := feeds(repo.bundle, sentEnd, nil)
	running := serves(
		subject,
		func(id string, tunnel guestv1.ExecTunnel, task *hostconn.Task) error {
			served++

			<-release

			return whole(id, tunnel, task)
		},
	)
	answers := make(chan string, 3)
	run := func(params guestv1.WorkspaceCheckoutParams) {
		result, err := subject.WorkspaceCheckout(t.Context(), params)
		reason, _ := failureOf(err)

		answers <- reason + " " + result.Commit
	}

	go run(repo.params())

	<-running

	again := repo.params()
	again.UnderscoreMeta = new(guestv1.Meta)
	again.UnderscoreMeta.TimeoutMs = new(60_000)

	go run(again)

	refusedRepeats(t, subject, repo)

	if fail {
		err := os.WriteFile(subject.Workspace+"/fail", nil, 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	close(release)

	first, second := <-answers, <-answers

	run(repo.params())

	got := []string{first, second, <-answers}

	_, made := daemon.containers()
	copies := len(slices.DeleteFunc(made, func(name string) bool { return name != copyContainer }))

	if served != 1 || copies != 1 {
		t.Error(fail, served, copies)
	}

	return got, repo
}

// refusedRepeats makes, while the checkout runs, a repeat that stops waiting,
// which doesn't cancel the checkout, and a call with other values.
func refusedRepeats(t *testing.T, subject *Workload, repo repository) {
	t.Helper()

	short, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()

	_, err := subject.WorkspaceCheckout(short, repo.params())
	waited, _ := failureOf(err)

	other := repo.params()
	other.Id = "other"
	_, refusal, _ := checked(t, subject, other)

	if waited != outOfTime || refusal != exists {
		t.Error(waited, refusal)
	}
}

func TestCheckoutOrder(t *testing.T) {
	t.Parallel()

	repo := source(t, "sha1")
	subject, daemon, ended := workload(t)
	_, reason, _ := checked(t, subject, repo.params())
	got := []string{reason} //nolint:prealloc // It grows as the calls are made.

	_, _ = call(t, subject.ContainerCreate, command)
	_, started := call(t, subject.ContainerStart, startIt)
	_, reason, _ = checked(t, subject, repo.params())
	got = append(got, started, reason)

	daemon.exit(0)
	<-ended

	_, reason, _ = checked(t, subject, repo.params())
	got = append(got, reason)

	stopped := subject.Stop(t.Context())
	_, reason, _ = checked(t, subject, repo.params())
	got = append(got, reason)

	if stopped != nil || !slices.Equal(got, []string{
		noContainer, worked, startedOnce, startedOnce, refusedShutdown,
	}) {
		t.Error(stopped, got)
	}
}
