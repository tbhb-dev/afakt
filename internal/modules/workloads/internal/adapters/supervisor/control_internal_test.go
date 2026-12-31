// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/controlwire"
)

var errGuestRefusal = errors.New("the guest refused the call")

type refusedHealth struct {
	session

	cause error
}

func (b *refusedHealth) Health(
	context.Context,
	guestv1.HealthParams,
) (guestv1.HealthResult, error) {
	return guestv1.HealthResult{}, controlError(fmt.Errorf("check the guest: %w", b.cause))
}

func controlClient(t *testing.T, backend control.Backend) (context.Context, net.Conn) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), testLimit)

	router, err := control.NewRouter(backend, slog.New(slog.DiscardHandler))
	if err != nil {
		cancel()
		t.Fatal(err)
	}

	client, server := net.Pipe()
	done := make(chan struct{})

	go func() {
		defer close(done)

		router.Serve(ctx, server)
	}()

	t.Cleanup(func() {
		cancel()

		_ = client.Close()

		<-done
	})

	return ctx, client
}

func requireControlError(
	t *testing.T, cause error, code guestv1.ErrorCode, reason, message string,
) {
	t.Helper()

	backend := new(refusedHealth)
	backend.cause = cause
	ctx, client := controlClient(t, backend)
	err := control.Call(ctx, client, "health", guestv1.HealthParams{UnderscoreMeta: nil}, nil)

	want := guestv1.Error{Code: code, Message: message, Data: guestv1.ErrorData{Reason: reason}}

	got, ok := errors.AsType[*control.Error](err)
	if !ok || guestv1.Error(*got) != want {
		t.Errorf("control caller got %v, want %v", err, (*control.Error)(&want))
	}
}

// Safety: the caller sees the same refusal whether it came from a local guest
// operation or over the guest's HTTP API.
func TestControlGuestRefusals(t *testing.T) {
	t.Parallel()

	for _, refusal := range []struct {
		kind   workloads.GuestErrorKind
		status int
		code   guestv1.ErrorCode
	}{
		{workloads.GuestInvalid, http.StatusBadRequest, guestv1.ErrorCodeInvalidParams},
		{workloads.GuestNotFound, http.StatusNotFound, guestv1.ErrorCodeNotFound},
		{workloads.GuestAlreadyExists, http.StatusConflict, guestv1.ErrorCodeAlreadyExists},
		{workloads.GuestFailedPrecondition, http.StatusPreconditionFailed, guestv1.ErrorCodeFailedPrecondition},
		{workloads.GuestResourceExhausted, http.StatusTooManyRequests, guestv1.ErrorCodeResourceExhausted},
		{workloads.GuestDeadlineExceeded, http.StatusGatewayTimeout, guestv1.ErrorCodeDeadlineExceeded},
		{workloads.GuestUnavailable, http.StatusServiceUnavailable, guestv1.ErrorCodeUnavailable},
		{workloads.GuestCanceled, 499, guestv1.ErrorCodeCancelled},
		{workloads.GuestInternal, http.StatusInternalServerError, guestv1.ErrorCodeInternal},
	} {
		t.Run(http.StatusText(refusal.status), func(t *testing.T) {
			t.Parallel()

			const reason = "test_refusal"

			message := errGuestRefusal.Error()

			requireControlError(t, &workloads.GuestError{
				Kind: refusal.kind, Reason: reason, Err: errGuestRefusal,
			}, refusal.code, reason, message)
			requireControlError(t, &guestclient.GuestError{
				Status: refusal.status, Reason: reason, Message: message,
			}, refusal.code, reason, message)
		})
	}
}

func TestControlGuestLinkFailures(t *testing.T) {
	t.Parallel()

	const (
		lost        = "guest connection lost"
		unavailable = "unavailable"
	)

	for _, failure := range []struct {
		cause   error
		code    guestv1.ErrorCode
		reason  string
		message string
	}{
		{guestclient.ErrBusy, guestv1.ErrorCodeUnavailable, "not_sent", "call not sent to the guest"},
		{guestclient.ErrSessionEnded, guestv1.ErrorCodeUnavailable, unavailable, lost},
		{guestclient.ErrViolation, guestv1.ErrorCodeUnavailable, unavailable, lost},
		{guestclient.ErrConnection, guestv1.ErrorCodeUnavailable, unavailable, lost},
		{guestclient.ErrSlow, guestv1.ErrorCodeDeadlineExceeded, "deadline_exceeded", "timeout"},
		{guestclient.ErrPatch, guestv1.ErrorCodeInternal, "internal", "internal error"},
		{io.ErrUnexpectedEOF, guestv1.ErrorCodeInternal, "internal", "internal error"},
		{
			&guestclient.GuestError{Status: http.StatusBadGateway, Reason: "session_ended", Message: "session lost"},
			guestv1.ErrorCodeUnavailable, "session_ended", "session lost",
		},
	} {
		t.Run(failure.cause.Error(), func(t *testing.T) {
			t.Parallel()

			requireControlError(t, failure.cause, failure.code, failure.reason, failure.message)
		})
	}
}

type lostOutputBackend struct{ session }

//nolint:ireturn // The control router accepts output through its tunnel interface.
func (*lostOutputBackend) Attach(
	context.Context, guestv1.AttachParams,
) (guestv1.AttachResult, control.Tunnel, error) {
	return guestv1.AttachResult{NextOffset: 0, Exited: false}, new(lostOutputTunnel), nil
}

type lostOutputTunnel struct{ sent bool }

func (tunnel *lostOutputTunnel) ReadFrame() (controlwire.Frame, error) {
	if tunnel.sent {
		return controlwire.Frame{}, controlError(
			fmt.Errorf("read guest output: %w", guestclient.ErrOutputLost),
		)
	}

	tunnel.sent = true

	return controlwire.Frame{Channel: controlwire.Output, Payload: []byte("partial output")}, nil
}

func (*lostOutputTunnel) WriteFrame(controlwire.Frame) error { return nil }
func (*lostOutputTunnel) Close() error                       { return nil }

// Safety: output that ends without an exit reports lost status to the caller.
func TestControlGuestOutputLost(t *testing.T) {
	t.Parallel()

	ctx, client := controlClient(t, new(lostOutputBackend))
	params := guestv1.AttachParams{
		UnderscoreMeta: nil,
		TaskId:         "main",
		TtySize:        nil,
		Tunnel:         *control.TunnelIDs(),
	}

	err := control.Call(ctx, client, "attach", params, nil)
	if err != nil {
		t.Fatal(err)
	}

	var output bytes.Buffer

	_, err = control.NewStream(client).Copy(&output, io.Discard)
	if !errors.Is(err, control.ErrStatusLost) || output.String() != "partial output" {
		t.Errorf(
			"control caller got %q and %v, want partial output with lost status",
			output.String(),
			err,
		)
	}
}
