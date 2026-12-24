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
	// claimed goes to what happens first: the main process starts, or the
	// command that waits for it is gone.
	claimed *atomic.Bool
}

// attach watches life, a pipe that ends when the command does. discard runs if
// that happens before the main process has started.
func attach(life io.Reader, discard, remove func()) attachment {
	gone, claimed := make(chan struct{}), new(atomic.Bool)

	go func() {
		_, _ = io.Copy(io.Discard, life)

		if claimed.CompareAndSwap(false, true) {
			discard()
		}

		close(gone)
	}()

	return attachment{gone: gone, remove: remove, claimed: claimed}
}

// start reports whether the main process may start.
func (a attachment) start() bool {
	return a.claimed == nil || a.claimed.CompareAndSwap(false, true)
}

// abandon waits for the command to go. A main process that still runs then gets
// TERM, and KILL after grace. ended closes when the process has ended.
func (a attachment) abandon(session rpc.Session, ended <-chan struct{}, grace time.Duration) {
	<-a.gone

	defer a.remove()

	var req rpc.Request

	for _, req.Signal = range []workload.Signal{workload.Terminate, workload.Kill} {
		conn, err := session.Call("Signal", req, time.Second)
		if err == nil {
			_, _ = rpc.Read(conn) // The wait below says whether it worked.
			_ = conn.Close()
		}

		select {
		case <-ended:
			return
		case <-time.After(grace):
		}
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
// full disk, it tries again until it works or the machine has ended.
func keepExit(ended <-chan struct{}, dir string, status int) {
	for logged := false; ; logged = true {
		err := recordExit(dir, status)
		if err == nil {
			return
		}

		if !logged { // The log is on the same disk.
			slog.Error("exit status not recorded yet", "reason", err)
		}

		select {
		case <-ended:
			return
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
