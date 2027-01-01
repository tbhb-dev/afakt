// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestclient

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	// ErrConnection reports a call cut off by the connection without a more specific cause.
	ErrConnection = errors.New("guest connection")
	// ErrViolation reports a guest that broke a limit on size or sent what doesn't fit the API. The session ends.
	ErrViolation = errors.New("the guest broke the protocol")
	// ErrSlow reports a guest that took too long. Only the call fails, because an honest guest can be slow.
	ErrSlow = errors.New("the guest took too long")
	// ErrBusy reports more open requests than a session takes.
	ErrBusy = errors.New("too many requests are open to the guest")
	// ErrSessionEnded reports a session that was closed, or ended over a violation.
	ErrSessionEnded = errors.New("guest session ended")
	// ErrOutputLost is a stream of output that ended without an exit. Nobody knows the exit code from it.
	ErrOutputLost = errors.New("the guest gave up the task's output")
	// ErrPatch is a patch that broke off, or whose size or digest isn't what the guest said.
	ErrPatch = errors.New("the patch is not whole")
	// ErrPatchTooLarge is a patch over its limit. Only the call fails, because an honest guest can have that much.
	ErrPatchTooLarge = errors.New("the patch is over its limit")
	// ErrHandshake is a TLS handshake with the guest that didn't complete, so no session started on the connection.
	ErrHandshake = errors.New("the handshake with the guest didn't complete")
)

// GuestError is the guest's answer to a call that it refused. Reason and Message are the guest's words, which are
// claims, cut short. Error marks them as the guest's and quotes them.
type GuestError struct {
	Status  int
	Reason  string
	Message string
}

func (e *GuestError) Error() string {
	return fmt.Sprintf(
		"the guest refused the call with status %d, the guest's reason %s and the guest's words %s",
		e.Status, quote(e.Reason), quote(e.Message),
	)
}

// quote cuts the guest's text short and quotes it, so that nothing in it can break a line or pass for the host's own.
// It cuts before it quotes, so that no escape is cut in half.
func quote(text string) string {
	text = text[:min(len(text), maxText)]

	for len(strconv.QuoteToGraphic(text)) > maxText {
		text = text[:len(text)-1]
	}

	return strconv.QuoteToGraphic(strings.ToValidUTF8(text, ""))
}

// violation is an error of kind ErrViolation, with a cause whose text may come from the guest.
func violation(cause error) error {
	return fmt.Errorf("%w: the guest's data: %s", ErrViolation, quote(cause.Error()))
}

// quoted is an error of the connection, whose text may come from the guest, with the chain dropped so that no caller
// can print it whole. It keeps the errors that a caller acts on.
func quoted(err error) error {
	text := quote(err.Error())

	for _, known := range []error{
		ErrViolation, ErrSlow, ErrBusy, ErrSessionEnded, ErrOutputLost, ErrPatch,
		context.Canceled, context.DeadlineExceeded,
	} {
		if errors.Is(err, known) {
			return fmt.Errorf("%w: the connection says %s", known, text)
		}
	}

	return fmt.Errorf("%w: %s", ErrConnection, text)
}
