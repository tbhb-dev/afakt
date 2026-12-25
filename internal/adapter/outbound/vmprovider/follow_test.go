// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider //nolint:testpackage // Exercise the private wait for a guest.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/outbound/imagedisk"
	"go.tbhb.dev/afakt/internal/domain/workload"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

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

const endedLine = "serve: the workload ended: the VM failed\n"

func gaveReason(err error) bool {
	return errors.Is(err, workload.ErrStopped) &&
		fmt.Sprint(err) == "the workload ended: the VM failed: workload stopped"
}

// A command after its supervisor's end gets the reason, and so does the wait before
// it. A killed supervisor gives no reason.
func TestCommandGetsReason(t *testing.T) {
	t.Parallel()

	for _, log := range []string{endingLine + endedLine, ""} {
		handle, _, end := followed(t)
		err := os.WriteFile(handle.logPath, []byte(log), privateFile)

		end()
		<-handle.done

		var command workload.Command

		_, later := handle.Start(t.Context(), command, io.Discard, io.Discard)
		awaited := Await(t.Context(), handle, stopLimit)

		if err != nil || gaveReason(later) != (log != "") || gaveReason(awaited) != (log != "") ||
			!errors.Is(awaited, workload.ErrStopped) {
			t.Errorf("later: %v, awaited: %v, %v", later, awaited, err)
		}
	}
}

const (
	endingLine = "ending the VM: the guest disconnected\n"
	earlyText  = "the workload ended: the guest disconnected: workload stopped"
)

func TestCommandGetsEndingReason(t *testing.T) {
	t.Parallel()

	fill := strings.Repeat("x", reasonLog-len(endingLine))
	for name, test := range map[string]struct {
		log, want string
	}{
		"latest marker":    {"ending the VM: old\n" + endingLine + "ending the VM: partial", earlyText},
		"incomplete":       {strings.TrimSuffix(endingLine, "\n"), ""},
		"embedded":         {"guest output: " + endingLine, ""},
		"empty reason":     {"ending the VM: \t\n", ""},
		"missing log":      {"", ""},
		"outside tail":     {endingLine + strings.Repeat("x", reasonLog), ""},
		"clipped line":     {"unrelated " + endingLine + fill, ""},
		"at tail boundary": {"unrelated\n" + endingLine + fill, earlyText},
	} {
		loss := new(commandLoss)
		loss.log, loss.written = test.log, time.Second/5
		loss.exited, loss.incoming = 5*time.Second, control.ErrLost

		took, err := loss.explain(t)
		if !matchesCommandReason(err, loss.incoming, test.want) || took != time.Second {
			t.Errorf("%s: got %v after %v, want %q", name, err, took, test.want)
		}
	}
}

func TestCommandReasonProperties(t *testing.T) {
	t.Parallel()

	unavailable, refused := new(control.Error), new(control.Error)
	unavailable.Code, refused.Code = guestv1.ErrorCodeUnavailable, guestv1.ErrorCodeInternal
	logs := []string{endingLine, "", "other: " + endingLine, "ending the VM: partial"}
	times := []time.Duration{0, time.Second - 1, time.Second + 1, 5 * time.Second}
	modes := []string{"", "managed owner", "canceled context"}
	incoming := []error{control.ErrLost, unavailable, refused}

	rapid.Check(t, func(run *rapid.T) {
		loss := commandLoss{
			log:      rapid.SampledFrom(logs).Draw(run, "log"),
			mode:     rapid.SampledFrom(modes).Draw(run, "mode"),
			incoming: rapid.SampledFrom(incoming).Draw(run, "error"),
			written:  rapid.SampledFrom(times).Draw(run, "marker time"),
			exited:   rapid.SampledFrom(times).Draw(run, "exit time"),
			final:    rapid.Bool().Draw(run, "final reason"),
		}
		took, err := loss.explain(t)
		wait, want := min(time.Second, loss.exited), ""

		switch {
		case loss.mode != "" || errors.Is(loss.incoming, refused):
			wait = 0
		case loss.exited < time.Second:
			switch {
			case loss.final:
				want = "the workload ended: the VM failed: workload stopped"
			case errors.Is(loss.incoming, unavailable):
				want = "the workload ended, and its log doesn't say why: workload stopped"
			}
		case loss.written < time.Second && loss.log == endingLine:
			want = earlyText
		}

		if !matchesCommandReason(err, loss.incoming, want) || took != wait {
			run.Fatalf("got %v after %v, want %q after %v", err, took, want, wait)
		}
	})
}

type commandLoss struct {
	log, mode       string
	incoming        error
	written, exited time.Duration
	final           bool
}

func (loss commandLoss) explain(t *testing.T) (time.Duration, error) {
	t.Helper()

	took, result := time.Duration(0), error(nil)
	path := filepath.Join(t.TempDir(), "supervisor.log")

	synctest.Test(t, func(t *testing.T) {
		defer synctest.Wait()

		handle := new(guest)
		handle.done, handle.logPath = make(chan struct{}), path

		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		switch loss.mode {
		case "managed owner":
			handle.owner.Generation = 1
		case "canceled context":
			cancel()
		}

		if loss.final {
			handle.failure = fmt.Errorf("%w: the VM failed", errEnded)
		}

		defer time.AfterFunc(loss.exited, func() { close(handle.done) }).Stop()

		if loss.log != "" {
			defer time.AfterFunc(loss.written, func() {
				err := os.WriteFile(handle.logPath, []byte(loss.log), privateFile)
				if err != nil {
					t.Error(err)
				}
			}).Stop()
		}

		start := time.Now()
		result = handle.explain(ctx, loss.incoming)
		took = time.Since(start)
	})

	return took, result
}

func matchesCommandReason(err, incoming error, want string) bool {
	if want == "" {
		return errors.Is(err, incoming) && !errors.Is(err, workload.ErrStopped)
	}

	stopped := errors.Is(err, errEnded) && errors.Is(err, workload.ErrStopped)

	return stopped && fmt.Sprint(err) == want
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

	const limit = time.Minute

	unheard := errors.Join(workload.ErrStopped, errUnheard)

	for name, test := range map[string]awaitCase{
		"no answer":         {[]reply{{2 * limit, nil}}, false, 0, errUnanswered, limit + askAgain},
		"just inside":       {[]reply{{limit - 1, nil}}, false, 0, nil, limit - 1},
		"error":             {[]reply{{0, new(control.Error)}}, false, 0, nil, askAgain},
		"no reply":          {[]reply{{0, control.ErrNoReply}}, false, 0, control.ErrNoReply, askAgain + answerLimit},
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
			return wait.Err() // The end of the wait closes the connection.
		}
	})

	took := time.Since(start)
	if !errors.Is(err, test.want) || took > test.took || took < test.took-askAgain {
		t.Fatalf("%v after %v, want %v after %v", err, took, test.want, test.took)
	}

	if errors.Is(test.want, control.ErrNoReply) {
		checkVersionAdvice(t, err)
	}
}

func checkVersionAdvice(t *testing.T, err error) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), "another version of afakt") ||
		!strings.Contains(err.Error(), "afakt workload delete --local") {
		t.Fatalf("missing version or delete advice: %v", err)
	}
}

func TestAwaitNoReplyThenExits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		handle := new(guest)
		handle.done = make(chan struct{})

		time.AfterFunc(askAgain+time.Millisecond, func() { close(handle.done) })

		err := handle.answers(t.Context(), time.Minute, func(context.Context) error {
			return control.ErrNoReply
		})
		if err == nil || !errors.Is(err, workload.ErrStopped) ||
			strings.Contains(err.Error(), "version") || strings.Contains(err.Error(), "delete") {
			t.Fatalf("want stopped without version/delete advice, got %v", err)
		}
	})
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

	route(t, handle, listener)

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
		// A new size is printed as it arrives.
		for ; err == nil && frame.Channel != shared.EndOfInput; frame, err = shared.ReadInput(conn) {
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

	signals  chan guestv1.SignalParams
	attached chan guestv1.AttachParams
}

//nolint:ireturn // It implements control.Backend.
func (*playedGuest) Exec(
	_ context.Context, params guestv1.ExecParams,
) (guestv1.ExecResult, control.Tunnel, error) {
	result := guestv1.ExecResult{ExecId: params.Id, Started: true}

	return result, started(strings.Join(params.Command.Args, " ")), nil
}

//nolint:ireturn // It implements control.Backend.
func (p *playedGuest) Attach(
	_ context.Context, params guestv1.AttachParams,
) (guestv1.AttachResult, control.Tunnel, error) {
	if p.attached != nil {
		p.attached <- params
	}

	return guestv1.AttachResult{NextOffset: 0, Exited: false}, started("print 3"), nil
}

func (*playedGuest) Health(
	context.Context, guestv1.HealthParams,
) (guestv1.HealthResult, error) {
	return guestv1.HealthResult{}, nil //nolint:exhaustruct_v5 // Nobody reads it.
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

	return handle, route(t, handle, listener), end
}

func route(t *testing.T, handle *guest, listener net.Listener) *playedGuest {
	t.Helper()

	played := &playedGuest{
		Backend: nil, signals: make(chan guestv1.SignalParams, 1),
		attached: make(chan guestv1.AttachParams, 2),
	}
	respond(t, handle, listener, played)

	return played
}

// respond has backend answer the requests to listener.
func respond(t *testing.T, handle *guest, listener net.Listener, backend control.Backend) {
	t.Helper()

	router, err := control.NewRouter(backend, slog.New(slog.DiscardHandler))
	if err != nil || listener == nil {
		panic(fmt.Sprint("router: ", err))
	}

	go control.Accept(t.Context(), listener, handle.key, io.Discard,
		func(conn net.Conn, _ byte) { router.Serve(t.Context(), conn) })
}

// begin starts a command that has to start.
func (g *guest) begin(ctx context.Context, command workload.Command, out io.Writer) *task {
	started, err := g.Start(ctx, command, out, io.Discard)
	proc, ok := started.(*task)

	if err != nil || !ok || proc == nil {
		panic(fmt.Sprint("start: ", err)) // nilaway doesn't see that t.Fatal ends the test
	}

	return proc
}

// exits waits for the main process, which has to end with this code.
func exits(t *testing.T, proc *Attached, code int) {
	t.Helper()

	exit, err := proc.Wait()
	if err != nil || exit.Code != code {
		t.Fatalf("status %d, not %d: %v", exit.Code, code, err)
	}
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

		tasks[number] = handle.begin(t.Context(), command, &outputs[number])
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

// The main process has both outputs and an exit code, which stays if ctx ends as it
// arrives. Its signals go to the container.
func TestTaskAttach(t *testing.T) {
	t.Parallel()

	handle, played, _ := routed(t)

	var out, stderr bytes.Buffer

	proc := handle.attach(nil, false)

	err := proc.Follow(t.Context(), nil, &out, &stderr)
	if err != nil {
		t.Fatal(err)
	}

	exits(t, proc, 3)

	if got := <-played.attached; got.TtySize != nil {
		t.Fatalf("unexpected tty_size: %+v", got.TtySize)
	}

	gone, cancel := context.WithCancel(t.Context())
	cancel()
	proc.end(gone, 4, nil)

	exits(t, proc, 4)

	if out.String() != "out" || stderr.String() != "err" {
		t.Fatalf("%q, %q", &out, &stderr)
	}

	err = proc.Resize(workload.TerminalSize{Rows: 1, Columns: 1})
	if !errors.Is(err, workload.ErrUnsupported) {
		t.Errorf("resize without a terminal: %v", err)
	}

	err = proc.Signal(workload.Kill)
	if got := <-played.signals; err != nil || got.Signal != "KILL" || *got.Container != mainName {
		t.Fatalf("signal %+v: %v", got, err)
	}

	checkAttachTerminal(t, handle, played)
}

func checkAttachTerminal(t *testing.T, handle *guest, played *playedGuest) {
	t.Helper()

	term := handle.attach(nil, true)
	size := workload.TerminalSize{Rows: 37, Columns: 91}

	err := term.Follow(t.Context(), &size, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	got := <-played.attached
	if got.TtySize == nil || got.TtySize.Height != 37 || got.TtySize.Width != 91 {
		t.Fatalf("attach tty_size: %+v", got.TtySize)
	}

	err = term.Stdin().Close()
	if err != nil {
		t.Errorf("close terminal stdin: %v", err)
	}

	exits(t, term, 3)
}

func mustCreate(t *testing.T, image imagedisk.Image, streams workload.Streams) []byte {
	t.Helper()

	var spec workload.WorkloadSpec

	spec.Command, spec.Streams = []string{"sh"}, streams

	params, err := containerCreate(image, spec)
	if err == nil {
		err = imagedisk.CheckCreate(params)
	}

	if err != nil {
		t.Fatalf("streams %+v: %v", streams, err)
	}

	data, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

func TestContainerRequest(t *testing.T) {
	t.Parallel()

	var image imagedisk.Image

	image.Digest = "sha256:" + strings.Repeat("a", 64)
	image.WorkingDir, image.Env = "/src", []string{"A=1"}

	wantPlain, err := json.Marshal(image.Container([]string{"sh"}))
	if err != nil {
		t.Fatal(err)
	}

	ttyStream := workload.Streams{Input: true, Terminal: "xterm-256color"}

	for name, test := range map[string]struct {
		streams workload.Streams
		want    string
		absent  string
	}{
		"plain": {workload.Streams{Input: false, Terminal: ""}, string(wantPlain), ""},
		"input": {workload.Streams{Input: true, Terminal: ""}, `"stdin":true`, `"env"`},
		"tty":   {ttyStream, `"env":["TERM=xterm-256color"]`, ""},
	} {
		got := string(mustCreate(t, image, test.streams))
		if !strings.Contains(got, test.want) ||
			(test.absent != "" && strings.Contains(got, test.absent)) {
			t.Fatalf("%s: %s", name, got)
		}
	}

	var spec workload.WorkloadSpec

	spec.Command = []string{"sh"}
	spec.Streams = workload.Streams{Input: false, Terminal: "xterm-256color"}

	_, err = containerCreate(image, spec)
	if !errors.Is(err, errTtyNeedsStdin) {
		t.Fatalf("tty without stdin: %v", err)
	}

	spec.Streams = workload.Streams{Input: true, Terminal: "xterm\x00"}
	withNul, err := containerCreate(image, spec)

	if err != nil || imagedisk.CheckCreate(withNul) == nil {
		t.Fatalf("NUL TERM accepted: %v", err)
	}
}

// The end of its input doesn't end a command with a terminal. Its signals go to it
// alone, and so does a new size.
func TestTaskTerminal(t *testing.T) {
	t.Parallel()

	handle, played, _ := routed(t)
	command := workload.Command{
		TTY: true, Args: []string{"copy 0"}, Env: []string{"A=b"}, Dir: "/",
		Size: &workload.TerminalSize{Rows: 24, Columns: 80},
	}

	const resized = `{"height":40,"width":120}`

	printed, out := io.Pipe()
	size := make([]byte, len(resized))

	time.AfterFunc(stopLimit, func() { _ = out.Close() }) // A size that never comes.

	proc := handle.begin(t.Context(), command, out)
	err := errors.Join(proc.Stdin().Close(), proc.Signal(workload.Terminate),
		proc.Resize(workload.TerminalSize{Rows: 40, Columns: 120}))
	got := <-played.signals

	select {
	case <-proc.done:
		t.Fatal("the command ended with its input")
	case <-time.After(askAgain):
	}

	_, _ = io.ReadFull(printed, size)
	if string(size) != resized {
		t.Errorf("the new size is %q", size)
	}

	if err != nil || got.Signal != "TERM" || *got.TaskId != *proc.target.TaskId {
		t.Fatalf("signal %+v: %v", got, err)
	}
}

// A command without an exit code never looks like one that ended well, and nothing
// waits for a silent guest.
func TestTaskFails(t *testing.T) {
	t.Parallel()

	const breakCmd = "break"

	for name, test := range map[string]struct {
		does string
		act  func(handle *guest, proc *task, end, cancel func())
		code int
		want error
		text string
	}{
		"guest lost": {breakCmd, func(*guest, *task, func(), func()) {}, 0, control.ErrLost, ""},
		"supervisor still running": {breakCmd, func(handle *guest, _ *task, _, _ func()) {
			_ = os.WriteFile(handle.logPath, []byte(endingLine), privateFile)
		}, 0, workload.ErrStopped, earlyText},
		"workload ended": {breakCmd, func(handle *guest, _ *task, end, _ func()) {
			_ = os.WriteFile(handle.logPath, []byte(endedLine), privateFile)

			end()
		}, 0, workload.ErrStopped, ""},
		"workload ended without reason": {breakCmd, func(handle *guest, _ *task, end, _ func()) {
			_ = os.WriteFile(handle.logPath, nil, privateFile)

			end()
		}, 0, control.ErrLost, "the connection to the guest was lost, and the command may still be running"},
		"canceled while it writes": {stalls, func(_ *guest, proc *task, _, cancel func()) {
			time.AfterFunc(askAgain, cancel)

			// This is more than the sockets hold, so only the cancellation ends it.
			_, _ = proc.Stdin().Write(make([]byte, 8<<20))
		}, 0, context.Canceled, ""},
		"stopped here": {stalls, func(handle *guest, _ *task, _, cancel func()) {
			handle.stops.Add(1)
			cancel()
		}, 137, nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, _, end := routed(t)
			ctx, cancel := context.WithCancel(t.Context())

			defer cancel()

			var command workload.Command

			command.Args = []string{test.does}

			proc, start := handle.begin(ctx, command, io.Discard), time.Now()

			test.act(handle, proc, end, cancel)

			exit, err := proc.Wait()
			if exit.Code != test.code || !errors.Is(err, test.want) ||
				test.text != "" && !strings.Contains(fmt.Sprint(err), test.text) ||
				time.Since(start) > stopLimit/2 {
				t.Fatalf("status %d after %v: %v", exit.Code, time.Since(start), err)
			}
		})
	}
}

// A supervisor that closes the connection without an answer isn't asked again,
// because the command may have started. The error says it may have run, and doesn't
// blame another version or suggest deleting the workload.
func TestTaskWithoutAnswer(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]func(*guest) error{
		"exec": func(handle *guest) error {
			var command workload.Command

			command.Args = []string{"true"}
			_, err := handle.Start(t.Context(), command, io.Discard, io.Discard)

			return err
		},
		"attach": func(handle *guest) error {
			proc := handle.attach(nil, false)
			_ = proc.Follow(t.Context(), nil, io.Discard, io.Discard)
			_, err := proc.Wait()

			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			handle, listener, _ := followed(t)
			closeAfter(listener, control.KeySize+1)

			err := run(handle)
			if err == nil || !errors.Is(err, control.ErrNoReply) ||
				!errors.Is(err, errMayHaveRun) ||
				strings.Contains(err.Error(), "version") ||
				strings.Contains(err.Error(), "delete") {
				t.Fatal(err)
			}
		})
	}
}

type failingGuest struct {
	control.Backend

	err error
}

//nolint:ireturn // It implements control.Backend.
func (f *failingGuest) Exec(
	context.Context, guestv1.ExecParams,
) (guestv1.ExecResult, control.Tunnel, error) {
	return guestv1.ExecResult{}, nil, f.err
}

const codeMoment = "code"

var errCodeMayRun = map[guestv1.ErrorCode]bool{ //nolint:gochecknoglobals // immutable test table
	guestv1.ErrorCodeInvalidRequest:     false,
	guestv1.ErrorCodeMethodNotFound:     false,
	guestv1.ErrorCodeInvalidParams:      false,
	guestv1.ErrorCodeNotFound:           false,
	guestv1.ErrorCodeAlreadyExists:      false,
	guestv1.ErrorCodeFailedPrecondition: false,
	guestv1.ErrorCodeResourceExhausted:  false,
	guestv1.ErrorCodeParseError:         true,
	guestv1.ErrorCodeInternal:           true,
	guestv1.ErrorCodeCancelled:          true,
	guestv1.ErrorCodeDeadlineExceeded:   true,
	guestv1.ErrorCodeUnavailable:        true,
}

// Only a refusal or a request that never left proves the command didn't run.
func TestMayHaveRun(t *testing.T) {
	t.Parallel()

	//nolint:exhaustruct_v5 // test fixture
	if mayHaveRun(errRefused) || !mayHaveRun(&control.Error{Code: -32099}) ||
		mayHaveRun(&control.Error{
			Code: guestv1.ErrorCodeUnavailable, Data: guestv1.ErrorData{Reason: "not_sent"},
		}) ||
		mayHaveRun(&control.Error{
			Code: guestv1.ErrorCodeUnavailable, Data: guestv1.ErrorData{Reason: "shutting_down"},
		}) ||
		!mayHaveRun(&control.Error{
			Code: guestv1.ErrorCodeUnavailable, Data: guestv1.ErrorData{Reason: "unavailable"},
		}) {
		t.Fatal("refused, unsent, shutting down, or unknown code misclassified")
	}

	codes := []guestv1.ErrorCode{
		guestv1.ErrorCodeInvalidRequest, guestv1.ErrorCodeMethodNotFound,
		guestv1.ErrorCodeInvalidParams, guestv1.ErrorCodeNotFound,
		guestv1.ErrorCodeAlreadyExists, guestv1.ErrorCodeFailedPrecondition,
		guestv1.ErrorCodeResourceExhausted, guestv1.ErrorCodeParseError,
		guestv1.ErrorCodeInternal, guestv1.ErrorCodeCancelled,
		guestv1.ErrorCodeDeadlineExceeded, guestv1.ErrorCodeUnavailable,
	}
	moments := []string{codeMoment, "canceled", "too_large", "no_reply", "stopped"}

	for _, code := range codes {
		checkMayHaveRun(t, codeMoment, code, t.Fatalf)
	}

	rapid.Check(t, func(draw *rapid.T) {
		checkMayHaveRun(t, rapid.SampledFrom(moments).Draw(draw, "moment"),
			rapid.SampledFrom(codes).Draw(draw, codeMoment), draw.Fatalf)
	})
}

func checkMayHaveRun(
	t *testing.T, moment string, code guestv1.ErrorCode, fail func(string, ...any),
) {
	t.Helper()

	handle, listener, end := followed(t)
	ctx, cancel := context.WithCancel(t.Context())

	defer cancel()

	var command workload.Command

	command.Args = []string{"true"}
	want := startCase(t, handle, listener, end, cancel, &command, moment, code)

	_, err := handle.Start(ctx, command, io.Discard, io.Discard)
	if badMayHaveRun(err, want, moment, code) {
		fail("%s %d: got %v, want mayHaveRun=%t", moment, code, err, want)
	}
}

func startCase(
	t *testing.T, handle *guest, listener *net.UnixListener, end, cancel func(),
	command *workload.Command, moment string, code guestv1.ErrorCode,
) bool {
	t.Helper()

	switch moment {
	case codeMoment:
		respond(t, handle, listener, &failingGuest{
			Backend: nil,
			err: &control.Error{
				Code: code, Message: "m", Data: guestv1.ErrorData{Reason: "r"},
			},
		})

		return errCodeMayRun[code]
	case "canceled":
		cancel()

		return false
	case "too_large":
		command.Args = []string{strings.Repeat("x", shared.MaxMessage)}

		return false
	case "no_reply":
		closeAfter(listener, control.KeySize+1)

		return true
	case "stopped":
		end()
		<-handle.done

		return false
	default:
		return false
	}
}

func badMayHaveRun(err error, want bool, moment string, code guestv1.ErrorCode) bool {
	if err == nil || errors.Is(err, errMayHaveRun) != want {
		return true
	}

	if moment == codeMoment && code == guestv1.ErrorCodeInternal &&
		!strings.Contains(err.Error(), "the workload's system disk may be full") {
		return true
	}

	return strings.Contains(err.Error(), "version") || strings.Contains(err.Error(), "delete")
}

// The supervisor refuses a command that the guest can't take, before it gets one.
func TestExecChecksCommand(t *testing.T) {
	t.Parallel()

	handle, _, _ := routed(t)

	for name, test := range map[string]struct {
		args []string
		want string
	}{
		"4096 words": {append([]string{"print 0"}, make([]string, 4095)...), ""},
		"4097 words": {append([]string{"print 0"}, make([]string, 4096)...), "maxItems"},
		"zero":       {[]string{"a\x00"}, "a NUL in"},
		"not UTF-8":  {[]string{"\xff"}, "UTF-8"},
		"too large":  {[]string{strings.Repeat("a", shared.MaxMessage)}, "the command is too large"},
	} {
		var command workload.Command

		command.Args = test.args

		_, err := handle.Start(t.Context(), command, io.Discard, io.Discard)
		if (err == nil) != (test.want == "") || !strings.Contains(fmt.Sprint(err), test.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// slowGuest takes a while to start a command, also if nobody waits for that
// anymore, as the real guest does. A signal waits for the start. One that comes
// early overtakes the command, which the guest doesn't know yet.
type slowGuest struct {
	control.Backend
	sync.Mutex

	takes    time.Duration
	reached  func(moment string)
	commands map[string]time.Time // When each one starts that nobody has killed.
	signals  int
}

const (
	connected = "before the request"
	sending   = "after the start of the request"
	asked     = "after its arrival"
	running   = "after the start of the command"
)

//nolint:ireturn // It implements control.Backend.
func (g *slowGuest) Exec(
	_ context.Context, params guestv1.ExecParams,
) (guestv1.ExecResult, control.Tunnel, error) {
	g.Lock()
	takes, reached := g.takes, g.reached
	g.commands[params.Id] = time.Now().Add(takes)
	g.Unlock()

	reached(asked)
	time.Sleep(takes)
	reached(running)

	return guestv1.ExecResult{ExecId: params.Id, Started: true}, started(stalls), nil
}

func (g *slowGuest) Signal(
	_ context.Context, params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	g.Lock()
	defer g.Unlock()

	g.signals++

	start, ok := g.commands[*params.TaskId]
	if !ok || time.Until(start) > g.takes/2 {
		return guestv1.SignalResult{}, &control.Error{
			Code: guestv1.ErrorCodeNotFound, Message: "no such task",
			Data: guestv1.ErrorData{Reason: "no_such_task"},
		}
	}

	time.Sleep(time.Until(start))

	if params.Signal == "KILL" {
		delete(g.commands, *params.TaskId)
	}

	return guestv1.SignalResult{}, nil
}

// tally counts the commands that live beside another one, and the signals.
type tally struct{ live, signals int }

func (g *slowGuest) beside(other *task) tally {
	g.Lock()
	defer g.Unlock()

	if g.commands[*other.target.TaskId].IsZero() {
		return tally{-1, g.signals}
	}

	return tally{len(g.commands) - 1, g.signals}
}

// Whenever a start is interrupted, its command is dead once Start has failed, and
// another command lives. An interrupt after the start doesn't end the command.
func TestInterruptedStart(t *testing.T) {
	t.Parallel()

	var command workload.Command

	command.Args = []string{stalls}

	handle, listener, _ := followed(t)

	played := new(slowGuest)
	played.commands, played.reached = make(map[string]time.Time), func(string) {}

	respond(t, handle, listener, played)

	other := handle.begin(t.Context(), command, io.Discard)

	moments := rapid.SampledFrom([]string{connected, sending, asked, running})
	times := rapid.Int64Range(0, int64(2*time.Millisecond))

	rapid.Check(t, func(draw *rapid.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		chosen, takes := moments.Draw(draw, "at"), time.Duration(times.Draw(draw, "takes"))
		after := time.Duration(times.Draw(draw, "after"))
		later := func() { time.AfterFunc(after, cancel) }
		// Before the request at once, so that none goes out.
		interrupt := map[bool]func(){true: cancel, false: later}[chosen == connected]

		played.Lock()
		played.signals, played.takes = 0, takes
		played.reached = func(moment string) {
			if moment == chosen {
				interrupt()
			}
		}
		handle.dialed = func() { played.reached(connected); played.reached(sending) }
		played.Unlock()

		started, err := handle.Start(ctx, command, io.Discard, io.Discard)
		if err != nil {
			got := played.beside(other)
			if !errors.Is(err, context.Canceled) || got.live != 0 ||
				chosen == connected && got.signals > 0 {
				draw.Fatalf("%v, %+v", err, got)
			}

			return
		}

		cancel()

		_, err = started.Wait()

		time.Sleep(10 * time.Millisecond) // A wrong signal would take a moment.

		got := played.beside(other)
		if !errors.Is(err, context.Canceled) || got != (tally{1, 0}) {
			draw.Fatalf("%v, %+v", err, got)
		}

		_ = started.Signal(workload.Kill) // The next check notices if it goes on.
	})
}

// A workload that says nothing can't hold up an interrupt.
func TestInterruptedStartSilent(t *testing.T) {
	t.Parallel()

	handle, _, _ := followed(t) // Nobody accepts, so the requests wait.

	ctx, cancel := context.WithTimeout(t.Context(), askAgain)
	defer cancel()

	var command workload.Command

	_, err := handle.Start(ctx, command, io.Discard, io.Discard)

	end, _ := ctx.Deadline()
	if took := time.Since(end); !errors.Is(err, context.DeadlineExceeded) || took > 2*time.Second {
		t.Fatalf("%v after %v", err, took)
	}
}
