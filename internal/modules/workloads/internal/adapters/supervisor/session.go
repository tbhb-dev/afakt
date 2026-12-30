// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
)

var (
	errExitCode = errors.New("the guest lost the container's exit code")
	errSave     = errors.New("the guest did not confirm the workspace save")
)

type session struct {
	guest      *guestclient.Session
	proxy      *proxyProcess
	container  string
	cancel     context.CancelFunc
	ended      chan struct{}
	outputDone chan struct{}
	err        error // published by closing ended
}

var _ vmprovider.Session = (*session)(nil)

func (s *session) Ended() <-chan struct{}          { return s.ended }
func (s *session) MainOutputDone() <-chan struct{} { return s.outputDone }

func (s *session) Err() error {
	select {
	case <-s.ended:
		return s.err
	default:
		return nil
	}
}

func (s *session) Close() {
	s.cancel()
	<-s.ended
}

// Watch waits for the boot to end. Session loss and the receipt deadline already
// end the workload, so this version needs no guest watchdog.
func (s *session) Watch(ctx context.Context, _ time.Duration, _ io.Writer) {
	select {
	case <-ctx.Done():
	case <-s.ended:
	}
}

//nolint:ireturn // Exec implements the tunnel contract for control backends.
func (*session) Exec(
	context.Context,
	guestv1.ExecParams,
) (guestv1.ExecResult, control.Tunnel, error) {
	return guestv1.ExecResult{}, nil, unavailable("exec")
}

//nolint:ireturn // Attach keeps the control backend signature for terminals.
func (*session) Attach(
	context.Context,
	guestv1.AttachParams,
) (guestv1.AttachResult, control.Tunnel, error) {
	return guestv1.AttachResult{}, nil, unavailable("attach")
}

func unavailable(method string) error {
	return &control.Error{
		Code:    guestv1.ErrorCodeMethodNotFound,
		Message: method + " is unavailable for this workload",
		Data:    guestv1.ErrorData{Reason: "method_not_allowed"},
	}
}

func (s *session) Signal(
	ctx context.Context,
	params guestv1.SignalParams,
) (guestv1.SignalResult, error) {
	var result guestv1.SignalResult

	if params.TaskId != nil || params.Container == nil || *params.Container != s.container {
		return result, &control.Error{
			Code:    guestv1.ErrorCodeInvalidParams,
			Message: "the signal must name the main container",
			Data:    guestv1.ErrorData{Reason: "invalid_params"},
		}
	}

	_, err := s.guest.SignalContainerWithResponse(ctx, s.container, guestclient.Signal{
		Signal: guestclient.SignalName(params.Signal),
	})

	return result, controlError(err)
}

func (s *session) Health(
	ctx context.Context,
	_ guestv1.HealthParams,
) (guestv1.HealthResult, error) {
	answer, err := s.guest.HealthWithResponse(ctx)
	if err != nil {
		return guestv1.HealthResult{}, controlError(err)
	}

	return guestv1.HealthResult{
		UptimeMs: answer.JSON200.UptimeMs, ContainerdReady: answer.JSON200.ContainerdReady,
	}, nil
}

func (s *session) Save(ctx context.Context) error {
	answer, err := s.guest.ShutdownWithResponse(ctx, guestclient.Shutdown{GraceMs: nil})
	if err != nil {
		return fmt.Errorf("the guest did not confirm the save: %w", err)
	}

	if answer.JSON200 == nil ||
		!slices.Contains(answer.JSON200.Saved, guestclient.SavedDiskWorkspace) {
		return errSave
	}

	return nil
}

func (s *session) awaitExit(ctx context.Context, exited func(int)) {
	defer close(s.ended)
	defer func() { _ = s.guest.Close() }()

	answer, err := s.guest.ContainerExitWithResponse(ctx, s.container)

	switch {
	case ctx.Err() != nil:
		s.err = context.Cause(ctx)
	case err != nil:
		s.err = fmt.Errorf("read the container's exit: %w", err)
	case answer.JSON200 == nil || answer.JSON200.Code == nil:
		s.err = errExitCode
	default:
		if exited != nil {
			exited(*answer.JSON200.Code)
		}

		// The provider stops the VM after recording the exit. Keep its
		// control session available during the workspace save.
		<-s.proxy.done

		return
	}

	s.cancel()
	<-s.proxy.done
}

func controlError(err error) error {
	if guest, ok := errors.AsType[*guestclient.GuestError](err); ok {
		return &control.GuestError{
			Code: controlCode(guest.Status), Message: guest.Message,
			Data: guestv1.ErrorData{Reason: guest.Reason},
		}
	}

	switch {
	case errors.Is(err, guestclient.ErrBusy):
		return control.ErrCallNotSent
	case errors.Is(err, guestclient.ErrSessionEnded):
		return control.ErrSessionEnded
	default:
		return err
	}
}

func controlCode(status int) guestv1.ErrorCode {
	switch status {
	case http.StatusBadRequest:
		return guestv1.ErrorCodeInvalidParams
	case http.StatusNotFound:
		return guestv1.ErrorCodeNotFound
	case http.StatusConflict:
		return guestv1.ErrorCodeFailedPrecondition
	case http.StatusTooManyRequests:
		return guestv1.ErrorCodeResourceExhausted
	case http.StatusGatewayTimeout:
		return guestv1.ErrorCodeDeadlineExceeded
	case http.StatusServiceUnavailable:
		return guestv1.ErrorCodeUnavailable
	default:
		return guestv1.ErrorCodeInternal
	}
}
