// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/faults"
)

// stubborn is a process that only a kill ends.
type stubborn struct {
	Guest

	sent      chan workload.Signal
	killed    chan struct{}
	removeErr error
	removed   int
	mute      bool // Its workload no longer answers, not even to a kill.
}

func newStubborn(removeErr error) *stubborn {
	return &stubborn{
		Guest: nil, sent: make(chan workload.Signal, 4), killed: make(chan struct{}),
		removeErr: removeErr, removed: 0, mute: false,
	}
}

//nolint:ireturn // The stubborn process stands in for its own guest.
func (s *stubborn) Start(
	context.Context, workload.Command, io.Writer, io.Writer,
) (Process, error) {
	return s, nil
}

func (*stubborn) Follow(context.Context, *workload.TerminalSize, io.Writer, io.Writer) error {
	return nil
}

func (*stubborn) Stdin() io.WriteCloser { return shut{} }

func (*stubborn) Resize(workload.TerminalSize) error { return workload.ErrUnsupported }

func (s *stubborn) Signal(sig workload.Signal) error {
	s.sent <- sig

	if s.mute {
		time.Sleep(time.Second)

		return context.DeadlineExceeded
	}

	if sig == workload.Kill {
		close(s.killed)
	}

	return nil
}

func (s *stubborn) Wait() (workload.Exit, error) {
	<-s.killed

	return workload.Exit{Code: workload.KilledStatus}, nil
}

func (s *stubborn) Remove(context.Context) error {
	s.removed++

	return s.removeErr
}

func (*stubborn) Close() error { return nil }

// shut is an input that nobody reads.
type shut struct{}

func (shut) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func (shut) Close() error              { return nil }

// A main process that something else killed may have run out of memory. An error of
// the deletion counts more than that advice.
func TestRunCleanupAfterKilled(t *testing.T) {
	t.Parallel()

	for _, removeErr := range []error{nil, workload.ErrFilesLeft, os.ErrPermission} {
		attached := newStubborn(removeErr)
		close(attached.killed)

		var opts workload.LocalRun

		opts.Remove = true

		code, err := Attend(
			t.Context(), attached, new(idle), "demo", opts, nil, io.Discard, io.Discard, nil,
		)

		wantCode, wantErr := workload.KilledStatus, errMemory
		if removeErr != nil {
			wantCode, wantErr = 0, removeErr
		}

		if attached.removed != 1 || code != wantCode || !errors.Is(err, wantErr) {
			t.Errorf("cleanup %v: %d calls, status %d, err %v",
				removeErr, attached.removed, code, err)
		}
	}
}

// A kill follows a TERM that the main process ignores, and then nobody blames memory.
func TestWaitKill(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		attached, signals := newStubborn(nil), make(chan workload.Signal, 1)
		signals <- workload.Terminate

		var opts workload.LocalRun

		began := time.Now()
		code, err := Attend(
			t.Context(), attached, new(idle), "demo", opts, nil, io.Discard, io.Discard, signals,
		)
		took := time.Since(began)

		if code != workload.KilledStatus || err != nil || took != termGrace ||
			attached.removed != 0 || <-attached.sent != workload.Terminate ||
			<-attached.sent != workload.Kill {
			t.Errorf("status %d, error %v after %v", code, err, took)
		}
	})
}

// A killed command names the end of the main process, or how to check the memory.
func TestExecKilled(t *testing.T) {
	t.Parallel()

	for _, ended := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			guest := newStubborn(nil)
			close(guest.killed)

			local := standIn{
				enter:  func(context.Context) (Guest, error) { return guest, nil },
				exited: func() (int, bool, error) { return 5, ended, nil },
			}
			code, err := Exec(
				t.Context(), local, "demo", nil, nil, io.Discard, io.Discard, nil,
			)
			fault, _ := faults.Of(err)
			advice := strings.Contains(
				fmt.Sprint(err),
				"'afakt workload exec --local demo -- dmesg'",
			)

			if code != workload.KilledStatus || (fault == faults.MainProcessEndsFirst) != ended ||
				advice == ended {
				t.Errorf("main process ended %t: status %d, error %v", ended, code, err)
			}
		})
	}
}
