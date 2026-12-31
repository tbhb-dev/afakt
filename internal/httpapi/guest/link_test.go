// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/httpapi/guest"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	commit    = "0123456789012345678901234567890123456789"
	helloCall = "hello"
)

var (
	errGone    = errors.New("no\ntask")
	errLog     = errors.New("the log failed")
	errRunning = errors.New("containers run")
	errDisk    = errors.New("the disk is full")
)

func authorityPEM(t *testing.T) string {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	if key == nil {
		t.Fatal("no key")

		return ""
	}

	var template x509.Certificate

	template.SerialNumber, template.KeyUsage = big.NewInt(2), x509.KeyUsageCertSign
	template.IsCA, template.BasicConstraintsValid = true, true

	der, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}

	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: der}))
}

func container(t *testing.T) guestclient.ContainerCreate {
	t.Helper()

	args, dir, authority := []string{"/bin/true"}, "/workspace", authorityPEM(t)
	rules := guestclient.TaskSecurity{Landlock: guestclient.LandlockRulesWide}

	return guestclient.ContainerCreate{
		Name:          "main",
		Disk:          "image",
		Digest:        "sha256:" + strings.Repeat("a", 64),
		User:          "1000",
		Args:          &args,
		WorkingDir:    &dir,
		CaCertificate: &authority,
		Env:           nil,
		ImageEnv:      nil,
		Hold:          false,
		Names:         nil,
		Stdin:         false,
		Tty:           false,
		Security:      guestclient.Security{Exec: rules, Main: &rules},
	}
}

// command is a command with no more than its arguments.
func command(id string, args ...string) guestclient.Exec {
	return guestclient.Exec{
		Id: id, Command: guestclient.Command{Args: args, Dir: nil, Env: nil},
		Container: nil, Tty: nil, TtySize: nil,
	}
}

// ok fails the test unless a call was answered with this status.
func ok[T any, P interface {
	*T
	StatusCode() int
}](t *testing.T, want int, answer P, err error) {
	t.Helper()

	if err != nil || answer == nil {
		t.Fatal(err)
	}

	if answer.StatusCode() != want {
		t.Fatalf("want status %d, got %d", want, answer.StatusCode())
	}
}

// useContainer makes a container, and starts a command.
func useContainer(t *testing.T, session *guestclient.Session) {
	t.Helper()

	ctx := t.Context()
	api := session.API

	health, err := api.HealthWithResponse(ctx)
	ok(t, http.StatusOK, health, err)

	clock, err := api.SyncClockWithResponse(ctx, guestclient.Clock{Now: "2026-12-30T10:00:00.5Z"})
	ok(t, http.StatusNoContent, clock, err)

	created, err := api.CreateContainerWithResponse(ctx, container(t))
	ok(t, http.StatusOK, created, err)

	task, size := "main-process", guestclient.TtySize{Width: 80, Height: 24}

	started, err := api.StartContainerWithResponse(ctx, "main", guestclient.ContainerStart{
		TaskId: &task, TtySize: &size,
	})
	ok(t, http.StatusOK, started, err)

	run, err := api.ExecWithResponse(ctx, command("c1", "echo"))
	ok(t, http.StatusOK, run, err)

	signal := guestclient.Signal{Signal: guestclient.SignalNameTERM}

	signaled, err := api.SignalTaskWithResponse(ctx, "c1", signal)
	ok(t, http.StatusNoContent, signaled, err)

	contained, err := api.SignalContainerWithResponse(ctx, "main", signal)
	ok(t, http.StatusNoContent, contained, err)

	resized, err := api.ResizeTaskWithResponse(ctx, "c1", size)
	ok(t, http.StatusNoContent, resized, err)
}

// drain reads a task's output to its end, and names each event.
func drain(t *testing.T, output *guestclient.Output) []string {
	t.Helper()

	var got []string

	for {
		event, err := output.Next()
		if errors.Is(err, io.EOF) {
			break
		}

		if err != nil {
			t.Fatal(err)
		}

		text := string(event.Data)
		if event.Code != nil {
			text = strings.Repeat("!", *event.Code)
		}

		got = append(got, string(event.Type)+" "+text)
	}

	return got
}

// typeInput writes to the command and ends its input.
func typeInput(t *testing.T, session *guestclient.Session, fake *fakeGuest) {
	t.Helper()

	ctx := t.Context()

	input, err := session.Input(ctx, "c1")
	if err != nil || input == nil {
		t.Fatal(err)

		return
	}

	_, err = input.Write([]byte("typed"))
	if err == nil {
		err = input.CloseWrite(ctx)
	}

	if err != nil {
		t.Fatal(err)
	}

	if text, ended, sized := fake.process.seen(); text != "typed" || ended != 1 ||
		sized != [2]uint32{80, 24} {
		t.Errorf("the task got %q, %d ends of input and the size %v", text, ended, sized)
	}
}

// sendOutput gives the command something on each of its outputs.
func sendOutput(fake *fakeGuest) {
	for _, part := range []chunk{{workloads.GuestStdout, "out"}, {workloads.GuestStderr, "err"}} {
		fake.output.chunks <- part
	}
}

// useStreams writes to the command and reads its output to the end.
func useStreams(t *testing.T, session *guestclient.Session, fake *fakeGuest) {
	t.Helper()

	ctx := t.Context()

	output, err := session.Output(ctx, "c1", 0)
	if err != nil || output == nil {
		t.Fatal(err)

		return
	}

	typeInput(t, session, fake)

	// All of the output comes before the exit, although the task has ended before anybody read.

	sendOutput(fake)

	close(fake.output.chunks)
	fake.process.end(new(3))

	got := drain(t, output)

	_ = output.Close()

	if want := []string{"stdout out", "stderr err", "exit !!!"}; !slices.Equal(got, want) {
		t.Errorf("want the events %q, got %q", want, got)
	}
}

// useResults reads the exit statuses and a diff.
func useResults(t *testing.T, session *guestclient.Session) {
	t.Helper()

	ctx, api := t.Context(), session.API

	ended, err := api.TaskExitWithResponse(ctx, "c1")
	ok(t, http.StatusOK, ended, err)

	stopped, err := api.ContainerExitWithResponse(ctx, "main")
	ok(t, http.StatusOK, stopped, err)

	if ended == nil || stopped == nil || ended.JSON200 == nil || stopped.JSON200 == nil {
		t.Fatal("no exit")

		return
	}

	if *ended.JSON200.Code != 3 || *stopped.JSON200.Code != 3 {
		t.Errorf("want the exit code 3, got %s and %s", ended.Body, stopped.Body)
	}

	var patch bytes.Buffer

	status, err := session.Diff(ctx, guestclient.Patch{
		ID: "d1", From: commit, Out: &patch, Limit: guestclient.MaxPatch,
	})
	if err != nil || patch.String() != "the patch" || status.IgnoredNewFiles != 1 {
		t.Errorf("got the patch %q, %+v and %v", patch.String(), status, err)
	}

	cancel, err := api.CancelCallWithResponse(ctx, "c1")
	ok(t, http.StatusNoContent, cancel, err)
}

// dialAndServe is the guest's program: it dials the host's socket, and serves on the connection.
func dialAndServe(
	ctx context.Context,
	socket string,
	handler *guest.Handler,
	identity guest.Identity,
	mux http.Handler,
	served chan<- error,
) {
	var dialer net.Dialer

	conn, err := dialer.DialContext(ctx, "unix", socket)
	if err == nil {
		err = handler.Serve(ctx, conn, identity, mux)
	}

	served <- err
}

// heardAll checks that the guest was asked for each operation of the ordinary use.
func heardAll(t *testing.T, fake *fakeGuest) {
	t.Helper()

	asked, _ := fake.notes()
	for _, want := range []string{
		helloCall, "health", "clock 2026-12-30T10:00:00Z", "create", "start main main-process",
		"exec c1", "signal c1 TERM", "signal main TERM", "diff", "shutdown 5s",
	} {
		if !slices.Contains(asked, want) {
			t.Errorf("the guest wasn't asked to %s: %q", want, asked)
		}
	}
}

// shortPath is a socket's path in a new folder. The system limits its length, which a test's own folder can pass.
func shortPath() (string, error) {
	folder, err := os.MkdirTemp("/tmp", "link")
	if err != nil {
		return "", fmt.Errorf("a short folder: %w", err)
	}

	return filepath.Join(folder, "s"), nil
}

// dialed is a session whose guest dialed the host over a Unix socket, and what its Serve returns.
func dialed(t *testing.T, fake *fakeGuest) (*guestclient.Session, <-chan error) {
	t.Helper()

	socket, err := shortPath()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.RemoveAll(filepath.Dir(socket)) })

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "unix", socket)
	if err != nil || listener == nil {
		t.Fatal(err)

		return nil, nil
	}

	t.Cleanup(func() { _ = listener.Close() })

	handler, err := guest.New(guest.Deps{Guest: fake})
	if err != nil || handler == nil {
		t.Fatal(err)

		return nil, nil
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	hostIdentity, guestIdentity := boot(t)
	served := make(chan error, 1)
	ctx := t.Context()

	go dialAndServe(ctx, socket, handler, guestIdentity, mux, served)

	accepted, err := listener.Accept()
	if err != nil || accepted == nil {
		t.Fatal(err)

		return nil, nil
	}

	session, err := guestclient.Connect(ctx, accepted, hostIdentity)
	if err != nil || session == nil {
		t.Fatal(err)

		return nil, nil
	}

	t.Cleanup(func() { _ = session.Close() })

	return session, served
}

// onlyBounded checks that no caller can get at the generated calls that read a stream whole.
func onlyBounded(t *testing.T, session *guestclient.Session) {
	t.Helper()

	if _, whole := session.API.(*guestclient.ClientWithResponses); whole {
		t.Error("the session hands out the whole generated client")
	}
}

// The whole of an ordinary use, over a Unix socket: a container, a command with its input, output and exit status,
// a diff, and the shutdown.
func TestOrdinaryUseOverAUnixSocket(t *testing.T) {
	t.Parallel()

	fake := newFake()

	session, served := dialed(t, fake)
	if session == nil {
		t.Fatal("no session")

		return
	}

	ctx := t.Context()

	onlyBounded(t, session)
	useContainer(t, session)
	useStreams(t, session, fake)
	useResults(t, session)

	grace := 5
	grace *= 1000

	down, err := session.ShutdownWithResponse(ctx, guestclient.Shutdown{GraceMs: &grace})
	ok(t, http.StatusOK, down, err)

	select {
	case err := <-served:
		if err != nil {
			t.Errorf("want a clean end after a shutdown, got %v", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("the guest didn't end after its shutdown")
	}

	heardAll(t, fake)

	if fake.container.Security.Main != "wide" || fake.command.Args[0] != "echo" {
		t.Errorf("got %+v and %+v", fake.container, fake.command)
	}

	select {
	case <-session.Done():
	case <-time.After(time.Minute):
		t.Error("the session didn't end with the guest")
	}
}

// Safety: detaching, from output or from input, does nothing to the task, and leaves its input open.
func TestDetachingLeavesTheTaskAlone(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session

		output, err := session.Output(t.Context(), "c1", 0)
		if err != nil {
			t.Fatal(err)
		}

		input, err := session.Input(t.Context(), "c1")
		if err != nil {
			t.Fatal(err)
		}

		_, err = input.Write([]byte("kept"))
		if err != nil {
			t.Fatal(err)
		}

		synctest.Wait()

		_ = input.Close()
		_ = output.Close()

		synctest.Wait()
		<-fake.output.closed // The log waits for no reader that's gone.

		text, ended, _ := fake.process.seen()
		asked, canceled := fake.notes()

		if text != "kept" || ended != 0 || len(canceled) != 0 || len(asked) != 3 {
			t.Errorf(
				"after detaching: input %q, %d ends, canceled %q, asked %q",
				text,
				ended,
				canceled,
				asked,
			)
		}
	})
}

// Safety: a stream of output that lost something gives no exit code.
func TestLostOutputGivesNoExitCode(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		fake.output.end, fake.output.missed = errLog, 7
		session := joined(t, fake).session

		fake.output.chunks <- chunk{workloads.GuestStdout, "what was left"}

		close(fake.output.chunks)
		fake.process.end(new(0))

		output, err := session.Output(t.Context(), "c1", 0)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = output.Close() }()

		first, err := output.Next()
		second, err2 := output.Next()
		_, last := output.Next()

		if err != nil || first.MissedBytes != 7 || err2 != nil ||
			string(second.Data) != "what was left" ||
			!errors.Is(last, guestclient.ErrOutputLost) {
			t.Errorf("got %+v %v, %+v %v, then %v", first, err, second, err2, last)
		}
	})
}

// A task that nobody knows the end of is lost, on the stream and in its exit.
func TestLostTask(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session

		close(fake.output.chunks)
		fake.process.end(nil)

		output, err := session.Output(t.Context(), "c1", 0)
		if err != nil {
			t.Fatal(err)
		}

		defer func() { _ = output.Close() }()

		event, err := output.Next()
		exit, err2 := session.TaskExitWithResponse(t.Context(), "c1")

		if err != nil || !event.Lost || event.Code != nil || err2 != nil || !*exit.JSON200.Lost {
			t.Errorf("got %+v %v and %v", event, err, err2)
		}
	})
}

// The end of a task ends its input, also while a write waits for it.
func TestEndOfATaskEndsItsInput(t *testing.T) {
	t.Parallel()

	for name, stuck := range map[string]bool{"a task that reads": false, "a task that doesn't": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				fake := newFake()
				fake.process.stuck = stuck
				session := joined(t, fake).session

				input, err := session.Input(t.Context(), "c1")
				if err != nil {
					t.Fatal(err)
				}

				defer func() { _ = input.Close() }()

				_, err = input.Write([]byte("first"))
				if err != nil {
					t.Fatal(err)
				}

				synctest.Wait()
				fake.process.end(new(0))
				time.Sleep(time.Second)
				synctest.Wait()

				_, err = input.Write([]byte("late"))
				if err == nil {
					t.Error("want a failed write after the task's end")
				}
			})
		})
	}
}

// Input that the task didn't take is not passed off as taken.
func TestInputThatFailsIsReported(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		fake.process.broken = true
		session := joined(t, fake).session

		input, err := session.Input(t.Context(), "c1")
		if err != nil {
			t.Fatal(err)
		}

		_, err = input.Write([]byte("lost"))
		if err != nil {
			t.Fatal(err)
		}

		err = input.CloseWrite(t.Context())

		_, ended, _ := fake.process.seen()
		if err == nil || ended != 0 {
			t.Errorf("want an error and an open input, got %v and %d ends", err, ended)
		}
	})
}

// A command that the host gives up on is canceled in the guest, also if the guest has its answer on the way.
func TestGivingUpCancelsTheCall(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		stopped := make(chan struct{})
		fake.block = func(ctx context.Context) error {
			<-ctx.Done()
			close(stopped)

			return ctx.Err()
		}
		session := joined(t, fake).session

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()

		_, err := session.ExecWithResponse(ctx, command("c1", "sleep"))

		<-stopped
		synctest.Wait()

		_, canceled := fake.notes()
		if !errors.Is(err, context.DeadlineExceeded) || !slices.Equal(canceled, []string{"c1"}) {
			t.Errorf("got %v and canceled %q", err, canceled)
		}
	})
}

// refused is the guest's answer to a call that failed.
func refused(err error) (int, string) {
	answer, found := errors.AsType[*guestclient.GuestError](err)
	if !found {
		return 0, ""
	}

	return answer.Status, answer.Reason
}

// cancel ends an exec.
func TestCancelingACall(t *testing.T) {
	t.Parallel()

	calls := map[string]func(context.Context, *guestclient.Session) error{
		"exec": func(ctx context.Context, session *guestclient.Session) error {
			_, err := session.ExecWithResponse(ctx, command("one", "sleep"))

			return err
		},
	}

	for name, call := range calls {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				fake := newFake()
				fake.block = func(ctx context.Context) error {
					<-ctx.Done()

					return ctx.Err()
				}
				session := joined(t, fake).session
				done := make(chan error, 1)

				go func() { done <- call(t.Context(), session) }()

				synctest.Wait()

				_, err := session.CancelCallWithResponse(t.Context(), "one")
				if err != nil {
					t.Fatal(err)
				}

				status, reason := refused(<-done)
				if status != 499 || reason != "canceled" {
					t.Errorf("want the call canceled, got %d %q", status, reason)
				}
			})
		})
	}
}

// The guest hydrates a workspace, and says what it started with.
func TestHydrate(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session
		branch, create := "agent/fix", true

		answer, err := session.HydrateWorkspaceWithResponse(t.Context(), guestclient.Hydrate{
			Uid: 1000, Gid: 1000, Names: nil,
			Git: &guestclient.HydrateGit{
				Repository: "https://example.test/widgets.git", Ref: nil, Branch: &branch,
				CreateBranch: &create,
			},
		})
		if err != nil || answer.JSON200 == nil || answer.JSON200.Commit == nil ||
			answer.JSON200.Branch == nil || *answer.JSON200.Branch != branch {
			t.Fatalf("hydrate = %+v, %v", answer, err)
		}

		hydratesEmpty(t, session)

		asked, _ := fake.notes()
		want := []string{"hydrate https://example.test/widgets.git", "hydrate"}

		if !slices.Equal(asked[max(0, len(asked)-len(want)):], want) {
			t.Errorf("the guest was asked for %v", asked)
		}
	})
}

// hydratesEmpty hydrates an empty workspace, whose answer has no commit.
func hydratesEmpty(t *testing.T, session *guestclient.Session) {
	t.Helper()

	empty, err := session.HydrateWorkspaceWithResponse(t.Context(),
		guestclient.Hydrate{Uid: 0, Gid: 0, Names: nil, Git: nil})
	if err != nil || empty.JSON200 == nil || empty.JSON200.Commit != nil ||
		empty.JSON200.Branch != nil {
		t.Fatalf("hydrate an empty workspace = %+v, %v", empty, err)
	}
}

// Safety: a request that could hurt the disk never reaches the guest's work.
func TestHydrateRefuses(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session
		option := &guestclient.HydrateGit{
			Repository: "--upload-pack=evil", Ref: nil, Branch: nil, CreateBranch: nil,
		}

		for _, request := range []guestclient.Hydrate{
			{Uid: -1, Gid: 0, Names: nil, Git: nil},
			{Uid: 0, Gid: 0, Names: nil, Git: option},
		} {
			_, err := session.HydrateWorkspaceWithResponse(t.Context(), request)
			if status, reason := refused(err); status != 400 || reason != "invalid_params" {
				t.Errorf("want a refusal, got %v", err)
			}
		}

		if asked, _ := fake.notes(); slices.Contains(asked, "hydrate") {
			t.Errorf("the guest was asked for %v", asked)
		}
	})
}

// A patch that broke off, or that was canceled, fails the call.
func TestPatchThatBreaksOff(t *testing.T) {
	t.Parallel()

	for name, patch := range map[string]string{"after its first bytes": "half", "before them": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				fake := newFake()
				fake.patch = patch
				fake.block = func(context.Context) error {
					return &workloads.GuestError{
						Kind: workloads.GuestFailedPrecondition, Reason: "running", Err: errRunning,
					}
				}
				session := joined(t, fake).session

				_, err := session.Diff(t.Context(), guestclient.Patch{
					ID: "d1", From: commit, Out: io.Discard, Limit: guestclient.MaxPatch,
				})

				if status, reason := refused(err); status != 412 || reason != "running" {
					t.Errorf("want the guest's reason, got %v", err)
				}
			})
		})
	}
}

func TestPatchOverTheCallersLimit(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		session := joined(t, newFake()).session

		var out bytes.Buffer

		_, err := session.Diff(
			t.Context(),
			guestclient.Patch{ID: "d1", From: commit, Out: &out, Limit: 3},
		)
		if !errors.Is(err, guestclient.ErrPatch) || out.Len() > 3 {
			t.Errorf("want ErrPatch and at most 3 bytes, got %v and %q", err, out.String())
		}
	})
}

// Safety: at most 16 calls run at once. Health is counted on its own.
func TestTooManyCalls(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		release := make(chan struct{})
		fake.block = func(context.Context) error {
			<-release

			return nil
		}
		session := joined(t, fake).session
		done := make(chan error, 16)
		spec := container(t)

		for range 16 {
			go func() {
				_, err := session.CreateContainerWithResponse(t.Context(), spec)
				done <- err
			}()
		}

		synctest.Wait()

		_, err := session.CreateContainerWithResponse(t.Context(), spec)
		if status, reason := refused(err); status != 429 || reason != "too_many_calls" {
			t.Errorf("want the seventeenth call refused, got %v", err)
		}

		// A health that hangs runs out of its own time, and doesn't count among the others.
		_, err = session.HealthWithResponse(t.Context())
		if status, reason := refused(err); status != 504 || reason != "deadline_exceeded" {
			t.Errorf("want health to run out of time, got %v", err)
		}

		close(release)

		for range 16 {
			err := <-done
			if err != nil {
				t.Error(err)
			}
		}
	})
}

// A second call with the id of one that runs is refused.
func TestDuplicateID(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		release := make(chan struct{})
		fake.block = func(context.Context) error {
			<-release

			return nil
		}
		session := joined(t, fake).session
		command := command("c1", "a")
		done := make(chan error, 1)

		go func() {
			_, err := session.ExecWithResponse(t.Context(), command)
			done <- err
		}()

		synctest.Wait()

		_, err := session.ExecWithResponse(t.Context(), command)
		if status, reason := refused(err); status != 400 || reason != "duplicate_id" {
			t.Errorf("want the second call refused, got %v", err)
		}

		close(release)

		err = <-done
		if err != nil {
			t.Error(err)
		}
	})
}

// A shutdown that fails is an error of Serve, and no call starts after a shutdown.
func TestFailedShutdown(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		made := joined(t, fake)
		fake.mu.Lock()
		fake.fails = errDisk
		fake.mu.Unlock()

		_, err := made.session.ShutdownWithResponse(
			t.Context(),
			guestclient.Shutdown{GraceMs: nil},
		)
		if status, reason := refused(err); status != 500 || reason != "internal" {
			t.Errorf("want an internal error, got %v", err)
		}

		_, err = made.session.HealthWithResponse(t.Context())
		if status, reason := refused(err); status != 503 || reason != "shutting_down" {
			t.Errorf("want the call refused, got %v", err)
		}

		_, err = made.session.ShutdownWithResponse(
			t.Context(),
			guestclient.Shutdown{GraceMs: nil},
		)
		if status, _ := refused(err); status != 503 {
			t.Errorf("want the second shutdown refused, got %v", err)
		}

		err = <-made.served
		made.served <- err

		if err == nil || !strings.Contains(err.Error(), "shutdown") {
			t.Errorf("want the shutdown's failure, got %v", err)
		}
	})
}

// refusedTasks are requests about tasks and the workspace that the guest refuses.
func refusedTasks(t *testing.T, session *guestclient.Session) map[string]func() error {
	t.Helper()

	api, ctx := session.API, t.Context()
	bad, big := []string{"a\x00b"}, 70_000

	return map[string]func() error{
		"a NUL": func() error {
			_, err := api.ExecWithResponse(ctx, command("c", bad...))

			return err
		},
		"a task id": func() error {
			_, err := api.ExecWithResponse(ctx, command("-", "a"))

			return err
		},
		"a signal": func() error {
			_, err := api.SignalTaskWithResponse(ctx, "c", guestclient.Signal{Signal: "STOP"})

			return err
		},
		"a size": func() error {
			_, err := api.ResizeTaskWithResponse(
				ctx,
				"c",
				guestclient.TtySize{Width: big, Height: 1},
			)

			return err
		},
		"a grace period": func() error {
			_, err := api.ShutdownWithResponse(ctx, guestclient.Shutdown{GraceMs: &big})

			return err
		},
		"a diff": func() error {
			_, err := session.Diff(
				ctx,
				guestclient.Patch{ID: "d", From: "main", Out: io.Discard, Limit: 0},
			)

			return err
		},
	}
}

// refusedContainers are requests about containers and the clock that the guest refuses.
func refusedContainers(t *testing.T, session *guestclient.Session) map[string]func() error {
	t.Helper()

	api, ctx := session.API, t.Context()
	bad := "a\x00b"

	return map[string]func() error{
		"a size without a task": func() error {
			size := guestclient.TtySize{Width: 1, Height: 1}
			_, err := api.StartContainerWithResponse(
				ctx,
				"main",
				guestclient.ContainerStart{TtySize: &size, TaskId: nil},
			)

			return err
		},
		"a hold with a user's terminal": func() error {
			spec := container(t)
			spec.Hold = true
			_, err := api.CreateContainerWithResponse(ctx, spec)

			return err
		},
		"a certificate": func() error {
			spec := container(t)
			spec.CaCertificate = &bad
			_, err := api.CreateContainerWithResponse(ctx, spec)

			return err
		},
		"a clock": func() error {
			_, err := api.SyncClockWithResponse(ctx, guestclient.Clock{Now: "noon"})

			return err
		},
	}
}

// The guest refuses what the host may not ask, before its operations hear of it, and its words reach the host
// quoted.
func TestRefusedRequests(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		fake := newFake()
		session := joined(t, fake).session
		api, ctx := session.API, t.Context()
		calls := refusedTasks(t, session)
		maps.Copy(calls, refusedContainers(t, session))

		for name, call := range calls {
			status, reason := refused(call())
			if status != 400 || reason != "invalid_params" {
				t.Errorf("%s: want it refused, got %d %q", name, status, reason)
			}
		}

		if asked, _ := fake.notes(); !slices.Equal(asked, []string{helloCall}) {
			t.Errorf("the operations heard of refused requests: %q", asked)
		}

		_, err := api.TaskExitWithResponse(ctx, "gone")
		if err == nil || !strings.Contains(err.Error(), `the guest's words "no\ntask"`) {
			t.Errorf("want the guest's words quoted and marked, got %v", err)
		}
	})
}

// Safety: each end takes only the certificate that was made for the other one for this boot.
func TestOnlyTheCertificatesOfThisBoot(t *testing.T) {
	t.Parallel()

	for name, swap := range map[string]func(host *guestclient.Identity, guestSide *guest.Identity){
		"the certificates of this boot": nil,
		"a guest of another boot": func(host *guestclient.Identity, _ *guest.Identity) {
			other, _ := boot(t)
			host.Guest = other.Guest
		},
		"a host of another boot": func(_ *guestclient.Identity, guestSide *guest.Identity) {
			_, other := boot(t)
			guestSide.Host = other.Host
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tryBoot(t, swap)
		})
	}
}

func tryBoot(t *testing.T, swap func(*guestclient.Identity, *guest.Identity)) {
	t.Helper()

	fake := newFake()

	handler, err := guest.New(guest.Deps{Guest: fake})
	if err != nil {
		t.Fatal(err)
	}

	hostIdentity, guestIdentity := boot(t)
	if swap != nil {
		swap(&hostIdentity, &guestIdentity)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	hostEnd, guestEnd := net.Pipe()
	served := make(chan error, 1)

	go func() {
		served <- handler.Serve(t.Context(), guestEnd, guestIdentity, mux)
	}()

	_, err = guestclient.Connect(t.Context(), hostEnd, hostIdentity)
	_ = hostEnd.Close()
	guestErr := <-served

	asked, _ := fake.notes()
	if swap == nil {
		if err != nil || !slices.Equal(asked, []string{helloCall}) {
			t.Errorf("want hello to succeed, got %v and %q", err, asked)
		}
	} else if err == nil || guestErr == nil || len(asked) != 0 {
		t.Errorf("want both ends to fail before hello, got %v, %v and %q", err, guestErr, asked)
	}
}

func TestNoOperations(t *testing.T) {
	t.Parallel()

	_, err := guest.New(guest.Deps{Guest: nil})
	if err == nil {
		t.Error("want an error without operations")
	}
}
