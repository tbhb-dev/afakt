// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"testing"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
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
	return guestv1.HealthResult{}, fmt.Errorf("check the guest: %w", b.cause)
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

// Safety: the caller sees the guest's refusal of an order, as the proxy passes it on.
func TestControlGuestRefusals(t *testing.T) {
	t.Parallel()

	for _, refusal := range []struct {
		kind workloads.GuestErrorKind
		code guestv1.ErrorCode
	}{
		{workloads.GuestInvalid, guestv1.ErrorCodeInvalidParams},
		{workloads.GuestNotFound, guestv1.ErrorCodeNotFound},
		{workloads.GuestAlreadyExists, guestv1.ErrorCodeAlreadyExists},
		{workloads.GuestFailedPrecondition, guestv1.ErrorCodeFailedPrecondition},
		{workloads.GuestResourceExhausted, guestv1.ErrorCodeResourceExhausted},
		{workloads.GuestDeadlineExceeded, guestv1.ErrorCodeDeadlineExceeded},
		{workloads.GuestUnavailable, guestv1.ErrorCodeUnavailable},
		{workloads.GuestCanceled, guestv1.ErrorCodeCancelled},
		{workloads.GuestInternal, guestv1.ErrorCodeInternal},
	} {
		t.Run(fmt.Sprint(refusal.kind), func(t *testing.T) {
			t.Parallel()

			const reason = "test_refusal"

			message := errGuestRefusal.Error()

			requireControlError(t, controlError(&workloads.GuestError{
				Kind: refusal.kind, Reason: reason, Err: errGuestRefusal,
			}), refusal.code, reason, message)
		})
	}
}
