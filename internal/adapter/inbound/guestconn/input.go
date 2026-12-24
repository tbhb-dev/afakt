// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// The reasons why a command takes no more input, beside those of ReadFrame and
// ErrLost.
var (
	// ErrExited is input for a command that has ended.
	ErrExited = errors.New("command has ended")
	// ErrInputClosed is input after Exec.CloseWrite.
	ErrInputClosed = errors.New("command input is closed")
)

type inputFrame struct {
	frame shared.Frame
	sent  chan error // gets the result of the write to the guest
}

// Write sends data as the command's input. It waits for a command that reads
// slowly, without a time limit, until Close, the command's end, or the loss of
// the input stream or the session. After an error, nobody knows how much of
// data arrived. The end of a command is only known while ReadFrame is called.
func (e *Exec) Write(data []byte) (int, error) {
	e.writing.Lock()
	defer e.writing.Unlock()

	if e.inputClosed {
		return 0, ErrInputClosed
	}

	written := 0

	for written < len(data) {
		chunk := data[written:min(len(data), written+shared.MaxPayload)]

		err := e.sendInput(shared.Input, chunk)
		if err != nil {
			return written, err
		}

		written += len(chunk)
	}

	return written, nil
}

// CloseWrite tells the guest that the input has ended, after all that Write
// sent. Nothing else says so: not Close, and not a lost stream or session.
func (e *Exec) CloseWrite() error {
	e.writing.Lock()
	defer e.writing.Unlock()

	if e.inputClosed {
		return ErrInputClosed
	}

	e.inputClosed = true

	return e.sendInput(shared.EndOfInput, []byte{byte(shared.Input)})
}

// Resize sends the new size of the command's terminal. It can go between the
// parts of a Write, but waits as long as that one does.
func (e *Exec) Resize(size guestv1.TtySize) error {
	body, err := json.Marshal(size)
	if err != nil {
		return fmt.Errorf("window size: %w", err)
	}

	return e.sendInput(shared.WindowSize, body)
}

func (e *Exec) sendInput(channel shared.Channel, payload []byte) error {
	// A copy, because this can return while the frame is still being written.
	next := inputFrame{
		shared.Frame{Channel: channel, Payload: bytes.Clone(payload)}, make(chan error, 1),
	}

	select {
	case <-e.inputDone: // first, so that nothing is sent once the input has ended
		return e.inputError()
	default:
	}

	select {
	case e.input <- next:
		// A guest that reads nothing at all holds up the write past the stream's
		// reset, so the end of the input counts without it.
		select {
		case err := <-next.sent:
			return err
		case <-e.inputDone:
		}
	case <-e.inputDone:
	case <-e.session:
	}

	return e.inputError()
}

// endInput ends the input. The first reason stays.
func (e *Exec) endInput(why error) {
	e.inputEnd.Do(func() {
		e.inputWhy = why
		close(e.inputDone)
	})
}

func (e *Exec) endInputAtExit(exited bool) {
	if exited {
		e.endInput(ErrExited)
	}
}

// inputError is why the input ended. Call it only after it has, or after the
// session has.
func (e *Exec) inputError() error {
	select {
	case <-e.session:
		return ErrSessionEnded
	default:
		return e.inputWhy
	}
}

// inputStream writes what Write, CloseWrite and Resize send to the guest's
// stream for a command's input. It sets no time limit on a write, so a command
// that doesn't read holds up only this stream. Once the input has ended for the
// host, it resets the stream, which never means the end of input.
func inputStream(writer http.ResponseWriter, request *http.Request, exec *Exec) {
	defer exec.endInput(ErrLost)

	writer.WriteHeader(http.StatusOK)

	response := http.NewResponseController(writer)
	if response.Flush() != nil {
		return
	}

	var watch sync.WaitGroup

	returned := make(chan struct{})

	watch.Go(func() {
		select {
		case <-exec.inputDone:
			deadline(writer, time.Now()) // resets the stream, also during a write
		case <-returned:
		}
	})

	defer func() {
		close(returned)
		watch.Wait() // the writer is invalid once this function returns
	}()

	for {
		select {
		case next := <-exec.input:
			err := shared.WriteFrame(writer, next.frame)
			if err == nil {
				err = response.Flush()
			}

			if err != nil {
				exec.endInput(ErrLost)

				next.sent <- exec.inputError()

				return
			}

			next.sent <- nil
		case <-request.Context().Done(): // the guest or the session is gone
			return
		}
	}
}
