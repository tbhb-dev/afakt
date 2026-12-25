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
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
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

// stalls is a command that neither reads nor ends.
const stalls = "stalls"

// play is the guest's end of a command's streams. command is what it does, and its
// exit code. Without a code, its guest is lost.
func play(conn net.Conn, command string) {
	defer func() { _ = conn.Close() }()

	send := func(channel shared.Channel, data []byte) {
		_ = shared.WriteFrame(conn, shared.Frame{Channel: channel, Payload: data})
	}
	does, code, _ := strings.Cut(command, " ")

	switch does {
	case "print":
		send(shared.Output, []byte("out"))
		send(shared.ErrorOutput, []byte("err"))
	case "copy":
		frame, err := shared.ReadInput(conn)
		for ; err == nil && frame.Channel == shared.Input; frame, err = shared.ReadInput(conn) {
			send(shared.Output, frame.Payload)
		}
	case stalls:
		time.Sleep(stopLimit)
	}

	if code != "" {
		send(shared.Status, []byte(`{"type":"exit","code":`+code+`}`))
	}
}

type playedTunnel struct{ net.Conn }

// started is the tunnel of a new command.
func started(command string) playedTunnel {
	local, remote := net.Pipe()
	go play(remote, command)

	return playedTunnel{local}
}

func (p playedTunnel) ReadFrame() (shared.Frame, error) {
	return shared.ReadOutput(p.Conn) //nolint:wrapcheck // As it is.
}

func (p playedTunnel) WriteFrame(frame shared.Frame) error {
	return shared.WriteFrame(p.Conn, frame) //nolint:wrapcheck // As it is.
}

// playedGuest stands in for a guest behind a supervisor's router.
type playedGuest struct {
	control.Backend

	signals chan guestv1.SignalParams
}

//nolint:ireturn // It implements control.Backend.
func (*playedGuest) Exec(
	_ context.Context, params guestv1.ExecParams,
) (guestv1.ExecResult, control.Tunnel, error) {
	result := guestv1.ExecResult{ExecId: params.Id, Started: true}

	return result, started(strings.Join(params.Command.Args, " ")), nil
}

//nolint:ireturn // It implements control.Backend.
func (*playedGuest) Attach(
	context.Context, guestv1.AttachParams,
) (guestv1.AttachResult, control.Tunnel, error) {
	return guestv1.AttachResult{NextOffset: 0, Exited: false}, started("print 3"), nil
}

func (p *playedGuest) Signal(
	_ context.Context, params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	p.signals <- params

	return guestv1.SignalResult{}, nil
}

// routed is a running workload whose supervisor has a router. The function ends it.
func routed(t *testing.T) (*guest, *playedGuest, func()) {
	t.Helper()

	handle, listener, end := followed(t)
	played := &playedGuest{Backend: nil, signals: make(chan guestv1.SignalParams, 1)}

	router, err := control.NewRouter(played, slog.New(slog.DiscardHandler))
	if err != nil || listener == nil {
		t.Fatal(err)

		return handle, played, end
	}

	go control.Accept(t.Context(), listener, handle.key, io.Discard,
		func(conn net.Conn, _ byte) { router.Serve(t.Context(), conn) })

	return handle, played, end
}

// Each of 20 commands at once gets its own input, output, and exit code.
func TestTasksTogether(t *testing.T) {
	t.Parallel()

	handle, _, _ := routed(t)
	codes := []int{0, 7, 127, 137}
	tasks, outputs := make([]*task, 20), make([]bytes.Buffer, 20)

	for number := range tasks {
		var command workload.Command

		command.Args = []string{"copy", strconv.Itoa(codes[number%len(codes)])}

		proc, err := handle.exec(t.Context(), command, &outputs[number], io.Discard)
		if err != nil {
			t.Fatal(err)
		}

		tasks[number] = proc
	}

	for number, proc := range tasks {
		input := bytes.Repeat([]byte{byte(number)}, 2*shared.MaxPayload+1)
		_, err := proc.Stdin().Write(input)
		err = errors.Join(err, proc.Stdin().Close())
		exit, waitErr := proc.Wait()

		if errors.Join(err, waitErr) != nil || exit.Code != codes[number%len(codes)] ||
			!bytes.Equal(outputs[number].Bytes(), input) {
			t.Errorf("command %d: %d of %d bytes, status %d: %v, %v",
				number, outputs[number].Len(), len(input), exit.Code, err, waitErr)
		}
	}
}

// The main process has both outputs and an exit code, and its signals go to the
// container.
func TestTaskAttach(t *testing.T) {
	t.Parallel()

	handle, played, _ := routed(t)

	var out, stderr bytes.Buffer

	proc, err := handle.attach(t.Context(), &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}

	exit, err := proc.Wait()
	if err != nil || exit.Code != 3 || out.String() != "out" || stderr.String() != "err" {
		t.Fatalf("%q, %q, status %d: %v", &out, &stderr, exit.Code, err)
	}

	err = proc.Signal(workload.Kill)
	if got := <-played.signals; err != nil || got.Signal != "KILL" || *got.Container != mainName {
		t.Fatalf("signal %+v: %v", got, err)
	}
}

// The end of its input doesn't end a command with a terminal. Its signals go to it
// alone.
func TestTaskTerminal(t *testing.T) {
	t.Parallel()

	handle, played, _ := routed(t)
	command := workload.Command{
		TTY: true, Args: []string{"copy 0"}, Env: []string{"A=b"}, Dir: "/",
		Size: &workload.TerminalSize{Rows: 24, Columns: 80},
	}

	proc, err := handle.exec(t.Context(), command, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	err = errors.Join(proc.Stdin().Close(), proc.Signal(workload.Terminate))
	got := <-played.signals

	select {
	case <-proc.done:
		t.Fatal("the command ended with its input")
	case <-time.After(askAgain):
	}

	if err != nil || got.Signal != "TERM" || *got.TaskId != *proc.target.TaskId {
		t.Fatalf("signal %+v: %v", got, err)
	}
}

// An exit code that has arrived stays. A command without one never looks like one
// that ended well, and nothing waits for a silent guest.
func TestTaskFails(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		does string
		act  func(handle *guest, proc *task, end, cancel func())
		code int
		want error
	}{
		"guest lost": {"break", func(*guest, *task, func(), func()) {}, 0, control.ErrLost},
		"workload ended": {"break", func(handle *guest, _ *task, end, _ func()) {
			_ = os.WriteFile(handle.logPath, []byte(endedLine), privateFile)

			end()
		}, 0, workload.ErrStopped},
		"canceled while it writes": {stalls, func(_ *guest, proc *task, _, cancel func()) {
			time.AfterFunc(askAgain, cancel)

			// This is more than the sockets hold, so only the cancellation ends it.
			_, _ = proc.Stdin().Write(make([]byte, 8<<20))
		}, 0, context.Canceled},
		"canceled after its end": {"print 7", func(_ *guest, proc *task, _, cancel func()) {
			<-proc.done
			cancel()
		}, 7, nil},
		"stopped here": {stalls, func(handle *guest, _ *task, _, cancel func()) {
			handle.stops.Add(1)
			cancel()
		}, 137, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, _, end := routed(t)
			ctx, cancel := context.WithCancel(t.Context())

			defer cancel()

			var command workload.Command

			command.Args = strings.Fields(test.does)

			proc, err := handle.exec(ctx, command, io.Discard, io.Discard)
			if err != nil {
				t.Fatal(err)
			}

			start := time.Now()

			test.act(handle, proc, end, cancel)

			exit, err := proc.Wait()
			if exit.Code != test.code || !errors.Is(err, test.want) ||
				time.Since(start) > stopLimit/2 {
				t.Fatalf("status %d after %v: %v", exit.Code, time.Since(start), err)
			}
		})
	}
}

// A supervisor that closes the connection without an answer isn't asked again,
// because the command may have started.
func TestTaskWithoutAnswer(t *testing.T) {
	t.Parallel()

	handle, listener, _ := followed(t)
	closeAfter(listener, control.KeySize+1)

	_, err := handle.attach(t.Context(), io.Discard, io.Discard)
	if !errors.Is(err, control.ErrNoReply) {
		t.Fatal(err)
	}
}
