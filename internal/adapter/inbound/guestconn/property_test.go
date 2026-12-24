// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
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
		var broken, detail string

		drawn := turns().Draw(run, "turns")
		gone := rapid.Bool().Draw(run, "the guest goes away")

		// The helpers need a testing.T, and rapid shrinks only what fails outside.
		synctest.Test(t, func(t *testing.T) { //nolint:thelper // the body of the test
			game := &player{guest: alone(t), t: t} //nolint:exhaustruct_v5 // no commands yet
			game.play(drawn, gone)
			broken, detail = game.broken, game.detail
		})

		if broken == property {
			run.Log(detail) // apart, because it differs between cases of one fault
			run.Fatal(property)
		}
	})
}

// alone is commanded, for a host that serves only this guest.
func alone(t *testing.T) *guest {
	t.Helper()

	host, credentials, err := shared.New()
	if err != nil {
		t.Fatal(err)
	}

	machine := &workload{ //nolint:exhaustruct_v5 // no tunnels
		listener: newMemory(), guest: credentials, ended: make(chan error, 1),
		control: make(chan *guestconn.Control, 1), exited: make(chan guestv1.ContainerExitedParams, 1),
	}
	config := guestconn.Config{ //nolint:exhaustruct_v5 // no tunnels
		Ended:  func(why error) { machine.ended <- why },
		Ready:  func(control *guestconn.Control) { machine.control <- control },
		Exited: func(params guestv1.ContainerExitedParams) { machine.exited <- params },
	}

	go func() {
		err := guestconn.ServeOne(t.Context(), <-machine.listener.conns, host, config)
		if err != nil {
			machine.ended <- err
		}
	}()

	sender, from := machine.command(t)

	return &guest{machine, <-machine.control, sender, from}
}

// turn is some steps in a row for one command. The first turn of a command also
// runs it.
type turn struct {
	command int
	steps   []step
}

// step is what the guest, the host or the clock does.
type step struct {
	name string
	do   func(*player, *command)
}

// GoString is how rapid prints a turn of a failed case.
func (t turn) GoString() string {
	names := make([]string, 0, len(t.steps))
	for _, step := range t.steps {
		names = append(names, step.name)
	}

	return fmt.Sprintf("%c: %s", 'a'+t.command, strings.Join(names, ", "))
}

// turns draws up to 8 turns of up to 8 steps, for up to 8 commands.
func turns() *rapid.Generator[[]turn] {
	return rapid.SliceOfN(rapid.Custom(func(run *rapid.T) turn {
		return turn{
			rapid.IntRange(0, 7).Draw(run, "command"),
			rapid.SliceOfN(rapid.SampledFrom(steps()), 1, 8).Draw(run, "steps"),
		}
	}), 1, 8)
}

// steps has each step, and the ones that most commands need three times. What an
// honest guest or host can't do anymore does nothing.
func steps() []step {
	common := []step{
		{"open output", func(p *player, c *command) { p.openOutput(c) }},
		{"print 1 byte", printed(1)},
		{"print 1000 bytes", printed(1000)},
		{"read", func(_ *player, c *command) { c.read() }},
		{"exit", finish("exit", stFrame(`{"type":"exit","code":0}`))},
	}

	return slices.Concat(common, common, common, []step{
		{"open input", func(p *player, c *command) { p.openInput(c) }},
		{"answer", reply(executed)},
		{"refuse", reply(refused)},
		{"give up", giveUp},
		{"print 32 KiB", printed(shared.MaxPayload)},
		{"end without a status", finish(guestconn.ErrLost.Error(), nil)},
		{"write 1 byte", func(_ *player, c *command) { c.write(1) }},
		{"write 100 KiB", func(_ *player, c *command) { c.write(100 << 10) }},
		{"end the input", func(_ *player, c *command) { c.write(0) }},
		{"close", func(_ *player, c *command) { c.close() }},
		{"write and close while stalled", stalled},
		{"wrong ID", func(p *player, c *command) { p.open(c.path, "t_00000000000000000000000000", nil) }},
		{"wrong path", func(p *player, c *command) { p.open(c.path+"0", c.exec.Tunnel.Id, nil) }},
		{"wait 1ms", wait(time.Millisecond)},
		{"wait 30s", wait(30 * time.Second)},
		{"wait 1ns less than 1m", wait(time.Minute - 1)},
		{"wait 1m", wait(time.Minute)},
		{"wait 1h", wait(time.Hour)},
		{"container exits", container(exited)},
		{"container refused", container(refused)},
		{"container given up", container("")},
	})
}

// command is one command, and what the model knows of it.
type command struct {
	exec   *guestconn.Exec
	path   string
	callID string
	cancel context.CancelFunc
	done   chan error // the call's result

	replied, givenUp bool
	limit            time.Time // for opening its streams, once it's answered
	output, input    bool      // whether each stream has opened

	body     io.ReadCloser // the output stream, which sends prints until nil
	prints   chan []byte
	count    int      // of the frames that were printed
	finished bool     // the guest ended the output
	lines    []string // what's left for ReadFrame: each frame's channel and text, and the end
	over     string   // the error of ReadFrame from now on
	complete bool     // all of lines had arrived when the guest went away

	reading     chan string // set while a reader waits
	writing     chan error  // set while a writer waits
	sent, tried string      // the input that arrived for sure, and that may have
	received    string      // the input that the guest got
}

// player plays the turns against the host, and compares it with the model.
type player struct {
	*guest

	t              *testing.T
	commands       [8]*command
	gone           bool // the guest went away
	broken, detail string
}

func (p *player) fail(property, format string, args ...any) {
	if p.broken == "" {
		p.broken, p.detail = property, fmt.Sprintf(format, args...)
	}
}

func (p *player) play(turns []turn, gone bool) {
	for _, turn := range turns {
		if p.commands[turn.command] == nil {
			p.commands[turn.command] = p.run(turn.command)
		}

		for _, step := range turn.steps {
			step.do(p, p.commands[turn.command])

			if !p.settled(step.name) {
				return
			}
		}
	}

	if gone {
		for _, cmd := range p.commands {
			if cmd != nil {
				cmd.complete = cmd.arrived()
			}
		}

		_ = p.client.Close()
		p.gone = true
	}

	// The session has ended before the next read, so that a failure repeats.
	if p.settled("the guest goes away") {
		p.finish()
	}
}

// finish reads what's left of each command, and closes it.
func (p *player) finish() {
	for _, cmd := range p.commands {
		for cmd != nil && cmd.over == "" && (p.gone || cmd.line() != "") {
			cmd.read()

			if !p.settled("read the rest") {
				return
			}
		}
	}

	for _, cmd := range p.commands {
		if cmd != nil {
			cmd.close()
			cmd.cancel()
		}
	}

	if !p.settled("close all") || p.gone {
		return
	}

	if kept := p.control.Kept(); kept != 0 {
		p.fail(leavesNone, "the host keeps entries: %d", kept)
	}
}

// settled waits until nothing moves, and compares each command with the model.
func (p *player) settled(after string) bool {
	if reason := p.reason(); reason != nil && !p.gone {
		p.fail(keepsSession, "after %q: %v", after, reason)
	}

	for _, cmd := range p.commands {
		if cmd != nil && p.broken == "" {
			p.compareOutput(cmd, after)
			p.compareInput(cmd, after)
		}
	}

	return p.broken == ""
}

func (p *player) compareOutput(cmd *command, after string) {
	if !cmd.output && cmd.late() {
		cmd.end(guestconn.ErrNotOpened)
	}

	want := cmd.line()

	select {
	case got := <-cmd.reading:
		cmd.reading = nil

		switch {
		case got == want && want != "":
			cmd.took()
		case p.gone && got == guestconn.ErrLost.Error() && !cmd.complete:
			cmd.over = got
		default:
			p.fail(readsAll, "after %q: %s read %.40q, not %.40q", after, cmd.path, got, want)
		}
	default:
		if cmd.reading != nil && (cmd.over != "" || p.gone) {
			p.fail(leavesNone, "after %q: a reader of %s still waits", after, cmd.path)
		} else if cmd.reading != nil && want != "" {
			p.fail(readsAll, "after %q: %s read nothing, not %.40q", after, cmd.path, want)
		}
	}
}

func (p *player) compareInput(cmd *command, after string) {
	// A command takes no more input once the host has seen its exit status.
	ends := cmd.over != "" || cmd.line() == "exit" || !cmd.input && cmd.late() || p.gone

	select {
	case err := <-cmd.writing:
		cmd.writing = nil

		if err == nil {
			cmd.sent = cmd.tried
		}

		if (err != nil || !cmd.input) && !ends {
			p.fail(readsAll, "after %q: input of %s: %v", after, cmd.path, err)
		}
	default:
		if cmd.writing != nil && (cmd.input || ends) {
			p.fail(leavesNone, "after %q: a writer of %s still waits", after, cmd.path)
		}
	}

	if !strings.HasPrefix(cmd.received, cmd.sent) || !strings.HasPrefix(cmd.tried, cmd.received) {
		p.fail(readsAll, "after %q: %s got %d bytes of input, and not %d to %d",
			after, cmd.path, len(cmd.received), len(cmd.sent), len(cmd.tried))
	}
}

// run starts a command, whose guest prints as fast as the host reads.
func (p *player) run(number int) *command {
	name := string(rune('a' + number))
	exec := p.control.OpenExec(name)
	ctx, cancel := context.WithCancel(p.t.Context())
	params := guestv1.ExecParams{ //nolint:exhaustruct_v5 // fixture
		Id: name, Tunnel: &exec.Tunnel,
		Command: guestv1.Command{Args: []string{name}}, //nolint:exhaustruct_v5 // no Env or Dir
	}
	done := p.call(ctx, "exec", params)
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
		_, _, _ = exec.Close(), body.Close(), out.Close()

		cancel()
		close(prints)
	})

	return &command{ //nolint:exhaustruct_v5 // nothing happened yet
		exec: exec, path: "/v1/execs/" + name, callID: p.receive(p.t), cancel: cancel, done: done,
		body: body, prints: prints,
	}
}

// line is what ReadFrame gives next, or nothing if it has to wait.
func (c *command) line() string {
	if c.over != "" || !c.output || len(c.lines) == 0 {
		return c.over
	}

	return c.lines[0]
}

// took goes on to the next line. The error after the end stays.
func (c *command) took() {
	if c.over != "" {
		return
	}

	switch c.lines[0] {
	case "exit":
		c.over = io.EOF.Error()
	case guestconn.ErrLost.Error():
		c.over = c.lines[0]
	}

	c.lines = c.lines[1:]
}

// arrived reports whether the command exited, and all its output surely fits into
// the stream's window. The host then has it, also after the session.
func (c *command) arrived() bool {
	size := 0
	for _, line := range c.lines {
		size += len(line) + 2 // the rest of the frame's header
	}

	return c.output && size < 48<<10 && slices.Contains(c.lines, "exit")
}

func (c *command) late() bool { return !c.limit.IsZero() && !time.Now().Before(c.limit) }

func (c *command) end(why error) { c.over = cmp.Or(c.over, why.Error()) }

func (c *command) close() {
	_ = c.exec.Close()
	c.end(guestconn.ErrExecClosed)
}

func (c *command) read() {
	if c.reading != nil {
		return
	}

	result := make(chan string, 1)
	c.reading = result

	go func() {
		frame, err := c.exec.ReadFrame()
		if err == nil {
			result <- strings.TrimPrefix(fmt.Sprint(int(frame.Channel), string(frame.Data), frame.Status.Type), "3")

			return
		}

		for _, known := range []error{io.EOF, guestconn.ErrExecClosed, guestconn.ErrNotOpened} {
			if errors.Is(err, known) {
				result <- known.Error()

				return
			}
		}

		result <- guestconn.ErrLost.Error() // or the end of the session, which can come first
	}()
}

// write writes input, or ends it if size is 0.
func (c *command) write(size int) {
	if c.writing != nil || strings.HasSuffix(c.tried, "\x00") {
		return
	}

	result := make(chan error, 1)
	c.writing = result

	if size == 0 {
		c.tried += "\x00"

		go func() { result <- c.exec.CloseWrite() }()

		return
	}

	text := strings.Repeat(string(rune('a'+len(c.tried)%26)), size)
	c.tried += text

	go func() {
		_, err := c.exec.Write([]byte(text))
		result <- err
	}()
}

func printed(size int) func(*player, *command) {
	return func(_ *player, cmd *command) {
		if cmd.finished {
			return
		}

		// Each frame differs from the ones beside it, also in its channel.
		channel := []shared.Channel{shared.Output, shared.ErrorOutput}[cmd.count%2]
		text := strings.Repeat(string(rune('a'+cmd.count%26)), size)

		var frame bytes.Buffer

		_ = shared.WriteFrame(&frame, shared.Frame{Channel: channel, Payload: []byte(text)})
		cmd.prints <- frame.Bytes()

		cmd.lines = append(cmd.lines, strconv.Itoa(int(channel))+text)
		cmd.count++
	}
}

func finish(line string, last []byte) func(*player, *command) {
	return func(_ *player, cmd *command) {
		if !cmd.finished {
			cmd.prints <- last
			cmd.prints <- nil

			cmd.lines = append(cmd.lines, line)
			cmd.finished = true
		}
	}
}

func reply(message string) func(*player, *command) {
	return func(p *player, cmd *command) {
		if cmd.replied {
			return
		}

		cmd.replied = true
		p.send(p.t, cmd.callID, message) // late, if the host gave up

		if !cmd.givenUp && <-cmd.done == nil {
			cmd.limit = time.Now().Add(time.Minute)
		}
	}
}

func giveUp(_ *player, cmd *command) {
	if !cmd.replied && !cmd.givenUp {
		cmd.givenUp = true
		cmd.cancel()
		<-cmd.done
	}
}

// open opens a stream. The host has to refuse it if body is nil.
func (p *player) open(path, tunnelID string, body io.Reader) io.Reader {
	want := http.StatusOK
	if body == nil {
		body, want = http.NoBody, http.StatusNotFound
	}

	stream := postExec(p.t, p.client, path, tunnelID, body)
	p.t.Cleanup(func() { _ = stream.Body.Close() })

	// Without a status, the session is over.
	if stream.StatusCode != 0 && stream.StatusCode != want {
		p.fail(leavesNone, "a stream of %s got %d, and not %d", path, stream.StatusCode, want)
	}

	return stream.Body
}

func (p *player) openOutput(cmd *command) {
	if cmd.output || cmd.over != "" || cmd.late() {
		p.open(cmd.path, cmd.exec.Tunnel.Id, nil)

		return
	}

	p.open(cmd.path, cmd.exec.Tunnel.Id, cmd.body)
	cmd.output = true
}

func (p *player) openInput(cmd *command) {
	if cmd.input || cmd.over != "" || cmd.late() {
		p.open(cmd.path, cmd.exec.Tunnel.InputId, nil)

		return
	}

	stream := p.open(cmd.path, cmd.exec.Tunnel.InputId, http.NoBody)
	cmd.input = true

	go func() {
		for {
			frame, err := shared.ReadInput(stream)
			if err != nil {
				return
			}

			cmd.received += string(frame.Payload)
		}
	}()
}

// stalled closes a command while its guest reads nothing at all, and a writer
// waits for that. Steps on their own almost never meet like this.
func stalled(p *player, cmd *command) {
	p.openInput(cmd)

	if !p.settled("open input") {
		return
	}

	gate := make(chan struct{})
	p.gate.Store(&gate)
	cmd.write(1 << 20)
	synctest.Wait()
	cmd.close()
	synctest.Wait()

	if cmd.writing != nil && len(cmd.writing) == 0 {
		p.fail(leavesNone, "a writer of %s still waits after Close", cmd.path)
	}

	p.gate.Store(nil)
	close(gate)
}

func wait(pause time.Duration) func(*player, *command) {
	return func(*player, *command) { time.Sleep(pause) }
}

// container starts a container that exits, that the guest refuses, or, without a
// message, that the host gives up before the guest refuses it.
func container(message string) func(*player, *command) {
	return func(p *player, _ *command) {
		ctx, cancel := context.WithCancel(p.t.Context())
		defer cancel()

		done := p.call(ctx, "container.start", started)
		callID := p.receive(p.t)

		if message == "" {
			cancel()
			synctest.Wait()
		}

		p.send(p.t, callID, cmp.Or(message, refused))

		if message == exited {
			<-p.exited
			cancel()
		}

		<-done
	}
}
