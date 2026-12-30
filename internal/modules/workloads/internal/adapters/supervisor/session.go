// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guestclient"
	"go.tbhb.dev/afakt/internal/modules/workloads"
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
	cutOutput  context.CancelFunc // ends the drain of a stream that doesn't end
	err        error              // published by closing ended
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
	<-s.outputDone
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

const (
	stdoutFile = "stdout"
	stderrFile = "stderr"
	keptOutput = 64 << 20
	outputMode = 0o600
	// drainLimit is how long output may still arrive after the command's exit.
	drainLimit = 5 * time.Second
)

type outputFile struct {
	file *os.File
	left int64
	cut  bool // output past the limit was dropped
	bad  bool // a write failed
}

func (o *outputFile) write(data []byte) error {
	if o.bad || len(data) == 0 {
		return nil
	}

	if int64(len(data)) > o.left {
		data, o.cut = data[:o.left], true
	}

	count, err := o.file.Write(data)
	o.left -= int64(count)

	if err != nil {
		o.bad = true

		return err
	}

	return nil
}

func openOutputFiles(dir string) (*os.Root, *outputFile, *outputFile, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, nil, err
	}

	stdout, err := root.OpenFile(stdoutFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, outputMode)
	if err != nil {
		_ = root.Close()

		return nil, nil, nil, err
	}

	stderr, err := root.OpenFile(stderrFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, outputMode)
	if err != nil {
		_ = stdout.Close()
		_ = root.Close()

		return nil, nil, nil, err
	}

	return root, &outputFile{
		file: stdout,
		left: keptOutput,
		cut:  false,
		bad:  false,
	}, &outputFile{
		file: stderr,
		left: keptOutput,
		cut:  false,
		bad:  false,
	}, nil
}

func (s *session) drainOutput(ctx context.Context, taskID, dir string, log io.Writer) {
	defer close(s.outputDone)

	root, stdout, stderr, err := openOutputFiles(dir)
	if err != nil {
		logLine(log, "open output files:", err)

		return
	}

	defer func() {
		_ = stdout.file.Close()
		_ = stderr.file.Close()
		_ = root.Close()
	}()

	stream, err := s.guest.Output(ctx, taskID, 0)
	if err != nil {
		if ctx.Err() == nil {
			logLine(log, "open main output:", err)
		}

		return
	}

	defer func() { _ = stream.Close() }()

	missed, writeErr := keepOutput(ctx, stream, stdout, stderr, log)
	if writeErr != nil {
		logLine(log, "write main output:", writeErr)
	}

	// One line each, however much the guest sends.
	if missed {
		logLine(log, "main output is incomplete: the guest dropped some of it")
	}

	if stdout.cut || stderr.cut {
		const mebibyte = 1 << 20

		logLine(log, "main output is incomplete: cut at", keptOutput/mebibyte, "MiB")
	}
}

// keepOutput writes the stream's events into the two files, until the command's
// exit or the stream's end. It says whether the guest dropped some of the output.
func keepOutput(
	ctx context.Context,
	stream *guestclient.Output,
	stdout, stderr *outputFile,
	log io.Writer,
) (bool, error) {
	var (
		writeErr error
		missed   bool
	)

	for {
		event, err := stream.Next()
		if errors.Is(err, io.EOF) {
			return missed, writeErr
		}

		if err != nil {
			if ctx.Err() == nil {
				logLine(log, "read main output:", err)
			}

			return missed, writeErr
		}

		switch event.Type {
		case guestclient.TaskEventTypeStdout:
			writeErr = errors.Join(writeErr, stdout.write(event.Data))
		case guestclient.TaskEventTypeStderr:
			writeErr = errors.Join(writeErr, stderr.write(event.Data))
		case guestclient.TaskEventTypeExit:
			return missed, writeErr
		case guestclient.TaskEventTypeTruncated:
			missed = true
		}
	}
}

func logLine(log io.Writer, line ...any) {
	if log != nil {
		_, _ = fmt.Fprintln(log, line...)
	}
}

// finishOutput waits for the rest of the command's output, which the VM's stop
// after its exit would lose. It gives up a stream that doesn't end within limit.
func (s *session) finishOutput(limit time.Duration, log io.Writer) {
	select {
	case <-s.outputDone:
		return
	case <-time.After(limit):
	}

	s.cutOutput()
	<-s.outputDone
	logLine(log, "main output is incomplete: it didn't end within", limit, "of the exit")
}

// awaitExit reports the exit only after its output, and ends with the proxy.
func (s *session) awaitExit(
	ctx context.Context, exited func(int), limit time.Duration, log io.Writer,
) {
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
		s.finishOutput(limit, log)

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
	if guest, ok := errors.AsType[*workloads.GuestError](err); ok {
		return &control.GuestError{
			Code: workloadErrorCode(guest.Kind), Message: guest.Error(),
			Data: guestv1.ErrorData{Reason: guest.Reason},
		}
	}

	if guest, ok := errors.AsType[*guestclient.GuestError](err); ok {
		return &control.GuestError{
			Code: controlCode(guest.Status), Message: guest.Message,
			Data: guestv1.ErrorData{Reason: guest.Reason},
		}
	}

	switch {
	case errors.Is(err, guestclient.ErrBusy):
		return control.ErrCallNotSent
	case errors.Is(err, guestclient.ErrOutputLost):
		return control.ErrOutputLost
	case errors.Is(err, guestclient.ErrSessionEnded), errors.Is(err, guestclient.ErrViolation):
		return control.ErrSessionEnded
	case errors.Is(err, guestclient.ErrConnection):
		return control.ErrGuestLost
	case errors.Is(err, guestclient.ErrSlow):
		return context.DeadlineExceeded
	default:
		return err
	}
}

func workloadErrorCode(kind workloads.GuestErrorKind) guestv1.ErrorCode {
	code, known := map[workloads.GuestErrorKind]guestv1.ErrorCode{
		workloads.GuestInternal:           guestv1.ErrorCodeInternal,
		workloads.GuestInvalid:            guestv1.ErrorCodeInvalidParams,
		workloads.GuestNotFound:           guestv1.ErrorCodeNotFound,
		workloads.GuestAlreadyExists:      guestv1.ErrorCodeAlreadyExists,
		workloads.GuestFailedPrecondition: guestv1.ErrorCodeFailedPrecondition,
		workloads.GuestResourceExhausted:  guestv1.ErrorCodeResourceExhausted,
		workloads.GuestDeadlineExceeded:   guestv1.ErrorCodeDeadlineExceeded,
		workloads.GuestUnavailable:        guestv1.ErrorCodeUnavailable,
		workloads.GuestCanceled:           guestv1.ErrorCodeCancelled,
	}[kind]
	if !known {
		return guestv1.ErrorCodeInternal
	}

	return code
}

func controlCode(status int) guestv1.ErrorCode {
	// The guest uses HTTP 499 for calls canceled by the host.
	const statusCanceled = 499

	switch status {
	case http.StatusBadRequest:
		return guestv1.ErrorCodeInvalidParams
	case http.StatusNotFound:
		return guestv1.ErrorCodeNotFound
	case http.StatusConflict:
		return guestv1.ErrorCodeAlreadyExists
	case http.StatusPreconditionFailed:
		return guestv1.ErrorCodeFailedPrecondition
	case http.StatusTooManyRequests:
		return guestv1.ErrorCodeResourceExhausted
	case http.StatusGatewayTimeout:
		return guestv1.ErrorCodeDeadlineExceeded
	case http.StatusBadGateway, http.StatusServiceUnavailable:
		return guestv1.ErrorCodeUnavailable
	case statusCanceled:
		return guestv1.ErrorCodeCancelled
	default:
		return guestv1.ErrorCodeInternal
	}
}
