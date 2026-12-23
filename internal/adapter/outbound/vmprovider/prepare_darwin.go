// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

var errContainer = errors.New("container did not start")

// Only serve immutable blobs from the local OCI layout.
func (b boot) incoming(conn net.Conn, operation string, _ rpc.Request) error {
	if operation != "Mirror" {
		return workload.ErrUnsupported
	}

	return serveMirror(conn, b.Assets)
}

func (b boot) prepare(session rpc.Session, attached attachment) error {
	var req rpc.Request

	req.Image, req.Docker, req.Unix = b.Spec.ImageRef, b.Spec.Resources.Docker, time.Now().Unix()
	for _, operation := range []string{"SyncClock", "EnsureImage"} {
		start := time.Now()

		conn, err := session.Call(operation, req, time.Minute)
		if err != nil {
			return errors.Join(err)
		}

		blob, err := rpc.Read(conn)
		_ = conn.Close()

		if err != nil {
			return errors.Join(err)
		}

		if blob.Kind != doneFrame {
			return fmt.Errorf("%s: %w", operation, workload.Error(blob.Data))
		}

		fmt.Fprintln(os.Stderr, operation, time.Since(start))
	}

	err := snapshotPorts(session)
	if err != nil {
		return err
	}

	req.Command.Args = mainProcess(b.Spec.Command)

	job, err := session.Call("RunContainer", req, time.Hour)
	if err != nil {
		return errors.Join(err)
	}

	err = waitForJob(session)
	if err != nil {
		return err
	}

	err = b.ownWorkspace(session)
	if err != nil {
		return err
	}

	// The command must find the workspace already its own.
	if len(b.Spec.Command) > 0 {
		err = release(job, attached)
		if err != nil {
			return err
		}
	}

	ended := make(chan struct{})

	if b.Client != nil {
		go attached.abandon(session, ended, disconnectGrace)
	}

	go func() {
		defer close(ended)

		follow(session, req, job, ".")
	}()

	return nil
}

func waitForJob(session rpc.Session) error {
	// ctr starts asynchronously. Verify that exec can enter the job.
	for i := range 100 {
		var ready rpc.Request

		ready.ID = fmt.Sprintf("ready-%d", i)
		ready.Command.Args = []string{"true"}

		probe, err := session.Call("Exec", ready, time.Second)
		if err != nil {
			return errors.Join(err)
		}

		exit, err := readOutput(probe, io.Discard, io.Discard)
		_ = probe.Close()

		if err == nil && exit.Code == 0 {
			return nil
		}

		time.Sleep(retryDelay)
	}

	return errContainer
}
