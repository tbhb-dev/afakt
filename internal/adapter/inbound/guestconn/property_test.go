// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/adapter/inbound/guestconn:guestconn_test --test_arg=-rapid.seed=SEED

// The properties, as a failed case names them.
const (
	keepsSession = "an honest guest lost its session"
	readsAll     = "a reader didn't get exactly what was printed"
	leavesNone   = "something stayed of a command, or was gone too early"
)

// An honest guest never loses its session, whatever it and the host do with
// their commands, and in whichever order.
func TestHonestGuestKeepsSession(t *testing.T) {
	t.Parallel()
	check(t, keepsSession)
}

// Each reader gets exactly what the other side printed, in order and as soon as
// it's there, then how the command ended, and all of that also after the session.
func TestReadersGetWhatWasPrinted(t *testing.T) {
	t.Parallel()
	check(t, readsAll)
}

// The guest can open a stream exactly as long as the host waits for it, and after
// Close no reader or writer waits, and the host keeps nothing of the command.
func TestNothingStaysAfterClose(t *testing.T) {
	t.Parallel()
	check(t, leavesNone)
}

// check looks for a sequence that breaks property first. A case that breaks
// another one ends there, because the model no longer fits, and is left to the
// test of that one.
func check(t *testing.T, property string) {
	t.Helper()

	rapid.Check(t, func(run *rapid.T) {
		var game player

		drawn := turns().Draw(run, "turns")
		gone := rapid.Bool().Draw(run, "the guest goes away")

		// The helpers need a testing.T, and rapid shrinks only what fails outside.
		synctest.Test(t, func(t *testing.T) {
			game.guest, game.t = commanded(t), t
			game.play(drawn, gone)
		})

		if game.broken == property {
			run.Logf("%s", game.detail) // apart, because it differs between cases of one fault
			run.Fatal(property)
		}
	})
}

// turn is some steps in a row for one command. A number that no command has yet
// runs the next one.
type turn struct {
	command int
	steps   []string
}

// turns draws up to 8 turns of up to 8 steps. The steps that most commands need
// come up three times as often.
func turns() *rapid.Generator[[]turn] {
	common := []string{"answer", "open output", "print 1 KiB", "read", "exit 0", "stall"}
	names := slices.Concat(common, common, slices.Sorted(maps.Keys(steps())))

	return rapid.SliceOfN(rapid.Custom(func(run *rapid.T) turn {
		return turn{
			rapid.IntRange(0, 7).Draw(run, "command"),
			rapid.SliceOfN(rapid.SampledFrom(names), 1, 8).Draw(run, "steps"),
		}
	}), 1, 8)
}

// steps has what the guest, the host or the clock does in each step. What an
// honest guest or host can't do anymore does nothing.
func steps() map[string]func(*player, *command) {
	return map[string]func(*player, *command){
		"open output": func(p *player, c *command) {
			p.open(c, c.path, c.exec.Tunnel.Id, &c.output, c.body)
		},
		"print 1 byte": printed(1),
		"print 1 KiB":  printed(1 << 10),
		"print 32 KiB": printed(shared.MaxPayload),
		"read":         func(_ *player, c *command) { c.read() },
		"exit 0": func(_ *player, c *command) {
			c.print(stFrame(`{"type":"exit","code":0}`), event{exitStatus, nil})
			c.print(nil, event{noFrame, io.EOF})
		},
		"end, no status":     func(_ *player, c *command) { c.print(nil, event{noFrame, guestconn.ErrOutputLost}) },
		"open input":         openInput,
		"answer":             reply(executed),
		"refuse":             reply(refused),
		"give up":            func(_ *player, c *command) { c.cancel() },
		"write 1 byte":       func(_ *player, c *command) { c.write(1) },
		"write 100 KiB":      func(_ *player, c *command) { c.write(100 << 10) },
		"end the input":      func(_ *player, c *command) { c.write(0) },
		"close":              func(_ *player, c *command) { c.close() },
		"stall":              stalled,
		"wrong ID":           func(p *player, c *command) { p.open(c, c.path, "t_00000000000000000000000000", nil, nil) },
		"wrong path":         func(p *player, c *command) { p.open(c, c.path+"0", c.exec.Tunnel.Id, nil, nil) },
		"wait 1ms":           wait(time.Millisecond),
		"wait 30s":           wait(30 * time.Second),
		"wait 1m less 1ns":   wait(time.Minute - 1),
		"wait 1m":            wait(time.Minute),
		"wait 1h":            wait(time.Hour),
		"container exits":    container(exited, false),
		"container refused":  container(refused, false),
		"container given up": container(exited, true),
	}
}

// The texts of the events with a command's exit status, and with an error.
const exitStatus, noFrame = "3exit", "0"

// event is what ReadFrame returns: a frame's channel and content, or an error.
type event struct {
	Text string
	Err  error
}

// command is one command, and what the model knows of it.
type command struct {
	exec   *guestconn.Exec
	path   string
	callID string
	cancel context.CancelFunc
	done   chan error // the call's result

	replied       bool
	limit         time.Time // for opening its streams, once it's answered
	output, input bool      // whether each stream has opened

	body     io.Reader   // the output stream
	prints   chan []byte // what the guest has yet to send there, and nil as its end
	count    int         // of the frames that were printed
	finished bool        // the guest ended the output
	left     []event     // what ReadFrame has yet to return, once output is open
	over     bool        // ReadFrame returns the error in left from now on
	cut      bool        // the guest went away, maybe before all of left was there

	reading chan event // set while a reader waits
	writing chan error // set while a writer waits
	ended   bool       // the host ended the input
}

// player plays the turns against the host, and compares it with the model.
type player struct {
	*guest

	t              *testing.T
	commands       []*command
	gone           bool // the guest went away
	broken, detail string
}

func (p *player) failf(property, format string, args ...any) {
	if p.broken == "" {
		p.broken, p.detail = property, fmt.Sprintf(format, args...)
	}
}

func (p *player) play(turns []turn, gone bool) {
	for _, turn := range turns {
		number := min(turn.command, len(p.commands))
		if number == len(p.commands) {
			p.commands = append(p.commands, p.run("abcdefgh"[number:number+1]))
		}

		for _, step := range turn.steps {
			steps()[step](p, p.commands[number])

			if !p.settled(step) {
				return
			}
		}
	}

	if gone {
		for _, cmd := range p.commands {
			cmd.cut = !cmd.fits()
		}

		_ = p.client.Close()
		p.gone = true
	}

	// The session has ended before the next read, so that a failure repeats.
	if p.settled("the guest goes away") {
		p.finish()
	}
}

// finish reads what's left of each command and the error after it, and closes it.
func (p *player) finish() {
	for _, cmd := range p.commands {
		for done := false; !done && (p.gone || cmd.ready()); {
			done = cmd.over
			cmd.read()

			if !p.settled("read the rest") {
				return
			}
		}
	}

	for _, cmd := range p.commands {
		cmd.close()
		cmd.cancel()
	}

	if p.settled("close all") && !p.gone && p.control.Kept() != 0 {
		p.failf(leavesNone, "the host keeps entries: %d", p.control.Kept())
	}
}

// settled waits until nothing moves, and compares each command with the model.
func (p *player) settled(after string) bool {
	reason := p.reason()
	if reason != nil && !p.gone {
		p.failf(keepsSession, "after %q: %v", after, reason)
	}

	for _, cmd := range p.commands {
		if !cmd.output && cmd.late() {
			cmd.end(guestconn.ErrNotOpened)
		}

		p.compareOutput(cmd, after)
		p.compareInput(cmd, after)
	}

	return p.broken == ""
}

func (p *player) compareOutput(cmd *command, after string) {
	select {
	case got := <-cmd.reading:
		cmd.reading = nil

		if !p.expected(cmd, got) {
			p.failf(readsAll, "after %q: %s read %.40v of %.40v", after, cmd.path, got, cmd.left)
		}
	default:
		if cmd.reading != nil && (cmd.over || p.gone) {
			p.failf(leavesNone, "after %q: a reader of %s still waits", after, cmd.path)
		} else if cmd.reading != nil && cmd.ready() {
			p.failf(readsAll, "after %q: %s read nothing of %.40v", after, cmd.path, cmd.left)
		}
	}
}

// expected goes on to the next event if got is what ReadFrame had to return.
func (p *player) expected(cmd *command, got event) bool {
	if cmd.ready() && got.Text == cmd.left[0].Text && errors.Is(got.Err, cmd.left[0].Err) {
		cmd.over = cmd.over || got.Err != nil || got.Text == exitStatus
		if got.Err == nil {
			cmd.left = cmd.left[1:] // the error after the end stays
		}

		return true
	}

	// The end of the session can come before the rest.
	lost := cutAfterEnd(cmd, got.Err)
	if lost {
		cmd.end(got.Err)
	}

	return lost
}

func cutAfterEnd(cmd *command, err error) bool {
	if !cmd.cut || err == nil || errors.Is(err, io.EOF) {
		return false
	}

	return cmd.finished || !errors.Is(err, guestconn.ErrOutputLost)
}

func (p *player) compareInput(cmd *command, after string) {
	ended := p.gone || cmd.inputEnded()

	select {
	case err := <-cmd.writing:
		cmd.writing = nil

		if (err != nil || !cmd.input) && !ended {
			p.failf(readsAll, "after %q: input of %s: %v", after, cmd.path, err)
		}
	default:
		if cmd.writing != nil && (cmd.input || ended) {
			p.failf(leavesNone, "after %q: a writer of %s still waits", after, cmd.path)
		}
	}
}

// run starts a command, whose guest prints as fast as the host reads.
func (p *player) run(name string) *command {
	exec := p.control.OpenExec(name)
	ctx, cancel := context.WithCancel(p.t.Context())
	params := guestv1.ExecParams{ //nolint:exhaustruct_v5 // fixture
		Id: name, Tunnel: &exec.Tunnel,
		Command: guestv1.Command{Args: []string{name}}, //nolint:exhaustruct_v5 // no Env or Dir
	}
	body, out := io.Pipe()
	prints := make(chan []byte, 128) // room for each step

	go func() {
		for data := range prints {
			_, _ = out.Write(data)
			if data == nil {
				_ = out.Close()
			}
		}
	}()

	p.t.Cleanup(func() {
		_, _ = exec.Close(), body.Close()

		cancel()
		close(prints)
	})

	return &command{ //nolint:exhaustruct_v5 // nothing happened yet
		done: p.call(ctx, "exec", params), callID: p.receive(p.t), cancel: cancel,
		exec: exec, path: "/v1/execs/" + name, body: body, prints: prints,
	}
}

// ready reports whether ReadFrame has something to return, and doesn't wait.
func (c *command) ready() bool { return c.over || c.output && len(c.left) > 0 }

// inputEnded reports whether the command takes no more input, as once the host has
// seen its exit status.
func (c *command) inputEnded() bool {
	return c.over || c.ready() && c.left[0].Text == exitStatus || !c.input && c.late()
}

// fits reports whether the command exited, and all its output surely fits into the
// stream's window. The host then has it, also after the session.
func (c *command) fits() bool {
	size := 0
	for _, event := range c.left {
		size += len(event.Text) + 2 // the rest of the frame's header
	}

	return c.output && size < 48<<10 && slices.Contains(c.left, event{exitStatus, nil})
}

func (c *command) late() bool { return !c.limit.IsZero() && !time.Now().Before(c.limit) }

// end is what ends the command for the host, unless something did before.
func (c *command) end(why error) {
	if !c.over {
		c.over, c.left = true, []event{{noFrame, why}}
	}
}

func (c *command) close() {
	_ = c.exec.Close()
	c.end(guestconn.ErrExecClosed)
}

func (c *command) read() {
	if c.reading == nil {
		result := make(chan event, 1)
		c.reading = result

		go func() {
			frame, err := c.exec.ReadFrame()
			text := fmt.Sprint(int(frame.Channel), string(frame.Data), frame.Status.Type)

			result <- event{text, err}
		}()
	}
}

// write writes input, or ends it if size is 0.
func (c *command) write(size int) {
	if c.writing != nil || c.ended {
		return
	}

	result := make(chan error, 1)
	c.writing, c.ended = result, size == 0

	go func() {
		if size == 0 {
			result <- c.exec.CloseWrite()

			return
		}

		_, err := c.exec.Write(make([]byte, size))
		result <- err
	}()
}

// print sends data to the output stream, or ends it if data is nil. ReadFrame then
// returns next.
func (c *command) print(data []byte, next event) {
	if !c.finished {
		c.prints <- data

		c.left = append(c.left, next)
		c.finished = data == nil
	}
}

func printed(size int) func(*player, *command) {
	return func(_ *player, cmd *command) {
		// Each frame differs from the ones beside it, also in its channel.
		channel := []shared.Channel{shared.Output, shared.ErrorOutput}[cmd.count%2]
		text := strings.Repeat(string(rune('a'+cmd.count%26)), size)
		cmd.count++

		var frame bytes.Buffer

		_ = shared.WriteFrame(&frame, shared.Frame{Channel: channel, Payload: []byte(text)})
		cmd.print(frame.Bytes(), event{fmt.Sprint(int(channel), text), nil})
	}
}

func reply(message string) func(*player, *command) {
	return func(game *player, cmd *command) {
		if cmd.replied {
			return
		}

		cmd.replied = true
		game.send(game.t, cmd.callID, message)

		// If the host gave up, the answer is late, and starts no time limit.
		if <-cmd.done == nil {
			cmd.limit = time.Now().Add(time.Minute)
		}
	}
}

// open opens a stream with this ID, and sets opened. The host has to refuse it if
// it's open already, or if nobody waits for it, as for a wrong ID without opened.
func (p *player) open(cmd *command, path, tunnelID string, opened *bool, body io.Reader) {
	want := http.StatusOK
	if opened == nil || *opened || cmd.over || cmd.late() {
		body, want = http.NoBody, http.StatusNotFound
	} else {
		*opened = true
	}

	stream := postExec(p.t, p.client, path, tunnelID, body)
	p.t.Cleanup(func() { _ = stream.Body.Close() })

	// Without a status, the session is over.
	if stream.StatusCode != 0 && stream.StatusCode != want {
		p.failf(leavesNone, "a stream of %s got %d, and not %d", path, stream.StatusCode, want)
	}

	go func() { _, _ = io.Copy(io.Discard, stream.Body) }()
}

func openInput(p *player, cmd *command) {
	p.open(cmd, cmd.path, cmd.exec.Tunnel.InputId, &cmd.input, http.NoBody)
}

// stalled closes a command while its guest reads nothing at all, and a writer
// waits for that. Steps on their own almost never meet like this.
func stalled(game *player, cmd *command) {
	openInput(game, cmd)
	synctest.Wait()

	gate := make(chan struct{})
	game.gate.Store(&gate)
	cmd.write(1 << 20)
	synctest.Wait()
	cmd.close()
	synctest.Wait()

	if cmd.writing != nil && len(cmd.writing) == 0 {
		game.failf(leavesNone, "a writer of %s still waits after Close", cmd.path)
	}

	game.gate.Store(nil)
	close(gate)
}

func wait(pause time.Duration) func(*player, *command) {
	return func(*player, *command) { time.Sleep(pause) }
}

// container starts a container, and the guest then sends message. If it's late, the
// host has given up before and the guest refuses, but the exit may still come.
func container(message string, late bool) func(*player, *command) {
	return func(game *player, _ *command) {
		ctx, cancel := context.WithCancel(game.t.Context())
		defer cancel()

		game.call(ctx, "container.start", started)
		callID := game.receive(game.t)

		if late {
			cancel()
			synctest.Wait()
			game.send(game.t, callID, refused)
		}

		game.send(game.t, callID, message)
		synctest.Wait()

		if message == exited && len(game.ended) == 0 {
			<-game.exited
		}
	}
}
