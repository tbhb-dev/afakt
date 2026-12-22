// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build cgo

package vmprovider

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

var errContainer = errors.New("container did not start")

const (
	headerLimit  = 16384
	snapshotWait = 200 * time.Millisecond
)

var digest = regexp.MustCompile("^sha256:[a-f0-9]{64}$")

// Only serve immutable blobs from the local OCI layout.
func (b boot) incoming(conn net.Conn, operation string, _ rpc.Request) error {
	if operation != "Mirror" {
		return workload.ErrUnsupported
	}

	req, err := http.ReadRequest(bufio.NewReader(io.LimitReader(conn, headerLimit)))
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = req.Body.Close() }()

	if req.URL.Path == "/v2/" {
		_, err = io.WriteString(
			conn,
			"HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\n{}",
		)

		return errors.Join(err)
	}

	hash := filepath.Base(req.URL.Path)
	if !digest.MatchString(hash) {
		return os.ErrInvalid
	}

	mime := "application/octet-stream"
	if strings.Contains(req.URL.Path, "/manifests/") {
		mime = "application/vnd.oci.image.manifest.v1+json"
	}

	blob, err := os.Open(filepath.Join(b.Assets, "oci/blobs/sha256", hash[7:]))
	if err != nil {
		return errors.Join(err)
	}
	defer func() { _ = blob.Close() }()

	info, err := blob.Stat()
	if err != nil {
		return errors.Join(err)
	}

	_, err = fmt.Fprintf(
		conn,
		"HTTP/1.1 200 OK\r\nDocker-Content-Digest: %s\r\nConnection: close\r\nContent-Type: %s\r\nContent-Length: %d\r\n\r\n",
		hash,
		mime,
		info.Size(),
	)
	if err == nil && req.Method != http.MethodHead {
		_, err = io.Copy(conn, blob)
	}

	return errors.Join(err)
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
		err = release(job, !attached.left(), b.Client != nil && b.Client.Input)
		if err != nil {
			return err
		}
	}

	ended := make(chan struct{})

	if b.Client != nil {
		go attached.relay(job)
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

func snapshotPorts(session rpc.Session) error {
	// Snapshot PID 1's mirror and containerd listeners before starting user code.
	var empty rpc.Request

	watch, err := session.Call("WatchPorts", empty, time.Second)
	if err != nil {
		return errors.Join(err)
	}

	defer func() { _ = watch.Close() }()

	var internal []byte

	for {
		_ = watch.SetReadDeadline(time.Now().Add(snapshotWait))
		event, readErr := rpc.Read(watch)

		var timeout net.Error
		if errors.As(readErr, &timeout) && timeout.Timeout() {
			break
		}

		if readErr != nil {
			return errors.Join(readErr)
		}

		internal = fmt.Appendf(internal, "%d\n", event.Offset)
	}

	err = os.WriteFile("internal", internal, privateFile)
	if err != nil {
		return errors.Join(err)
	}

	return nil
}
