// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private redial and the wait for a guest.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// printStep answers one RunContainer call on listener as a supervisor and its
// guest do. The stream ends early after the first step, and the second one is
// the process's last.
func printStep(listener *net.UnixListener) error {
	conn, err := listener.Accept()
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = conn.Close() }()

	_, err = io.CopyN(io.Discard, conn, control.KeySize+1)
	if err != nil {
		return errors.Join(err)
	}

	var req rpc.Request

	call, err := rpc.Read(conn)
	if err == nil {
		err = json.Unmarshal(call.Data, &req) //nolint:musttag // Shared Command fields.
	}

	frames := []rpc.Frame{{Kind: "stdout", Data: []byte("step 1\n"), Offset: 0}}
	if req.Offset > 0 {
		frames = []rpc.Frame{
			{Kind: "stderr", Data: []byte("step 2\n"), Offset: 1},
			{Kind: "exit", Data: []byte("3"), Offset: 2},
		}
	}

	for _, frame := range frames {
		err = errors.Join(err, rpc.Send(conn, frame))
	}

	return err
}

// followed is a running workload whose supervisor the test plays on listener.
// end ends that supervisor.
func followed(t *testing.T) (*guest, *net.UnixListener, func()) {
	t.Helper()

	provider, end := localFolder(t)

	listener, err := controlSocket(provider.Folder("one"))
	if err != nil || listener == nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	adopted, err := provider.Adopt("one")
	handle, ok := adopted.(*guest)

	if err != nil || !ok {
		t.Fatal(err)
	}

	return handle, listener, end
}

// startFollow returns the main process of handle's workload, and all it prints.
// Only read the output after the process has ended.
func startFollow(t *testing.T, handle *guest) (*Attached, *bytes.Buffer) {
	t.Helper()

	proc := new(guestProcess)
	proc.g, proc.done = handle, make(chan struct{})

	out, attached := new(bytes.Buffer), &Attached{guestProcess: proc, life: nil}
	attached.Follow(t.Context(), out, out)

	return attached, out
}

// A run that can't reach its supervisor for a moment dials again, and prints the
// rest of the output.
func TestFollowRedials(t *testing.T) {
	t.Parallel()

	// Each one runs before the first dial, and returns a wait for the interruption
	// that the second dial meets.
	for name, interrupt := range map[string]func(*guest, *net.UnixListener) func(){
		"the socket is away": func(handle *guest, _ *net.UnixListener) func() {
			return func() {
				path := filepath.Join(handle.dir, "control")
				_ = os.Rename(path, path+".away")

				time.Sleep(followDelay + followDelay/2)

				_ = os.Rename(path+".away", path)
			}
		},
		"the connection is dropped": func(handle *guest, listener *net.UnixListener) func() {
			beforeWrite(handle, listener)

			drop, dropped, dials := handle.dialed, make(chan struct{}), 0
			handle.dialed = func() {
				dials++
				if dials == 2 {
					drop()
					close(dropped)
				}
			}

			return func() { <-dropped }
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, _ := followed(t)
			wait := interrupt(handle, listener)
			attached, out := startFollow(t, handle)

			err := printStep(listener)
			if err != nil {
				t.Fatal(err)
			}

			wait()

			// Accept fails after this if the run has given up.
			_ = listener.SetDeadline(time.Now().Add(stopLimit))
			stepErr := printStep(listener)

			exit, err := attached.Wait()
			if out.String() != "step 1\nstep 2\n" || exit.Code != 3 || err != nil {
				t.Fatalf("printed %q, exit %d: %v, %v", out, exit.Code, err, stepErr)
			}
		})
	}
}

// A run sees its workload as stopped once the supervisor is gone.
func TestFollowEndsWithSupervisor(t *testing.T) {
	t.Parallel()

	handle, listener, end := followed(t)
	attached, out := startFollow(t, handle)

	err := printStep(listener)
	if err != nil {
		t.Fatal(err)
	}

	_ = listener.Close()
	err = os.WriteFile(handle.logPath, []byte(endedLine), privateFile)

	end()

	_, waitErr := attached.Wait()
	if out.String() != "step 1\n" || !gaveReason(waitErr) || err != nil {
		t.Fatalf("printed %q: %v, %v", out, waitErr, err)
	}
}

const endedLine = "serve: the workload ended: the VM failed\n"

func gaveReason(err error) bool {
	return errors.Is(err, workload.ErrStopped) &&
		err.Error() == "the workload ended: the VM failed: workload stopped"
}

// A command whose supervisor ends gets the reason, and so do a later one and the
// wait before it. The connection breaks first. A killed supervisor gives no reason.
func TestCommandGetsReason(t *testing.T) {
	t.Parallel()

	for name, log := range map[string]string{"reason": endedLine, "kill": ""} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, end := followed(t)

			var command workload.Command

			proc, startErr := handle.Start(t.Context(), command, io.Discard, io.Discard)
			conn, err := listener.Accept()

			if errors.Join(startErr, err) != nil {
				t.Fatal(startErr, err)
			}

			err = errors.Join(
				os.WriteFile(handle.logPath, []byte(log), privateFile), conn.Close(),
			)

			time.Sleep(answerLimit / 10)
			end()

			_, running := proc.Wait()
			_, later := handle.Start(t.Context(), command, io.Discard, io.Discard)
			awaited := Await(t.Context(), handle, stopLimit)

			if err != nil || gaveReason(running) != (log != "") ||
				gaveReason(later) != (log != "") || errors.Is(running, errCut) != (log == "") ||
				gaveReason(awaited) != (log != "") || !errors.Is(awaited, workload.ErrStopped) {
				t.Fatalf("running: %v, later: %v, awaited: %v, %v", running, later, awaited, err)
			}
		})
	}
}

// reply is what a question gets after a time, unless the wait ends first.
type reply struct {
	after time.Duration
	err   error
}

type awaitCase struct {
	replies []reply // The last one repeats.
	ended   bool    // The supervisor is gone.
	cancel  time.Duration
	want    error
	took    time.Duration
}

func TestAwait(t *testing.T) {
	t.Parallel()

	const (
		limit = time.Minute
		drop  = 10 * time.Second // A supervisor's limit for a guest that's silent.
	)

	unheard := errors.Join(workload.ErrStopped, errUnheard)

	for name, test := range map[string]awaitCase{
		"no answer":         {[]reply{{2 * limit, nil}}, false, 0, errUnanswered, limit + askAgain},
		"just inside":       {[]reply{{limit - 1, nil}}, false, 0, nil, limit - 1},
		"busy":              {[]reply{{0, errCut}}, false, 0, nil, askAgain},
		"dropped":           {[]reply{{drop, errCut}}, false, 0, errUnanswered, limit + askAgain},
		"dropped, answers":  {[]reply{{drop, errCut}, {0, nil}}, false, 0, nil, drop + askAgain},
		"no socket":         {[]reply{{0, unheard}}, false, 0, errUnanswered, limit + askAgain},
		"socket comes back": {[]reply{{0, unheard}, {0, nil}}, false, 0, nil, askAgain},
		"supervisor gone":   {[]reply{{0, unheard}}, true, 0, workload.ErrStopped, 0},
		"interrupted": {
			[]reply{{2 * limit, nil}}, false, time.Second, context.Canceled, time.Second + askAgain,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) { t.Helper(); test.check(t, limit) })
		})
	}
}

func (test awaitCase) check(t *testing.T, limit time.Duration) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	if test.cancel > 0 {
		time.AfterFunc(test.cancel, cancel)
	}

	handle := new(guest)

	handle.done = make(chan struct{})
	if test.ended {
		close(handle.done)
	}

	replies, start := test.replies, time.Now()

	err := handle.answers(ctx, limit, func(wait context.Context) error {
		next := replies[0]
		if len(replies) > 1 {
			replies = replies[1:]
		}

		select {
		case <-time.After(next.after):
			return next.err
		case <-wait.Done():
			return errCut // The end of the wait closes the connection.
		}
	})

	took := time.Since(start)
	if !errors.Is(err, test.want) || took > test.took || took < test.took-askAgain {
		t.Fatalf("%v after %v, want %v after %v", err, took, test.want, test.took)
	}
}

// Await gives up on a guest that takes the question and says nothing, leaves its
// workload running, and sees the answer once there's one.
func TestAwaitAsks(t *testing.T) {
	t.Parallel()

	handle, listener, _ := followed(t)

	// Nobody accepts, so the question waits in the socket's backlog.
	err := Await(t.Context(), handle, 50*time.Millisecond)
	if !errors.Is(err, errUnanswered) || handle.exited(0) {
		t.Fatal(err)
	}

	go func() {
		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			_, _ = io.CopyN(io.Discard, conn, control.KeySize+1)

			call, _ := rpc.Read(conn)
			if call.Kind == "v1/Health" {
				_ = rpc.Send(conn, rpc.Frame{Offset: 0, Kind: doneFrame, Data: nil})
			}

			_ = conn.Close()
		}
	}()

	err = errors.Join(Await(t.Context(), handle, stopLimit), handle.Health(t.Context()))
	if err != nil || !errors.Is(Await(t.Context(), nil, stopLimit), workload.ErrUnsupported) {
		t.Fatal(err)
	}
}
