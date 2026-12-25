// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guesttest_test

import (
	"context"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/control"
)

const notAttachable = `control error -32003 not_attachable: ` +
	`"only the first client can attach, to a main process that waits for it"`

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
		box.expect(fmt.Sprint(other, later, len(box.started)), notAttachable+" "+notAttachable+" 0")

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

		box.expect(fmt.Sprint(one, two, len(box.started)), notAttachable+" "+notAttachable+" 0")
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
		box.expect(fmt.Sprintf("%.39v", <-box.streams), "open exec tunnel: unexpected status 404")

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
		sleep: {`control error -32006 unavailable: "guest connection lost"`, "guest connection lost"},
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
// without a wait for that answer, and Exited the other one. The guest goes on.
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
		b.expect(fmt.Sprint(b.codes, isOver(b.guest)), codes+" false")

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
		`"params":{"name":"main","finished_at_ms":1,"request_id":%q,"reason":"exited","code":7}}`, <-b.started))

	between("[7]")

	if reportFirst {
		b.runs["main"] <- "TERM"
	}

	result, gone := <-got, leaves && (late > 0 || reportFirst)
	if (result == termed+"<nil>") == gone || time.Since(began) != 0 {
		b.t.Errorf("late %v, report first %t, leaves %t: %s", late, reportFirst, leaves, result)
	}

	time.Sleep(time.Hour)

	b.expect(b.cat("cat"), catted)
	between("[7]")
}
