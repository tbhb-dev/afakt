// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	exitedRecord = "exited" // Holds the status of a main process that ended.
	followDelay  = time.Second
	// gate holds a command until a line arrives, then becomes it. The shell
	// gives 127 for a command that isn't found and 126 for one it can't run.
	gate = `read -r _ && exec "$@"`
)

// mainProcess is the container's command: command behind the gate, or one that
// never ends.
func mainProcess(command []string) []string {
	if len(command) == 0 {
		return []string{"sleep", "infinity"}
	}

	return append([]string{"/bin/sh", "-c", gate, "sh"}, command...)
}

// release opens the gate and ends the command's input.
func release(job net.Conn) error {
	err := rpc.Send(job, rpc.Frame{Offset: 0, Kind: "stdin", Data: []byte("\n")})
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(rpc.Send(job, rpc.Frame{Offset: 0, Kind: "eof", Data: nil}))
}

// follow drains the main process's events until it ends, and records its status
// in dir. A call has a time limit, so it replays from where the last one ended.
func follow(session rpc.Session, req rpc.Request, job net.Conn, dir string) {
	for {
		status, ended := awaitExit(job, &req.Offset)
		_ = job.Close()

		if ended {
			err := recordExit(dir, status)
			if err != nil {
				slog.Error("exit status not recorded", "reason", err)
			}

			return
		}

		for job = nil; job == nil; {
			select {
			case <-session.CloseChan():
				return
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

func recordExit(dir, status string) error {
	path := filepath.Join(dir, exitedRecord)

	err := os.WriteFile(path+".new", []byte(status), privateFile)
	if err != nil {
		return errors.Join(err)
	}

	return errors.Join(os.Rename(path+".new", path))
}

// Exited reports whether the main process of a workload has ended, and if so
// its exit status.
func (p Provider) Exited(workloadID string) (int, bool, error) {
	//nolint:gosec // The folder name is a hash under the state root.
	data, err := os.ReadFile(filepath.Join(p.Folder(workloadID), exitedRecord))
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}

	if err != nil {
		return 0, false, errors.Join(err)
	}

	status, err := strconv.Atoi(string(data))

	return status, err == nil, errors.Join(err)
}
