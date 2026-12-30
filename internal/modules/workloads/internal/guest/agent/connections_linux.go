// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"sync"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/capture"
)

// streamsOfEach is how many streams the host opens for a connection, one for each direction.
const streamsOfEach = 2

var (
	errRefused = errors.New("the host refused the connection")
	errBroken  = errors.New("the connection broke")
)

// connections are the programs' connections to the network. Each is two pipes between the program's side, which
// capture relays, and the host's side, which the guest's HTTP API streams.
type connections struct {
	mu       sync.Mutex // guards everything below and each connection's flags
	last     uint64
	open     map[string]*connection
	waiting  []*connection // not reported yet
	reported chan struct{} // holds one while waiting isn't empty
}

type connection struct {
	all  *connections
	what workloads.GuestConnection

	// The program writes toHost, and the host reads fromProgram. The host writes toProgram, and the program reads
	// fromHost. Closing the writing end of a pipe ends both of its sides.
	fromProgram, fromHost *io.PipeReader
	toHost, toProgram     *io.PipeWriter

	opened, done chan struct{}
	accept, end  sync.Once
	closed       bool // the program's side has closed
	handed       int  // the streams of the host that have it
}

func newConnections() *connections {
	made := new(connections)
	made.open, made.reported = map[string]*connection{}, make(chan struct{}, 1)

	return made
}

// NextConnection waits for a connection that no caller has had yet.
func (c *connections) NextConnection(ctx context.Context) (workloads.GuestConnection, error) {
	var none workloads.GuestConnection

	for {
		next, found := c.take()
		if found {
			return next, nil
		}

		select {
		case <-c.reported:
		case <-ctx.Done():
			return none, fmt.Errorf("wait for a connection: %w", context.Cause(ctx))
		}
	}
}

// Connection is the open one with this id. The first call accepts it.
func (c *connections) Connection(_ context.Context, id string) (workloads.GuestLink, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	found := c.open[id]
	if found == nil {
		var none workloads.GuestLink

		return none, failure(
			workloads.GuestNotFound,
			"no_such_connection",
			errRefused,
		)
	}

	found.accept.Do(func() { close(found.opened) })
	found.handed++
	found.forget()

	return workloads.GuestLink{
		Sent:     found.fromProgram,
		Received: found.toProgram,
		Done:     found.done,
	}, nil
}

// CloseConnection refuses or ends the one with this id, which the program sees as a reset.
func (c *connections) CloseConnection(id string) {
	c.mu.Lock()
	found := c.open[id]
	delete(c.open, id)

	if index := slices.Index(c.waiting, found); index >= 0 {
		c.waiting = slices.Delete(c.waiting, index, index+1)
	}

	c.mu.Unlock()

	if found != nil {
		found.breakOff()
	}
}

func (c *connections) add(name string, port uint16) *connection {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.last++

	made := new(connection)
	made.all, made.opened, made.done = c, make(chan struct{}), make(chan struct{})
	made.what = workloads.GuestConnection{
		ID:   "c" + strconv.FormatUint(c.last, 10),
		Name: name,
		Port: port,
	}
	made.fromProgram, made.toHost = io.Pipe()
	made.fromHost, made.toProgram = io.Pipe()

	c.open[made.what.ID] = made
	c.waiting = append(c.waiting, made)
	c.signal()

	return made
}

// signal says that a connection waits for its report. The caller holds mu.
func (c *connections) signal() {
	select {
	case c.reported <- struct{}{}:
	default:
	}
}

// take removes the oldest connection that waits for its report and is still open.
func (c *connections) take() (workloads.GuestConnection, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for len(c.waiting) > 0 {
		next := c.waiting[0]
		clear(c.waiting[:1])
		c.waiting = c.waiting[1:]

		if c.open[next.what.ID] != next {
			continue // It was given up.
		}

		if len(c.waiting) > 0 {
			c.signal()
		}

		return next.what, true
	}

	var none workloads.GuestConnection

	return none, false
}

// dialer is dial as capture takes it, with a plain nil for a connection that it doesn't return.
func (c *connections) dialer() capture.DialFunc {
	return func(ctx context.Context, name string, port uint16) (capture.Conn, error) {
		conn, err := c.dial(ctx, name, port)
		if err != nil {
			return nil, err
		}

		return conn, nil
	}
}

// dial reports a program's connection to the host, and waits until the host opens its streams, or refuses it, or ctx
// ends. The end of ctx gives the attempt up, but not a connection that it has returned.
func (c *connections) dial(ctx context.Context, name string, port uint16) (*program, error) {
	made := c.add(name, port)

	select {
	case <-made.opened:
		return &program{made.fromHost, made.toHost, made}, nil
	case <-made.done:
		return nil, errRefused
	case <-ctx.Done():
		c.CloseConnection(made.what.ID)

		return nil, fmt.Errorf("open the connection: %w", context.Cause(ctx))
	}
}

// breakOff ends both directions with an error, and unblocks what waits on them. A direction that had ended cleanly
// stays so for its reader.
func (c *connection) breakOff() {
	_ = c.toHost.CloseWithError(errBroken) // It has no effect after a clean end.
	_ = c.toProgram.CloseWithError(errBroken)
	c.end.Do(func() { close(c.done) })
}

// forget drops a connection whose program's side has closed, once the host has both streams of it. The caller holds
// mu.
func (c *connection) forget() {
	if c.closed && c.handed >= streamsOfEach && c.all.open[c.what.ID] == c {
		delete(c.all.open, c.what.ID)
	}
}

// program is a connection as capture sees it: it reads what the program receives, and writes what it sends.
type program struct {
	*io.PipeReader
	*io.PipeWriter

	c *connection
}

// CloseWrite ends what the program sends.
func (p *program) CloseWrite() error { return p.PipeWriter.Close() }

// Close ends the connection. What the program had ended before stays ended cleanly, and the rest breaks.
func (p *program) Close() error {
	_ = p.PipeWriter.CloseWithError(errBroken) // No effect after CloseWrite.
	_ = p.PipeReader.CloseWithError(errBroken)
	p.c.end.Do(func() { close(p.c.done) })

	p.c.all.mu.Lock()
	defer p.c.all.mu.Unlock()

	p.c.closed = true
	p.c.forget()

	return nil
}
