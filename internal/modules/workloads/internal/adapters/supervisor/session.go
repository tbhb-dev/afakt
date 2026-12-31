// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/vmprovider"
)

var (
	errProxyEnded = errors.New("the workload proxy ended")
	errViolated   = errors.New("the guest broke the protocol of its connection")

	errExitCode = errors.New("the guest lost the container's exit code")
	errExit     = errors.New("read the container's exit")
	errSave     = errors.New("the guest did not confirm the workspace save")
)

type session struct {
	orders     *orders
	proxy      *proxyProcess
	container  string
	cancel     context.CancelFunc
	ended      chan struct{}
	outputDone chan struct{}
	err        error         // published by closing ended
	exited     chan struct{} // closes once the container has ended
	identity   *runningIdentity
	cause      func(reason string) error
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

// Close ends the workload proxy, which stays after the end of its guest's connection.
func (s *session) Close() {
	s.cancel()
	<-s.ended
	<-s.outputDone
	<-s.proxy.done

	if s.identity != nil {
		s.identity.wait()
	}

	s.orders.close()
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

	return result, s.orders.signal(ctx, string(params.Signal))
}

func (s *session) Health(
	ctx context.Context,
	_ guestv1.HealthParams,
) (guestv1.HealthResult, error) {
	health, err := s.orders.health(ctx)
	if err != nil {
		return guestv1.HealthResult{}, err
	}

	return guestv1.HealthResult{
		UptimeMs: int(health.Uptime.Milliseconds()), ContainerdReady: &health.ContainerdReady,
	}, nil
}

func (s *session) Save(ctx context.Context) error {
	saved, err := s.orders.save(ctx)
	if err != nil {
		return fmt.Errorf("the guest did not confirm the save: %w", err)
	}

	if !saved {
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
	// inputGrace is how long the end of a command may take to show, after a
	// write of its input has failed.
	inputGrace = 2 * time.Second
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

// mainOutput has the files of the main container's output.
type mainOutput struct {
	root           *os.Root
	stdout, stderr *outputFile
	writeErr       error
	missed         bool // the guest dropped some
}

func openOutput(dir string) (*mainOutput, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}

	stdout, err := root.OpenFile(stdoutFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, outputMode)
	if err != nil {
		_ = root.Close()

		return nil, err
	}

	stderr, err := root.OpenFile(stderrFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, outputMode)
	if err != nil {
		_ = stdout.Close()
		_ = root.Close()

		return nil, err
	}

	file := func(opened *os.File) *outputFile {
		return &outputFile{file: opened, left: keptOutput, cut: false, bad: false}
	}

	return &mainOutput{
		root: root, stdout: file(stdout), stderr: file(stderr), writeErr: nil, missed: false,
	}, nil
}

func (o *mainOutput) write(stream workloads.GuestStream, data []byte) {
	file := o.stdout
	if stream == workloads.GuestStderr {
		file = o.stderr
	}

	o.writeErr = errors.Join(o.writeErr, file.write(data))
}

// close closes the files, and logs how the output got incomplete: one line each, however much the guest sends.
func (o *mainOutput) close(log io.Writer) {
	const mebibyte = 1 << 20

	if o.writeErr != nil {
		logLine(log, "write main output:", o.writeErr)
	}

	if o.missed {
		logLine(log, "main output is incomplete: the guest dropped some of it")
	}

	if o.stdout.cut || o.stderr.cut {
		logLine(log, "main output is incomplete: cut at", keptOutput/mebibyte, "MiB")
	}

	_ = o.stdout.file.Close()
	_ = o.stderr.file.Close()
	_ = o.root.Close()
}

func logLine(log io.Writer, line ...any) {
	if log != nil {
		_, _ = fmt.Fprintln(log, line...)
	}
}

// feed has the workload proxy give the main process its whole standard input, and then the end of it. A process that
// can't get all of it never sees that end, and the boot ends, unless the command has ended without reading the rest.
func (s *session) feed(ctx context.Context, data []byte, log io.Writer) {
	err := s.orders.input(ctx, data)
	if err == nil {
		return
	}

	select {
	case <-s.exited:
	case <-ctx.Done():
	case <-time.After(inputGrace):
		// The text can have the guest's words.
		logLine(log, "the main process didn't get its whole input:", strconv.Quote(err.Error()))
		s.cancel()
	}
}

// follower is what the supervisor knows of the main container from the proxy's messages. Every name and limit of what
// it keeps is its own.
type follower struct {
	session *session
	exited  func(int)
	log     io.Writer
	limit   time.Duration // the wait for output after the exit

	output   *mainOutput // nil once closed, or if its files didn't open
	closed   bool
	code     *int
	reported bool
	drain    <-chan time.Time
}

// follow writes the main container's output into its files and reports its exit, until the guest's connection or the
// proxy ends. The exit is reported only after the output.
func (s *session) follow(
	ctx context.Context, received *inbox, dir string, state follower,
) {
	defer close(s.ended)

	output, err := openOutput(dir)
	state.output = output

	if err != nil {
		logLine(state.log, "open output files:", err)
		state.closeOutput()
	}

	s.err = state.run(ctx, received)
	if !state.closed && ctx.Err() == nil {
		logLine(state.log, "main output is incomplete: it broke off before its end")
	}

	state.closeOutput()
	// An exit that's known counts, however the proxy ended.
	state.report()

	// The provider stops the VM after recording the exit. Keep the proxy for the workspace save.
	if !state.reported || s.err != nil {
		s.cancel()
	}
}

// run takes each message until no more come, and returns why the session failed, or nil.
func (f *follower) run(ctx context.Context, received *inbox) error {
	var identityEnded <-chan struct{}
	if f.session.identity != nil {
		identityEnded = f.session.identity.ended()
	}

	for {
		select {
		case <-identityEnded:
			return f.identityOver()
		case said, open := <-received.messages:
			if !open {
				select {
				case <-identityEnded:
					return f.identityOver()
				default:
					return f.lost(ctx, received.err)
				}
			}

			if said.Kind == workloads.ProxyDisconnected {
				return f.disconnected(said.Problem)
			}

			err := f.take(said)
			if err != nil {
				return err
			}
		case err := <-f.session.orders.broken:
			select {
			case <-identityEnded:
				return f.identityOver()
			default:
				return err
			}
		case <-f.drain:
			f.closeOutput()
			logLine(
				f.log,
				"main output is incomplete: it didn't end within",
				f.limit,
				"of the exit",
			)
			f.report()
		case <-ctx.Done():
			return f.lost(ctx, nil)
		}
	}
}

// identityOver ends the proxy at once so its credentials are gone, records the reason
// where the worker looks for it, and returns the error that ends the VM without grace.
func (f *follower) identityOver() error {
	reason, err := f.session.identity.reason()
	f.session.proxy.kill()
	f.session.cancel()
	<-f.session.proxy.done

	recordEndCause(f.session.cause, reason, f.log)

	return err
}

func recordEndCause(record func(string) error, reason string, log io.Writer) {
	if record == nil {
		return
	}

	err := record(reason)
	if err != nil {
		logLine(log, "record the reason of the end:", err)
	}
}

// take acts on one message.
func (f *follower) take(said workloads.ProxyMessage) error {
	switch said.Kind {
	case workloads.ProxyOutput, workloads.ProxyOutputGap:
		f.keep(said)
	case workloads.ProxyOutputEnd:
		if said.Problem != "" && !f.closed {
			// The text can have the guest's words.
			logLine(f.log, "main output is incomplete:", strconv.Quote(said.Problem))
		}

		f.closeOutput()
		f.report()
	case workloads.ProxyExited:
		return f.end(said)
	case workloads.ProxySignedIn:
		return errUnknown // It came first, and comes once.
	case workloads.ProxyDisconnected: // It ends [follower.run].
	case workloads.ProxyConnect, workloads.ProxyRefused: // [inbox.read] keeps these back.
	default:
		return errUnknown
	}

	return nil
}

// keep writes a piece of output, or notes that some is missing, while the files are open.
func (f *follower) keep(said workloads.ProxyMessage) {
	switch {
	case f.closed:
	case said.Kind == workloads.ProxyOutputGap:
		f.output.missed = true
	default:
		f.output.write(said.Stream, said.Data)
	}
}

func (f *follower) end(said workloads.ProxyMessage) error {
	switch {
	case f.code != nil:
		return errUnknown // A container ends once.
	case said.Problem != "":
		return fmt.Errorf("%w: %q", errExit, said.Problem)
	case said.Code == nil:
		return errExitCode
	}

	f.code = said.Code
	close(f.session.exited)

	if f.closed {
		f.report()
	} else {
		f.drain = time.After(f.limit)
	}

	return nil
}

// disconnected is why the session failed once the guest's connection has ended, or nil after the exit.
func (f *follower) disconnected(problem string) error {
	switch {
	case f.code != nil:
		return nil
	case problem != "":
		return fmt.Errorf("%w: %q", errViolated, problem)
	default:
		return vmprovider.ErrDisconnected
	}
}

// lost is why the session failed once no message can come anymore.
func (f *follower) lost(ctx context.Context, why error) error {
	switch {
	case errors.Is(why, errProxy):
		return why
	case f.code != nil:
		return nil
	case ctx.Err() != nil:
		return fmt.Errorf("%w", context.Cause(ctx))
	default:
		return fmt.Errorf("%w: %w", errProxyEnded, why)
	}
}

func (f *follower) closeOutput() {
	if f.closed {
		return
	}

	f.closed, f.drain = true, nil

	if f.output != nil {
		f.output.close(f.log)
	}

	close(f.session.outputDone)
}

// report reports a known exit, once.
func (f *follower) report() {
	if f.code == nil || f.reported {
		return
	}

	f.reported, f.drain = true, nil

	if f.exited != nil {
		f.exited(*f.code)
	}
}

// controlError is a refused order as the control socket says it.
func controlError(guest *workloads.GuestError) error {
	return &control.GuestError{
		Code: workloadErrorCode(guest.Kind), Message: guest.Error(),
		Data: guestv1.ErrorData{Reason: guest.Reason},
	}
}

func workloadErrorCode(kind workloads.GuestErrorKind) guestv1.ErrorCode {
	switch kind {
	case workloads.GuestInvalid:
		return guestv1.ErrorCodeInvalidParams
	case workloads.GuestNotFound:
		return guestv1.ErrorCodeNotFound
	case workloads.GuestAlreadyExists:
		return guestv1.ErrorCodeAlreadyExists
	case workloads.GuestFailedPrecondition:
		return guestv1.ErrorCodeFailedPrecondition
	case workloads.GuestResourceExhausted:
		return guestv1.ErrorCodeResourceExhausted
	case workloads.GuestDeadlineExceeded:
		return guestv1.ErrorCodeDeadlineExceeded
	case workloads.GuestUnavailable:
		return guestv1.ErrorCodeUnavailable
	case workloads.GuestCanceled:
		return guestv1.ErrorCodeCancelled
	case workloads.GuestInternal:
	}

	return guestv1.ErrorCodeInternal
}
