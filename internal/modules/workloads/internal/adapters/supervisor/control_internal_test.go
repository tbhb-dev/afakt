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
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	api "go.tbhb.dev/afakt/sdk/go/workloadproxy"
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

	for kind, code := range map[api.RefusalKind]guestv1.ErrorCode{
		api.RefusalKindInvalid:            guestv1.ErrorCodeInvalidParams,
		api.RefusalKindNotFound:           guestv1.ErrorCodeNotFound,
		api.RefusalKindAlreadyExists:      guestv1.ErrorCodeAlreadyExists,
		api.RefusalKindFailedPrecondition: guestv1.ErrorCodeFailedPrecondition,
		api.RefusalKindResourceExhausted:  guestv1.ErrorCodeResourceExhausted,
		api.RefusalKindDeadlineExceeded:   guestv1.ErrorCodeDeadlineExceeded,
		api.RefusalKindUnavailable:        guestv1.ErrorCodeUnavailable,
		api.RefusalKindCanceled:           guestv1.ErrorCodeCancelled,
		api.RefusalKindInternal:           guestv1.ErrorCodeInternal,
	} {
		t.Run(string(kind), func(t *testing.T) {
			t.Parallel()

			const reason = "test_refusal"

			message := errGuestRefusal.Error()

			requireControlError(t, refusal(api.Refusal{
				Kind: kind, Reason: reason, Message: message,
			}), code, reason, message)
		})
	}
}
