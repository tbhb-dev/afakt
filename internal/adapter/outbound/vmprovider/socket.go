// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmprovider

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/control"
	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/faults"
)

func (plan boot) bind(handle func(net.Conn, byte)) (func(), error) {
	path := cmp.Or(plan.Socket, "control")

	if plan.Socket != "" {
		dir := filepath.Dir(path)
		runtime := filepath.Dir(dir)

		// The Linux fallback can be under a state base that doesn't exist yet.
		err := os.MkdirAll(filepath.Dir(runtime), privateDir)
		if err != nil {
			return nil, errors.Join(err)
		}

		// Check each parent before creating anything inside it.
		for _, folder := range []string{runtime, dir} {
			err := files.OwnedDir(folder)
			if err != nil {
				return nil, errors.Join(err)
			}
		}
	}

	listener, err := new(net.ListenConfig).Listen(context.Background(), unixNet, path)
	if err != nil {
		return nil, errors.Join(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	go control.Accept(ctx, listener, plan.Key, os.Stderr, handle)

	return func() { cancel(); _ = listener.Close() }, nil
}

// supervisorReporter writes the supervisor's reports to its log.
func supervisorReporter() faults.Reporter { return faults.LogReporter{Log: slog.Default()} }

// listen replaces a socket removed by temporary directory cleanup, and reports that
// to reporter. Closing the old listener leaves requests on established connections
// alone.
func (plan boot) listen(reporter faults.Reporter, handle func(net.Conn, byte)) (func(), error) {
	closeSocket, err := plan.bind(handle)
	if err != nil || plan.Socket == "" {
		return closeSocket, err
	}

	stop, done := make(chan struct{}), make(chan struct{})
	repair := &socketRepair{
		plan: plan, handle: handle, reporter: reporter, close: closeSocket,
		listening: true, lost: nil,
	}

	go func() {
		defer close(done)

		// Each check is one try, at a fixed interval, for as long as the supervisor runs.
		for {
			select {
			case <-stop:
				repair.close()

				return
			case <-time.After(time.Second):
				repair.check()
			}
		}
	}()

	return func() { close(stop); <-done }, nil
}

// socketRepair is a supervisor's control socket while the supervisor runs.
type socketRepair struct {
	plan      boot
	handle    func(net.Conn, byte)
	reporter  faults.Reporter
	close     func()         // Ends the last listener that opened.
	listening bool           // Whether the last try to open one worked.
	lost      *faults.Report // The fault control-socket-removed, or nil without it.
}

// check makes the socket again if something removed it. It reports the fault once
// when it starts, and once when the socket is back.
func (s *socketRepair) check() {
	_, err := os.Lstat(s.plan.Socket)
	if errors.Is(err, os.ErrNotExist) {
		s.restore()
		_, err = os.Lstat(s.plan.Socket)
	}

	// A file at the path is only the supervisor's own socket if it opened one.
	if err != nil || !s.listening || s.lost == nil {
		return
	}

	s.lost.State = faults.Ended
	s.reporter.Report(context.Background(), *s.lost)
	s.lost = nil
}

// restore tries once to open the socket again.
func (s *socketRepair) restore() {
	found := time.Now()

	s.close()

	replacement, err := s.plan.bind(s.handle)
	s.listening = err == nil

	reason := "someone removed the control socket"

	if s.listening {
		s.close = replacement
	} else {
		reason = err.Error()
	}

	if s.lost != nil {
		s.lost.Tries++

		if !s.listening {
			s.lost.LastError = reason
		}

		return
	}

	// The socket is in a folder that has the workload's ID as its name.
	s.lost = &faults.Report{
		Fault: faults.ControlSocketRemoved, Subject: filepath.Base(filepath.Dir(s.plan.Socket)),
		State: faults.Handling, Since: found, Tries: 1, LastError: reason,
		Source: "vmprovider.listen",
	}
	s.reporter.Report(context.Background(), *s.lost)
}
