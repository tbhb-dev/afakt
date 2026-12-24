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

// refuse answers every request from the guest: the host serves none.
func refuse(net.Conn, string, rpc.Request) error { return workload.ErrUnsupported }

func (b boot) prepare(session rpc.Session, attached attachment) error {
	var req rpc.Request

	req.Docker, req.Unix = b.Spec.Resources.Docker, time.Now().Unix()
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
			return fmt.Errorf("%w: %s: %s", errContainer, operation, blob.Reason())
		}

		fmt.Fprintln(os.Stderr, operation, time.Since(start))
	}

	err := snapshotPorts(session)
	if err != nil {
		return err
	}

	req.Command.Args = mainProcess(b.Spec.Command)
	req.Command.Env, req.Command.Dir = b.Image.Env, b.Image.WorkingDir

	job, err := session.Call("RunContainer", req, time.Hour)
	if err != nil {
		return errors.Join(err)
	}

	err = waitForJob(session)
	if err != nil {
		return refused(job, err)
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
		status, known := follow(session, req, job)
		close(ended)

		if known {
			keepExit(session.CloseChan(), ".", status)
		}
	}()

	return nil
}

// refused adds to err why the guest couldn't start the container, if it has said.
func refused(job net.Conn, err error) error {
	_ = job.SetReadDeadline(time.Now().Add(time.Second))

	answer, readErr := rpc.Read(job)
	if readErr != nil || answer.Kind != "error" {
		return err
	}

	return fmt.Errorf("%w: %s", errContainer, answer.Reason())
}

func waitForJob(session rpc.Session) error {
	// The container starts while RunContainer runs. Verify that exec can enter it.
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
