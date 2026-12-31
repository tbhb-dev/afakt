// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guest

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"sync"
)

var errQuerySize = errors.New("a query is over the 65535 bytes of a DNS message")

// Lookups carries the name lookups of the guest's programs. The answer has the queries, and the request's body the
// host's answers, each as DNS over TCP frames a message: two bytes of its length, and then the message. It lasts for
// as long as the host keeps both open.
func (h *Handler) Lookups(writer http.ResponseWriter, request *http.Request) {
	if begin(writer, "application/octet-stream") != nil {
		return
	}

	reply := new(stream)
	reply.writer = writer

	ctx, cancel := context.WithCancel(request.Context())

	var reading sync.WaitGroup

	// The read of the body ends before the handler does, which net/http requires.
	defer func() {
		cancel()
		reply.interruptRead()
		reading.Wait()
		reply.end()
	}()

	reading.Go(func() {
		defer cancel() // Without answers, no query goes out anymore.

		h.answers(request.Body)
	})

	for {
		query, err := h.guest.NextLookup(ctx)
		if err != nil {
			return
		}

		err = sendFrame(writer, query)
		if err != nil {
			return
		}
	}
}

// answers passes on each answer of the host, until its body ends or breaks.
func (h *Handler) answers(body io.Reader) {
	for {
		var head [2]byte

		_, err := io.ReadFull(body, head[:])
		if err != nil {
			return
		}

		answer := make([]byte, binary.BigEndian.Uint16(head[:]))

		_, err = io.ReadFull(body, answer)
		if err != nil {
			return
		}

		h.guest.AnswerLookup(answer)
	}
}

// sendFrame writes one message after its length, and sends it on its way.
func sendFrame(writer http.ResponseWriter, message []byte) error {
	if len(message) > math.MaxUint16 {
		return errQuerySize
	}

	size := uint16(len(message)) //nolint:gosec // Checked above.
	framed := binary.BigEndian.AppendUint16(nil, size)

	_, err := writer.Write(append(framed, message...))
	if err == nil {
		err = http.NewResponseController(writer).Flush()
	}

	if err != nil {
		return fmt.Errorf("send a query: %w", err)
	}

	return nil
}
