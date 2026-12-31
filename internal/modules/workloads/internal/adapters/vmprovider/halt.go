// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

// stopFunc accepts a stop on conn, if there is one, and stops the guest. kill
// skips the guest's sync. Otherwise it writes the result of the sync to conn
// before it returns.
type stopFunc func(kill bool, conn net.Conn)

// halt is the supervisor's stop state. A kill overrides a shutdown in progress.
type halt struct {
	stopped, forced context.Context //nolint:containedctx // Signals one process's stop.
	stop, force     context.CancelFunc
	settled         chan struct{}
	saved           bool
	replies         sync.WaitGroup
	joining         sync.Mutex // Orders each new reply before or after settled.
	// main ends the main process of a workload from the server, beginning with a
	// signal. It's nil until that process can get one, and mainSet closes then.
	main    atomic.Pointer[func(signal string)]
	mainSet chan struct{}
	// graceOver closes at endGrace, once the shortest grace of the stops so far
	// is over.
	graceOver <-chan struct{}
	endGrace  context.CancelFunc
	asked     atomic.Bool // A stop from the server has begun.
}

func newHalt() *halt {
	state := new(halt)
	state.settled, state.mainSet = make(chan struct{}), make(chan struct{})
	grace, endGrace := context.WithCancel(context.Background())
	state.graceOver, state.endGrace = grace.Done(), endGrace
	state.stopped, state.stop = context.WithCancel(context.Background())
	state.forced, state.force = context.WithCancel(context.Background())

	return state
}

// request accepts before it stops, because stopping can end this process. A
// shutdown that comes after the end isn't accepted: nothing waits for its reply.
func (h *halt) request(kill bool, conn net.Conn) {
	if kill {
		if conn != nil {
			_, _ = conn.Write([]byte{'K'})
		}

		h.force()
		h.stop()

		return
	}

	if !h.join() {
		return
	}
	defer h.replies.Done()

	_, _ = conn.Write([]byte{'S'})

	h.stop()
	<-h.settled

	result := byte('u')
	if h.saved {
		result = savedResult
	}

	// A client that doesn't read can't hold up the end.
	_ = conn.SetWriteDeadline(time.Now().Add(answerLimit))
	_, _ = conn.Write([]byte{result})
}

// join makes settle wait for one more reply. It reports whether it still can.
func (h *halt) join() bool {
	h.joining.Lock()
	defer h.joining.Unlock()

	select {
	case <-h.settled:
		return false
	default:
		h.replies.Add(1)

		return true
	}
}

// settle records whether the guest saved its disks and sends the replies.
func (h *halt) settle(saved bool) {
	h.joining.Lock()
	h.saved = saved
	close(h.settled)
	h.joining.Unlock()

	h.replies.Wait()
}
