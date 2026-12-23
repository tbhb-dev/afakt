// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const (
	privateFile = 0o600
	// snapshotQuiet without an event ends the snapshot.
	snapshotQuiet = 200 * time.Millisecond
	// snapshotLimit bounds the whole read, however often the guest sends.
	snapshotLimit = 5 * time.Second
	// snapshotEvents bounds the events that the host keeps. A guest has only a
	// few listeners of its own before user code starts.
	snapshotEvents = 128
)

var (
	errSnapshotDeadline = errors.New("guest ports did not settle within the 5s deadline")
	errSnapshotEvents   = errors.New("guest sent more than the limit of 128 port events")
)

type eventStream interface {
	io.Reader
	SetReadDeadline(deadline time.Time) error
}

func snapshotPorts(session rpc.Session) error {
	// Snapshot PID 1's mirror and containerd listeners before starting user code.
	var empty rpc.Request

	watch, err := session.Call("WatchPorts", empty, time.Second)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = watch.Close() }()

	internal, err := collectPorts(watch)
	if err != nil {
		return fmt.Errorf("snapshot guest ports: %w", err)
	}

	err = os.WriteFile("internal", internal, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	return nil
}

// collectPorts reads port events until the guest is quiet, and returns one port
// per line.
func collectPorts(watch eventStream) ([]byte, error) {
	var ports []byte

	end := time.Now().Add(snapshotLimit)

	for count := 0; ; count++ {
		// A read returns buffered data even after its deadline, so check here too.
		now := time.Now()
		if !now.Before(end) {
			return nil, errSnapshotDeadline
		}

		wait, last := now.Add(snapshotQuiet), false
		if !wait.Before(end) {
			wait, last = end, true
		}

		_ = watch.SetReadDeadline(wait)
		event, err := rpc.Read(watch)

		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			if last {
				return nil, errSnapshotDeadline
			}

			return ports, nil
		}

		if err != nil {
			return nil, errors.Join(err)
		}

		if count == snapshotEvents {
			return nil, errSnapshotEvents
		}

		ports = fmt.Appendf(ports, "%d\n", event.Offset)
	}
}
