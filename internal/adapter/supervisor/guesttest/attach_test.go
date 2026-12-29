// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/adapter/supervisor/supervisortest"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
)

const (
	notAttachable = `control error -32003 not_attachable: ` +
		`"only the first client can attach, to a main process that waits for it"`
	mainName = "main"
	catCmd   = "cat"
)

// attach starts the main process.
func (b *box) attach(ctx context.Context) (*control.Stream, error) {
	return b.attachTo(ctx, "main", 0)
}

func (b *box) attachTo(ctx context.Context, task string, offset int) (*control.Stream, error) {
	//nolint:exhaustruct_v5 // no _meta
	params := guestv1.AttachParams{TaskId: task, Tunnel: *control.TunnelIDs()}
	params.Tunnel.Offset = &offset
	result := guestv1.AttachResult{NextOffset: 1, Exited: true}

	stream, err := b.call(ctx, "attach", params, &result)
	if err == nil && (result.NextOffset != 0 || result.Exited) {
		b.t.Errorf("attached to %+v", result)
	}

	return stream, err
}

// term ends the main process, and returns the error.
func (b *box) term(ctx context.Context) string {
	//nolint:exhaustruct_v5 // the container alone
	params := guestv1.SignalParams{Container: new("main"), Signal: "TERM"}
	_, err := b.call(ctx, "signal", params, nil)

	return fmt.Sprint(err)
}

// The main process starts with the first client that asks for it. Of two at once,
// one gets all of the output, also if it comes late and pauses.
func TestAttach(t *testing.T) {
	t.Parallel()

	onBox(t, func(box *box) {
		box.program = "big"

		time.Sleep(time.Hour)

		_, other := box.attachTo(box.t.Context(), "other", 0)
		_, later := box.attachTo(box.t.Context(), "main", 1)
		box.expect(fmt.Sprint(other, later, len(box.Started)), notAttachable+" "+notAttachable+" 0")

		got := make(chan string, 2)

		for range 2 {
			go func() {
				stream, err := box.attach(box.t.Context())

				time.Sleep(time.Hour)

				got <- fmt.Sprint(err, read(stream))
			}()
		}

		one, two := <-got, <-got
		box.expect(fmt.Sprint(min(one, two), max(one, two), len(box.runs)),
			"<nil>"+zeros+notAttachable+`"" 0 ""`+cutOff+"1")
	})
}

// If OnAttach refuses, nothing ever starts, and a signal finds no process.
func TestRefusedAttach(t *testing.T) {
	t.Parallel()

	onBox(t, func(box *box) {
		box.program, box.refuses = sleep, true
		_, one := box.attach(box.t.Context())
		box.refuses = false
		_, two := box.attach(box.t.Context())

		box.expect(fmt.Sprint(one, two, len(box.Started)), notAttachable+" "+notAttachable+" 0")
		box.expect(box.term(box.t.Context()), `control error -32603 internal: "it doesn't run"`)
	})
}

// A client that leaves doesn't stop the start. A signal waits for it, but not
// longer than its own client.
func TestClientLeavesStart(t *testing.T) {
	t.Parallel()

	onBox(t, func(box *box) {
		box.program, box.before = sleep, time.Minute
		began := time.Now()

		ctx, cancel := context.WithTimeout(box.t.Context(), time.Second)
		defer cancel()

		_, err := box.attach(ctx)

		short, cancel := context.WithTimeout(box.t.Context(), time.Second)
		defer cancel()

		//nolint:exhaustruct_v5 // never sent
		_, late := box.guest.Signal(short, guestv1.SignalParams{Container: new("main")})
		if took := time.Since(began); err == nil || late == nil || took != 2*time.Second {
			box.t.Errorf("after %v: %v, signal: %v", took, err, late)
		}

		box.expect(box.term(box.t.Context())+time.Since(began).String(), "<nil>1m0s")
		box.expect(fmt.Sprintf("%.40v", <-box.streams), "exec tunnel: open: unexpected status 404")

		_, err = box.attach(box.t.Context())
		box.expect(fmt.Sprint(err, len(box.runs), isOver(box.guest)), notAttachable+" 1 false")
	})
}

// A start that fails is an error for its client and for each signal that waits,
// and ends the guest.
func TestFailedStart(t *testing.T) {
	t.Parallel()

	const cause = `"no \x1b[2Jprogram"`

	for program, test := range map[string]struct{ err, ended string }{
		nosuch: {"control error -32001 a: " + cause, notStarted + `guest error -32001 "a": ` + cause},
		// The session ends first.
		sleep: {`control error -32006 unavailable: "guest connection lost"`, lostSession},
	} {
		onBox(t, func(box *box) {
			box.program, box.before = program, time.Minute
			signaled := make(chan string, 1)

			if program == sleep {
				time.AfterFunc(time.Second, func() { _ = box.conn.Close() })
			}

			go func() {
				synctest.Wait() // until the start has begun

				signaled <- box.term(box.t.Context())
			}()

			_, err := box.attach(box.t.Context())
			box.expect(fmt.Sprint(err), test.err)
			box.expect(<-signaled, test.err)
			<-box.guest.Ended()
			box.expect(box.guest.Err().Error(), test.ended)
			time.Sleep(time.Minute) // The guest's side of a lost start ends late.
		})
	}
}

// The end of the main process has two signals: the exit code in its stream, and
// container.exited. They come in any order, also before the answer to the start,
// and the client can leave between them. The client gets the code from the stream,
// without a wait for that answer, and Exited the other one.
func TestMainExit(t *testing.T) {
	t.Parallel()

	for i := range 8 {
		late := time.Duration(i&1) * time.Minute

		onBox(t, func(box *box) { box.mainExit(late, i&2 != 0, i&4 != 0) })
	}
}

func (b *box) mainExit(late time.Duration, reportFirst, leaves bool) {
	b.program, b.late = sleep, late

	ctx, cancel := context.WithCancel(b.t.Context())
	defer cancel()

	got, began := make(chan string, 1), time.Now()

	go func() {
		stream, err := b.attach(ctx)
		got <- fmt.Sprint(read(stream), err)
	}()

	between := func(codes string) {
		synctest.Wait()
		b.expect(fmt.Sprint(b.Codes), codes)

		if leaves {
			cancel()
			synctest.Wait()
		}
	}

	synctest.Wait()

	if !reportFirst {
		b.runs["main"] <- "TERM"

		between("[]")
	}

	_ = b.conn.Send(fmt.Appendf(nil, `{"jsonrpc":"2.0","method":"container.exited",`+
		`"params":{"name":"main","finished_at_ms":1,"request_id":%q,"reason":"exited","code":7}}`, <-b.Started))

	between("[7]")

	if reportFirst { // Only the end of the client can end the output before all of it is there.
		b.expect(fmt.Sprint("done ", b.outputDone()), fmt.Sprint("done ", leaves))

		b.runs["main"] <- "TERM"
	}

	result, gone := <-got, leaves && (late > 0 || reportFirst)
	if (result == termed+"<nil>") == gone || time.Since(began) != 0 {
		b.t.Errorf("late %v, report first %t, leaves %t: %s", late, reportFirst, leaves, result)
	}

	time.Sleep(late) // Let the stand-in finish answering container.start.
	between("[7]")

	b.expect(fmt.Sprint("done ", b.outputDone()), "done true")
}

func (b *box) outputDone() bool {
	select {
	case <-b.guest.MainOutputDone():
		return true
	default:
		return false
	}
}

// Input written after attach returns while the guest hasn't opened its input
// stream yet arrives in order, followed by EOF.
func TestAttachInput(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		alphabet := rapid.RuneFrom([]rune("abcd01\n"))
		pieces := rapid.SliceOfN(rapid.StringOfN(alphabet, 1, 16, 16), 1, 6).Draw(draw, "pieces")
		want, wrong := strings.Join(pieces, ""), ""

		onBox(t, func(box *box) {
			box.program, box.after = catCmd, time.Second

			stream, err := box.attach(box.t.Context())
			if err != nil {
				wrong = fmt.Sprint("attach: ", err)

				return
			}

			wrote := make(chan error, 1)

			go func() {
				var writeErr error

				for _, piece := range pieces {
					_, e := stream.Write([]byte(piece))
					writeErr = errors.Join(writeErr, e)
				}

				wrote <- errors.Join(writeErr, stream.CloseWrite())
			}()

			var out bytes.Buffer

			code, err := stream.Copy(&out, io.Discard)
			err = errors.Join(err, <-wrote)

			if err != nil || code != 7 || out.String() != want {
				wrong = fmt.Sprintf("got %q code %d err %v, want %q", out.String(), code, err, want)
			}
		})

		if wrong != "" {
			draw.Fatal(wrong)
		}
	})
}

// Input written while the guest's start fails never appears in logs or errors.
func TestAttachInputSecret(t *testing.T) {
	t.Parallel()

	const marker = "marked-input-line"

	var logs bytes.Buffer

	onBox(t, func(box *box) {
		box.router, _ = control.NewRouter(box.guest, slog.New(slog.NewTextHandler(&logs, nil)))
		box.program, box.after = catCmd, time.Second

		stream, err := box.attach(box.t.Context())
		if err != nil {
			box.t.Fatalf("attach: %v", err)
		}

		// Close the session while input is blocked waiting for the input stream.
		time.AfterFunc(100*time.Millisecond, func() { _ = box.conn.Close() })

		_, writeErr := stream.Write([]byte(marker))
		_, copyErr := stream.Copy(io.Discard, io.Discard)

		<-box.guest.Ended()
		all := fmt.Sprint(logs.String(), writeErr, copyErr, box.guest.Err())

		if (writeErr == nil && copyErr == nil) || strings.Contains(all, marker) {
			box.t.Fatalf("unexpected result or leaked input: %v, %v", writeErr, copyErr)
		}

		time.Sleep(time.Second) // Let the guest's delayed stream goroutine finish.
	})
}

const tooOldMsg = "the workload's image is too old for a terminal"

// TestAttachTty verifies tty_size refusal without a terminal, forwarding with a
// terminal, and replacing streams_unsupported with a clear message.
func TestAttachTty(t *testing.T) {
	t.Parallel()

	t.Run("size refused without tty", checkAttachSizeRefused)
	t.Run("size forwarded with tty", checkAttachSizeForwarded)
	t.Run("old image on create", func(t *testing.T) { t.Parallel(); checkOldImage(t, true) })
	t.Run("old image on attach", func(t *testing.T) { t.Parallel(); checkOldImage(t, false) })
}

func attachReq(size *guestv1.TtySize) guestv1.AttachParams {
	return guestv1.AttachParams{
		UnderscoreMeta: nil, TaskId: mainName, TtySize: size, Tunnel: *control.TunnelIDs(),
	}
}

func checkAttachSizeRefused(t *testing.T) {
	t.Parallel()
	onBox(t, func(box *box) {
		box.program = sleep
		size := &guestv1.TtySize{Width: 80, Height: 24}

		_, err := box.call(box.t.Context(), "attach", attachReq(size), nil)
		box.expect(fmt.Sprint(err),
			`control error -32602 invalid_params: "tty_size requires a container with a terminal"`)

		_, err = box.attach(box.t.Context()) // Slot wasn't consumed.
		if err != nil {
			box.t.Fatalf("follow-up attach failed: %v", err)
		}
	})
}

func checkAttachSizeForwarded(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		machine, got := supervisortest.New(t), make(chan *guestv1.TtySize, 1)
		c := &machine.Config.Create
		c.Hold, c.Tty, c.Stdin = false, true, true
		c.Args, c.WorkingDir = new([]string{"sh"}), new("/")
		c.Security.Main = &guestv1.TaskSecurity{Landlock: "none"}
		machine.Config.OnAttach = func() bool { return true }
		machine.Calls.ContainerStart = func(
			_ context.Context, p guestv1.ContainerStartParams,
		) (guestv1.ContainerStartResult, error) {
			got <- p.TtySize

			return guestv1.ContainerStartResult{Started: true}, nil
		}

		guest, _ := machine.Connect(t)
		size := &guestv1.TtySize{Width: 120, Height: 40}

		_, tun, err := guest.Attach(t.Context(), attachReq(size))
		if err != nil {
			t.Fatal(err)
		}

		_ = tun.Close()

		if s := <-got; s == nil || *s != *size {
			t.Fatalf("got tty_size %+v, want %+v", s, size)
		}
	})
}

func checkOldImage(t *testing.T, onCreate bool) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		machine := supervisortest.New(t)
		old := &hostconn.CallError{
			Code: guestv1.ErrorCodeInvalidParams, Reason: "streams_unsupported",
			Err: errors.New("streams_unsupported"), //nolint:err113 // test fixture
		}

		if onCreate {
			machine.Create(func() error { return old })
			go machine.Boot(t.Context())

			_, err := supervisor.Start(t.Context(), machine, machine.Config)
			checkTooOld(t, err)

			return
		}

		machine.Config.OnAttach = func() bool { return true }
		machine.Calls.ContainerStart = func(
			context.Context, guestv1.ContainerStartParams,
		) (guestv1.ContainerStartResult, error) {
			return guestv1.ContainerStartResult{}, old
		}

		guest, _ := machine.Connect(t)
		_, _, err := guest.Attach(t.Context(), attachReq(nil))
		<-guest.Ended()
		checkTooOld(t, err)
		checkTooOld(t, guest.Err())
	})
}

func checkTooOld(t *testing.T, err error) {
	t.Helper()

	if err == nil || !strings.Contains(err.Error(), tooOldMsg) ||
		strings.Contains(err.Error(), "streams_unsupported") {
		t.Fatalf("got %v, want %q without raw reason", err, tooOldMsg)
	}
}
