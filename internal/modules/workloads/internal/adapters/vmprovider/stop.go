// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/bootfiles"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/control"
	"go.tbhb.dev/afakt/internal/platform/atomicfile"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/process"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

const (
	// graceOp stops a workload from the server. A byte with the grace period in
	// seconds follows it, and the supervisor acknowledges it before anything ends.
	graceOp byte = 'T'
	// adoptOp only tells a supervisor which run of its worker is there now.
	adoptOp byte = 'A'
	// runRecord is the highest run of its worker that a supervisor has seen.
	runRecord = "worker-run"
)

// keepRun stores, in the supervisor's folder, a run that it's about to admit.
func keepRun(run int64) error {
	return errors.Join(atomicfile.Replace(runRecord, strconv.AppendInt(nil, run, 10)))
}

// admit reads which worker asks, and reports whether newest lets it in.
func admit(conn net.Conn, newest *control.Newest) bool {
	_ = conn.SetReadDeadline(time.Now().Add(answerLimit))

	asker, err := control.ReadWorker(conn)

	return err == nil && newest.Admit(asker) && conn.SetReadDeadline(time.Time{}) == nil
}

// otherKind says whether opcode ends a workload of the other kind. One from the server
// ends only with graceOp, and a local one only without it.
func otherKind(opcode byte, managed bool) bool {
	switch opcode {
	case 'K', 'S':
		return managed
	case graceOp:
		return !managed
	default:
		return false
	}
}

const (
	answerLimit = time.Second            // A supervisor accepts a stop within this.
	termLimit   = 500 * time.Millisecond // Then SIGTERM gets this long.
	// An accepted shutdown has this long to report: the save, then power-off.
	resultLimit   = SaveLimit + powerLimit + stopLimit
	processRecord = "process" // The supervisor's ID and start time.
	savedResult   = 's'
	unixNet       = "unix"
)

// stopAfterExit requests shutdown after a record attempt and after the
// attached output has finished. over also ends the wait on a failed session.
func stopAfterExit(tried, over, output <-chan struct{}, stop func()) {
	select {
	case <-tried:
	case <-over:
		return
	}

	if output != nil {
		select {
		case <-output:
		case <-over:
			return
		}
	}

	stop()
}

var (
	errRefused = errors.New("supervisor refused the request")
	// errUnheard is silence: a dial failed.
	errUnheard = fmt.Errorf("supervisor isn't listening: %w", os.ErrDeadlineExceeded)
)

// removeBoot deletes the boot files in dir, which only a running supervisor needs.
// If some stay, the workload is still as usable as before, and the next call tries
// again.
func removeBoot(dir string) {
	err := discardBoot(dir)
	// ast-grep-ignore: fault-handling-002 -- The workload stays usable, and the next call tries again.
	if err != nil {
		slog.Warn("boot files not deleted", "folder", dir, "reason", err)
	}
}

// discardBoot empties the file with the guest's key, and deletes the boot files.
func discardBoot(dir string) error {
	bootPath := filepath.Join(dir, bootDir)

	return errors.Join(
		bootfiles.DiscardInitrd(filepath.Join(bootPath, signedInitrd)), os.RemoveAll(bootPath),
	)
}

func (handle *guest) exited(limit time.Duration) bool {
	select {
	case <-handle.done: // Checked first, so a zero limit is exact.
		return true
	default:
	}

	select {
	case <-handle.done:
		return true
	case <-time.After(limit):
		return false
	}
}

// end signals the supervisor. It owns the VM and starts no process, so both go.
func (handle *guest) end(ctx context.Context) error {
	for _, stop := range []func(*os.Process) error{
		func(target *os.Process) error { return process.Terminate(ctx, target) },
		(*os.Process).Kill,
	} {
		err := handle.signal(ctx, stop)
		if handle.exited(termLimit) {
			return nil
		}

		if err != nil {
			return fmt.Errorf("end the supervisor: %w", err)
		}
	}

	if !handle.exited(stopLimit) {
		return fmt.Errorf("end the supervisor: %w", os.ErrDeadlineExceeded)
	}

	return nil
}

// signal reaches the supervisor only while the records still name this guest's.
func (handle *guest) signal(ctx context.Context, stop func(*os.Process) error) error {
	var record boot

	data, _ := os.ReadFile(filepath.Join(handle.dir, "spec"))
	//nolint:musttag // Private supervisor schema uses shared workload types.
	err := json.Unmarshal(data, &record) // A missing file fails here too.
	if err != nil || !bytes.Equal(record.Key, handle.key) {
		return workloads.ErrStopped
	}

	// The handle names our own child exactly, even after its ID is reused.
	if handle.child != nil {
		_ = stop(handle.child) // It fails only once the child has ended.

		return nil
	}

	return handle.signalRecorded(ctx, stop)
}

// signalRecorded reaches a supervisor that another process started.
func (handle *guest) signalRecorded(
	ctx context.Context, stop func(*os.Process) error,
) error {
	var pid int

	data, _ := os.ReadFile(filepath.Join(handle.dir, processRecord))
	_, _ = fmt.Sscan(string(data), &pid) // A bad record leaves no usable ID.

	current, err := process.Identity(ctx, pid)
	if err != nil || pid <= 1 || current != string(data) {
		return workloads.ErrStopped
	}

	target, err := os.FindProcess(pid)
	if err == nil {
		_ = stop(target)
	}

	return errors.Join(err)
}

// Kill forces the guest to stop, even while a shutdown is running. Its files stay.
func (handle *guest) Kill(ctx context.Context) error {
	handle.kills.Add(1)

	err := handle.stop(ctx, 'K')
	if err != nil {
		handle.kills.Add(-1)

		return err
	}

	return nil
}

// stop ends the guest. An unconfirmed shutdown is [workloads.ErrUnsaved].
// Once begun it runs to its end, whatever the caller does: every wait has a limit.
func (handle *guest) stop(ctx context.Context, operation byte) error {
	select {
	case <-handle.done:
		return nil
	default:
	}

	handle.stops.Add(1)

	defer func() {
		if !handle.exited(0) {
			handle.stops.Add(-1)
		}
	}()

	var result [1]byte

	own, cancel := context.WithTimeout(context.WithoutCancel(ctx), answerLimit)
	defer cancel()

	conn, err := handle.askStop(own, operation)
	if err == nil {
		defer func() { _ = conn.Close() }()

		if operation == 'S' {
			_ = conn.SetDeadline(time.Now().Add(resultLimit))
			_, _ = io.ReadFull(conn, result[:])
		}
	}

	err = handle.await(ctx, err)

	switch {
	case err != nil:
		return err
	case operation == 'S' && result[0] != savedResult:
		return workloads.ErrUnsaved
	}

	return nil
}

// askStop redials until ctx ends, because a queue can be full for a moment.
func (handle *guest) askStop(ctx context.Context, operation byte) (net.Conn, error) {
	for {
		conn, err := handle.ask(ctx, operation, answerLimit)
		if !errors.Is(err, errUnheard) || ctx.Err() != nil || handle.exited(retryDelay) {
			return conn, err
		}
	}
}

// await waits for the guest to end, and ends a supervisor that's silent or slow.
// It never signals one that refused.
func (handle *guest) await(ctx context.Context, asked error) error {
	switch {
	case asked == nil && handle.exited(stopLimit):
		return nil
	case asked == nil || errors.Is(asked, os.ErrDeadlineExceeded):
		return handle.end(ctx)
	case handle.exited(answerLimit):
		return nil
	}

	return workloads.ErrStopped
}

// health sends one health request over the supervisor's control socket.
func (handle *guest) health(ctx context.Context) error {
	conn, err := handle.connect(ctx, control.CommandOp)
	if err != nil {
		return err
	}

	var params guestv1.HealthParams

	var result guestv1.HealthResult

	return control.Call(ctx, conn, "health", params, &result)
}

// ready waits for the first answer of the supervisor. An instance can end before
// that, and the supervisor with it. Then the launch has worked, too.
func (handle *guest) ready(ctx context.Context, limit time.Duration) error {
	timeout := time.NewTimer(limit)
	defer timeout.Stop()

	for {
		if handle.health(ctx) == nil {
			return nil
		}

		select {
		case <-handle.done:
			if handle.hasRun() {
				return nil
			}

			return handle.failed(workloads.ErrStopped)
		case <-ctx.Done():
			_ = handle.Kill(context.WithoutCancel(ctx))

			return errors.Join(ctx.Err())
		case <-timeout.C:
			_ = handle.Kill(context.WithoutCancel(ctx))

			if handle.exited(0) {
				return handle.failed(context.DeadlineExceeded)
			}

			return context.DeadlineExceeded
		case <-time.After(retryDelay):
		}
	}
}

func (handle *guest) connect(ctx context.Context, operation byte) (net.Conn, error) {
	if len(handle.key) != control.KeySize {
		return nil, workloads.ErrStopped
	}

	select {
	case <-handle.done:
		return nil, workloads.ErrStopped
	default:
	}

	path := cmp.Or(handle.socket, filepath.Join(handle.dir, "control"))

	conn, err := sockets.Dial(ctx, path)
	if err != nil {
		// Only a free owner lock, which closes done, means gone. A live
		// supervisor that doesn't listen is silent.
		return nil, errors.Join(workloads.ErrStopped, errUnheard)
	}

	if handle.dialed != nil {
		handle.dialed()
	}

	request := make([]byte, control.KeySize+1)
	copy(request, handle.key)
	request[control.KeySize] = operation
	request = control.AppendWorker(request, handle.worker)

	_, err = conn.Write(request)
	if err != nil {
		_ = conn.Close()

		// The supervisor closed or reset the connection, which refuses the request.
		return nil, errors.Join(errRefused, err)
	}

	return conn, nil
}

// ask sends one operation. The supervisor has until limit to accept it.
func (handle *guest) ask(ctx context.Context, kind byte, limit time.Duration) (net.Conn, error) {
	conn, err := handle.connect(ctx, kind)
	if err != nil {
		return nil, err
	}

	_ = conn.SetDeadline(time.Now().Add(limit))

	var ack [1]byte

	_, err = io.ReadFull(conn, ack[:])
	if !errors.Is(err, os.ErrDeadlineExceeded) && (err != nil || ack[0] != kind) {
		err = errRefused
	}

	if err != nil {
		_ = conn.Close()

		return nil, err
	}

	return conn, nil
}
