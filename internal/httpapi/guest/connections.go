// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"

	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// Connections reports each connection that a program makes, one on each line, for as long as the host keeps the call
// open. A report that can't be sent closes its connection, because nobody else hears of it.
func (h *Handler) Connections(writer http.ResponseWriter, request *http.Request) {
	if begin(writer, "application/x-ndjson") != nil {
		return
	}

	for {
		next, err := h.guest.NextConnection(request.Context())
		if err != nil {
			return
		}

		line, err := json.Marshal(
			guestclient.Connection{Id: next.ID, Name: next.Name, Port: int(next.Port)},
		)
		if err == nil {
			_, err = writer.Write(append(line, '\n'))
		}

		if err == nil {
			err = http.NewResponseController(writer).Flush()
		}

		if err != nil {
			h.guest.CloseConnection(next.ID)

			return
		}
	}
}

// link finds a connection, and closes it if the host gives up its call before the returned function runs.
func (h *Handler) link(
	writer http.ResponseWriter, request *http.Request, connectionID string,
) (workloads.GuestLink, func() bool, bool) {
	link, err := h.guest.Connection(request.Context(), connectionID)
	if err != nil {
		fail(writer, err)

		var none workloads.GuestLink

		return none, nil, false
	}

	stop := context.AfterFunc(request.Context(), func() { h.guest.CloseConnection(connectionID) })

	return link, stop, true
}

// ConnectionOutput sends what a program sends, until it ends its sending side. A connection that breaks resets the
// call, so that the host doesn't take what it has for whole.
func (h *Handler) ConnectionOutput(
	writer http.ResponseWriter, request *http.Request, connectionID guestclient.ConnectionId,
) {
	link, stop, found := h.link(writer, request, connectionID)
	if !found {
		return
	}

	defer stop()

	err := begin(writer, "application/octet-stream")
	if err == nil {
		err = relayOutput(writer, link.Sent)
	}

	if err != nil {
		h.guest.CloseConnection(connectionID)
		panic(http.ErrAbortHandler)
	}
}

// relayOutput sends each piece of the program's bytes on its way at once.
func relayOutput(writer http.ResponseWriter, sent io.Reader) error {
	data := make([]byte, maxPiece)
	controller := http.NewResponseController(writer)

	for {
		count, err := sent.Read(data)
		if count > 0 {
			_, failed := writer.Write(data[:count])
			if failed == nil {
				failed = controller.Flush()
			}

			if failed != nil {
				return fmt.Errorf("send the program's bytes: %w", failed)
			}
		}

		// A wrapped io.EOF isn't the end of what the program sends.
		if errors.Is(err, io.EOF) && errors.Unwrap(err) == nil {
			return nil
		}

		if err != nil {
			return fmt.Errorf("read the program's bytes: %w", err)
		}
	}
}

// ConnectionInput passes the body to the program, and ends what it receives at the end of the body. A body that's cut
// off breaks the connection, and a connection that breaks resets the call.
func (h *Handler) ConnectionInput(
	writer http.ResponseWriter, request *http.Request, connectionID guestclient.ConnectionId,
) {
	link, stop, found := h.link(writer, request, connectionID)
	if !found {
		return
	}

	defer stop()

	reply := new(stream)
	reply.writer = writer

	defer reply.end()

	ctx, cancel := context.WithCancel(request.Context())
	defer cancel()

	err := begin(writer, "application/octet-stream")
	if err == nil {
		// A program that goes away must end a read of a host that has nothing to send.
		go func() {
			select {
			case <-link.Done:
				reply.interruptRead()
			case <-ctx.Done():
			}
		}()

		_, err = io.CopyBuffer(
			link.Received,
			struct{ io.Reader }{request.Body},
			make([]byte, maxPiece),
		)
	}

	if err == nil {
		err = link.Received.Close()
	}

	if err != nil {
		h.guest.CloseConnection(connectionID)
		panic(http.ErrAbortHandler)
	}
}

// CloseConnection refuses or ends a program's connection.
func (h *Handler) CloseConnection(
	writer http.ResponseWriter, _ *http.Request, connectionID guestclient.ConnectionId,
) {
	h.guest.CloseConnection(connectionID)
	writer.WriteHeader(http.StatusNoContent)
}
