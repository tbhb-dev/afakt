// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
)

// tunnelEntry is a stream that the guest may still open.
type tunnelEntry struct {
	path  string
	input bool // the stream of the command's input
	exec  *Exec
	// transfer is there instead of exec for the one stream of a transfer.
	transfer *transfer
	limit    *time.Timer // ends the time to open it, once the guest has answered
	until    time.Time   // when limit is due, because it can fire late
}

// execRegistry has the streams that the guest may still open, by their IDs, and
// no others. So it doesn't grow with each command.
type execRegistry struct {
	mu      sync.Mutex
	tunnels map[string]*tunnelEntry
}

// open is take for the guest, which can't open a stream anymore once its time is
// over. Such a stream stays for its timer, which tells the host's side.
func (r *execRegistry) open(tunnelID, path string) *tunnelEntry {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry, ok := r.tunnels[tunnelID]
	if ok && entry.limit != nil && !time.Now().Before(entry.until) {
		return nil
	}

	return r.remove(tunnelID, path)
}

// expectTransfer lets the guest open one stream for incoming, and returns its ID.
func (r *execRegistry) expectTransfer(incoming *transfer) string {
	tunnelID, entry := newID("t"), new(tunnelEntry) // The call has the only time limit.
	entry.path, entry.transfer = transferPrefix+tunnelID, incoming

	r.mu.Lock()
	defer r.mu.Unlock()

	r.tunnels[tunnelID] = entry

	return tunnelID
}

// take removes the stream with this ID and path, which the guest can't open from
// then on. It returns nil if there's no such stream.
func (r *execRegistry) take(tunnelID, path string) *tunnelEntry {
	r.mu.Lock()
	defer r.mu.Unlock()

	entry := r.remove(tunnelID, path)
	if entry != nil {
		entry.exec.release()
	}

	return entry
}

// remove is take for a caller that holds mu.
func (r *execRegistry) remove(tunnelID, path string) *tunnelEntry {
	entry, ok := r.tunnels[tunnelID]
	if !ok || entry.path != path {
		return nil
	}

	if entry.limit != nil {
		entry.limit.Stop()
	}

	delete(r.tunnels, tunnelID)

	return entry
}

// awaitStreams starts the time that the guest has to open each stream in the
// params of a call that it answered, unless that stream is open already.
func (c *Control) awaitStreams(params any) {
	var tunnel *guestv1.ExecTunnel

	switch params := params.(type) {
	case guestv1.ExecParams:
		tunnel = params.Tunnel
	case guestv1.ContainerStartParams:
		tunnel = params.Tunnel
	case guestv1.WorkspaceCheckoutParams:
		tunnel = &params.Tunnel
	case guestv1.AttachParams:
		tunnel = &params.Tunnel
	}

	if tunnel == nil {
		return
	}

	c.execs.mu.Lock()
	defer c.execs.mu.Unlock()

	for _, id := range []string{tunnel.Id, tunnel.InputId} {
		if entry, ok := c.execs.tunnels[id]; ok {
			entry.until = time.Now().Add(openTimeout)
			entry.limit = time.AfterFunc(openTimeout, func() { entry.exec.expire(id) })
		}
	}
}
