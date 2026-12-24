// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

// This file holds all that the test knows about the connection to the guest's
// program, so that a change to the connection stays in it.

package boottest_test

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/guest/rpc"
)

const guestPort = 29173 // The port that the guest dials.

var errCall = errors.New("the guest refused")

type guest struct {
	session rpc.Session
	images  guestImages
}

// connect waits for the guest to dial in and answer its first call.
func connect(t *testing.T, listener net.Listener, images guestImages) guest {
	t.Helper()

	unixListener, ok := listener.(*net.UnixListener)
	if !ok {
		t.Fatal("not a Unix listener")
	}

	err := unixListener.SetDeadline(time.Now().Add(vmLimit))
	if err != nil {
		t.Fatal(err)
	}

	conn, err := listener.Accept()
	if err != nil {
		t.Fatalf("the guest didn't connect: %v", err)
	}

	session, err := rpc.New(conn, false)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = session.Close() })

	connected := guest{session: session, images: images}

	go func() { _ = session.Serve(connected.mirror) }()

	var empty rpc.Request

	_, err = connected.call("Health", empty)
	if err != nil {
		t.Fatal(err)
	}

	return connected
}

// run has the guest take the image, starts a container from it, and returns the
// output of one command there.
func (g guest) run(t *testing.T, args ...string) string {
	t.Helper()

	var req rpc.Request

	req.Image, req.Unix = g.images.image, time.Now().Unix()
	for _, operation := range []string{"SyncClock", "EnsureImage"} {
		_, err := g.call(operation, req)
		if err != nil {
			t.Fatal(err)
		}
	}

	// The main process says who it is, which shows that the container runs.
	req.Command.Args = []string{"sh", "-c", "id -u && exec sleep infinity"}
	req.Command.Env, req.Command.Dir = g.images.disk.Env, g.images.disk.WorkingDir

	job, err := g.session.Call("RunContainer", req, time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	first, err := rpc.Read(job)
	if err != nil || first.Kind != "stdout" || strings.TrimSpace(string(first.Data)) != "1000" {
		t.Fatalf("RunContainer: %s %q, %v", first.Kind, first.Data, err)
	}

	go func() { _, _ = io.Copy(io.Discard, job); _ = job.Close() }()

	var probe rpc.Request

	probe.ID, probe.Command.Args = "probe", args

	output, err := g.call("Exec", probe)
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(output)
}

// shutdown asks the guest to sync its disks and power itself off.
func (g guest) shutdown() error {
	err := g.session.Shutdown(rpc.SaveLimit)
	if err != nil {
		return fmt.Errorf("shut down: %w", err)
	}

	return nil
}

// call sends one request and collects the output until the guest is done.
func (g guest) call(operation string, req rpc.Request) (string, error) {
	conn, err := g.session.Call(operation, req, vmLimit)
	if err != nil {
		return "", fmt.Errorf("%s: %w", operation, err)
	}
	defer func() { _ = conn.Close() }()

	var output strings.Builder

	for {
		frame, err := rpc.Read(conn)
		if err != nil {
			return output.String(), fmt.Errorf("%s: %w", operation, err)
		}

		switch {
		case frame.Kind == "done", frame.Kind == "exit" && string(frame.Data) == "0":
			return output.String(), nil
		case frame.Kind == "stdout", frame.Kind == "stderr":
			output.Write(frame.Data)
		default:
			return output.String(), fmt.Errorf("%w %s: %s: %s",
				errCall, operation, frame.Kind, frame.Data)
		}
	}
}

const head = "HTTP/1.1 200 OK\r\nConnection: close\r\n"

// mirror serves the image layout to the published guest. The guest of a supplied
// archive has the image as a disk, so asking for it here is an error.
func (g guest) mirror(conn net.Conn, operation string, _ rpc.Request) error {
	if operation != "Mirror" || g.images.disk.Disk != "" {
		return workload.ErrUnsupported
	}

	req, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return fmt.Errorf("read the request: %w", err)
	}
	defer func() { _ = req.Body.Close() }()

	if req.URL.Path == "/v2/" {
		_, err = io.WriteString(conn, head+"Content-Length: 2\r\n\r\n{}")
		if err != nil {
			return fmt.Errorf("answer: %w", err)
		}

		return nil
	}

	return g.sendBlob(conn, req)
}

// sendBlob answers a request for one blob of the layout.
func (g guest) sendBlob(conn net.Conn, req *http.Request) error {
	hash := filepath.Base(req.URL.Path)
	name := strings.TrimPrefix(hash, "sha256:")

	//nolint:gosec // The published guest asks for blobs of its own image.
	blob, err := os.Open(filepath.Join(g.images.layout(), "blobs/sha256", name))
	if err != nil {
		return fmt.Errorf("open a blob: %w", err)
	}
	defer func() { _ = blob.Close() }()

	info, err := blob.Stat()
	if err != nil {
		return fmt.Errorf("measure a blob: %w", err)
	}

	kind := "application/octet-stream"
	if strings.Contains(req.URL.Path, "/manifests/") {
		kind = "application/vnd.oci.image.manifest.v1+json"
	}

	_, err = fmt.Fprintf(conn, "%sContent-Type: %s\r\nDocker-Content-Digest: %s\r\n"+
		"Content-Length: %d\r\n\r\n", head, kind, hash, info.Size())
	if err == nil && req.Method != http.MethodHead {
		_, err = io.Copy(conn, blob)
	}

	if err != nil {
		return fmt.Errorf("send a blob: %w", err)
	}

	return nil
}
