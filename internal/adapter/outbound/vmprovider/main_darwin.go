// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider

import (
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	// gate holds a command until a line arrives, then becomes it. The shell
	// gives 127 for a command that isn't found and 126 for one it can't run.
	gate = `read -r _ && exec "$@"`
	// disconnectGrace is what a main process has to end after TERM once the
	// command that waits for it is gone.
	disconnectGrace = 10 * time.Second
	// killLimit is how long it then has to end after KILL. A guest may pause for
	// 30 seconds and go on, so the machine isn't turned off before that.
	killLimit = 30 * time.Second
)

// mainProcess is the container's command: command behind the gate, or one that
// never ends.
func mainProcess(command []string) []string {
	if len(command) == 0 {
		return []string{"sleep", "infinity"}
	}

	return append([]string{"/bin/sh", "-c", gate, "sh"}, command...)
}

// attachment is the supervisor's end of the command that started it. The zero
// value is that of a supervisor that no command waits for.
type attachment struct {
	gone   <-chan struct{} // Closes when that command is gone, however it went.
	remove func()          // Deletes the workload, if the command asked for that.
	// turnOff ends the machine, after a save if the guest still takes one.
	turnOff func()
	// claimed goes to what happens first: the main process starts, or the
	// command that waits for it is gone.
	claimed *atomic.Bool
}

// attach watches life, a pipe that ends when the command does. discard runs if
// that happens before the main process has started.
func attach(life io.Reader, discard, remove, turnOff func()) attachment {
	gone, claimed := make(chan struct{}), new(atomic.Bool)

	go func() {
		_, _ = io.Copy(io.Discard, life)

		if claimed.CompareAndSwap(false, true) {
			discard()
		}

		close(gone)
	}()

	return attachment{gone: gone, remove: remove, turnOff: turnOff, claimed: claimed}
}

// attachClient watches life for the command that waits for the main process. The
// bool says at the end whether to delete the workload's folder: always for client's
// Remove, and otherwise if the main process never started.
func attachClient(life io.Reader, client Client, stopping *halt) (attachment, *atomic.Bool) {
	discard := new(atomic.Bool)
	discard.Store(client.Remove)

	return attach(life, func() {
		discard.Store(true)
		stopping.request(true, nil)
	}, func() {
		if client.Remove {
			stopping.request(true, nil)
		}
	}, stopping.stop), discard
}

// start reports whether the main process may start.
func (a attachment) start() bool {
	return a.claimed == nil || a.claimed.CompareAndSwap(false, true)
}

// abandon waits for the command to go. A main process that still runs then gets
// TERM, and KILL after disconnectGrace. If it outlives that by killLimit, its
// machine goes too. ended closes when the process has ended.
func (a attachment) abandon(send sendFunc, ended <-chan struct{}) {
	<-a.gone

	defer a.remove()

	if insist(send, ended, workload.Terminate, disconnectGrace) ||
		insist(send, ended, workload.Kill, killLimit) {
		return
	}

	slog.Error("main process outlived its run command: turning the virtual machine off")
	a.turnOff()
}

// sendFunc sends the main process a signal, and reports whether the guest took it
// before the deadline.
type sendFunc func(signal workload.Signal, deadline time.Time) bool

// insist sends a signal until the guest takes it. It reports whether the process
// ends within limit, and a guest that doesn't answer can't delay that.
func insist(
	send sendFunc, ended <-chan struct{}, signal workload.Signal, limit time.Duration,
) bool {
	deadline := time.Now().Add(limit)

	go func() {
		for time.Now().Before(deadline) && !send(signal, deadline) {
			select {
			case <-ended:
				return
			case <-time.After(followDelay):
			}
		}
	}()

	select {
	case <-ended:
		return true
	case <-time.After(limit):
		return false
	}
}

// sender sends signals over session. A guest with 16 open calls refuses them.
func sender(session rpc.Session) sendFunc {
	return func(signal workload.Signal, deadline time.Time) bool {
		var req rpc.Request

		req.Signal = signal

		conn, err := session.Call("Signal", req, time.Second)
		if err != nil {
			return false
		}

		defer func() { _ = conn.Close() }()

		// A paused guest acts on the call when it goes on, so it gets no second one.
		_ = conn.SetReadDeadline(deadline)

		answer, err := rpc.Read(conn)

		return err == nil && answer.Kind == doneFrame
	}
}

// release ends the command's input, and opens the gate unless the command that
// waits is gone. A gate that only sees the end never starts its command.
func release(job net.Conn, attached attachment) error {
	if attached.start() {
		err := rpc.Send(job, rpc.Frame{Offset: 0, Kind: "stdin", Data: []byte("\n")})
		if err != nil {
			return errors.Join(err)
		}
	}

	return errors.Join(rpc.Send(job, rpc.Frame{Offset: 0, Kind: "eof", Data: nil}))
}

// follow drains the main process's events until it ends, and returns its status.
// A call has a time limit, so it replays from where the last one ended. A status
// that isn't a number fails the guest: its session ends, which makes the
// supervisor stop it.
func follow(session rpc.Session, req rpc.Request, job net.Conn) (int, bool) {
	for {
		status, ended := awaitExit(job, &req.Offset)
		_ = job.Close()

		if ended {
			code, err := strconv.Atoi(status)
			if err != nil {
				slog.Error("guest failed: its exit status isn't a number")
				_ = session.Close()
			}

			return code, err == nil
		}

		for job = nil; job == nil; {
			select {
			case <-session.CloseChan():
				return 0, false
			case <-time.After(followDelay):
			}

			job, _ = session.Call("RunContainer", req, time.Hour)
		}
	}
}

func awaitExit(job net.Conn, next *uint64) (string, bool) {
	for {
		frame, err := rpc.Read(job)
		if err != nil || frame.Kind == doneFrame || frame.Kind == "error" {
			return "", false
		}

		if frame.Kind == "exit" {
			return string(frame.Data), true
		}

		*next = frame.Offset + 1
	}
}

// keepExit records the main process's status in dir. If that fails, such as on a
// full disk, it tries again until it works, and a last time once over has closed.
func keepExit(over <-chan struct{}, dir string, status int) {
	for logged, last := false, false; ; logged = true {
		err := recordExit(dir, status)
		if err == nil || last {
			return
		}

		if !logged { // The log is on the same disk.
			slog.Error("exit status not recorded yet", "reason", err)
		}

		select {
		case <-over:
			last = true
		case <-time.After(followDelay):
		}
	}
}

func recordExit(dir string, status int) error {
	path := filepath.Join(dir, exitedRecord)

	err := os.WriteFile(path+".new", []byte(strconv.Itoa(status)), privateFile)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(os.Rename(path+".new", path))
}
