// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmprovider //nolint:testpackage // Feed guest bytes to the host's private readers.

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/guest/rpc"
)

// buffered is an event stream that has its data already, so its deadline never
// stops a read. end is what the read after the data returns.
type buffered struct {
	io.Reader

	end   error
	delay time.Duration
}

func (b buffered) SetReadDeadline(time.Time) error { return nil }

func (b buffered) Read(p []byte) (int, error) {
	time.Sleep(b.delay)

	n, err := b.Reader.Read(p)
	if errors.Is(err, io.EOF) {
		err = b.end
	}

	return n, err
}

func events(t *testing.T, count int) *bytes.Reader {
	t.Helper()

	var event bytes.Buffer

	err := rpc.Send(&event, rpc.Frame{Kind: "listening", Offset: 29174, Data: nil})
	if err != nil {
		t.Fatal(err)
	}

	return bytes.NewReader(bytes.Repeat(event.Bytes(), count))
}

func FuzzReadOutput(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		var out, stderr bytes.Buffer

		exit, _ := readOutput(bytes.NewReader(data), &out, &stderr)

		if out.Len()+stderr.Len() > len(data) {
			t.Fatalf("wrote %d bytes from %d", out.Len()+stderr.Len(), len(data))
		}

		if exit.Code != 0 && !bytes.Contains(data, []byte("exit")) {
			t.Fatalf("exit status %d without an exit frame", exit.Code)
		}
	})
}

// FuzzMirror serves one blob, beside a file that no request may reach.
func FuzzMirror(f *testing.F) {
	assets := f.TempDir()
	blobs := filepath.Join(assets, "oci/blobs/sha256")

	err := errors.Join(
		os.MkdirAll(blobs, 0o700),
		os.WriteFile(filepath.Join(blobs, strings.Repeat("a", 64)), []byte("{}"), privateFile),
		os.WriteFile(filepath.Join(assets, "secret"), []byte("host secret"), privateFile),
	)
	if err != nil {
		f.Fatal(err)
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		var reply bytes.Buffer

		err := serveMirror(struct {
			io.Reader
			io.Writer
		}{bytes.NewReader(data), &reply}, assets)

		if strings.Contains(reply.String(), "host secret") || reply.Len() > 512 {
			t.Fatalf("replied %q", reply.String())
		}

		if err == nil && !strings.HasPrefix(reply.String(), "HTTP/1.1 200 OK\r\n") {
			t.Fatalf("accepted a request and replied %q", reply.String())
		}
	})
}

func TestMirrorEndlessRequest(t *testing.T) {
	t.Parallel()

	var reply bytes.Buffer

	source := strings.NewReader("GET /v2/ HTTP/1.1\r\n" + strings.Repeat("A: b\r\n", headerLimit))

	err := serveMirror(struct {
		io.Reader
		io.Writer
	}{source, &reply}, t.TempDir())
	if err == nil || reply.Len() != 0 || source.Len() == 0 {
		t.Fatalf("left %d bytes, replied %q: %v", source.Len(), reply.String(), err)
	}
}

func FuzzCollectPorts(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte, quiet bool) {
		end := io.EOF
		if quiet {
			end = os.ErrDeadlineExceeded
		}

		ports, err := collectPorts(buffered{Reader: bytes.NewReader(data), end: end, delay: 0})
		if count := bytes.Count(ports, []byte("\n")); count > snapshotEvents {
			t.Fatalf("kept %d events: %v", count, err)
		}
	})
}

func TestCollectPortsCap(t *testing.T) {
	t.Parallel()

	full := buffered{Reader: events(t, snapshotEvents), end: os.ErrDeadlineExceeded, delay: 0}

	ports, err := collectPorts(full)
	if err != nil || bytes.Count(ports, []byte("\n")) != snapshotEvents {
		t.Fatalf("at the cap: %q, %v", ports, err)
	}

	_, err = collectPorts(buffered{Reader: events(t, snapshotEvents+1), end: nil, delay: 0})
	if !errors.Is(err, errSnapshotEvents) {
		t.Fatal("past the cap:", err)
	}
}

// The deadline holds when events keep coming, even if they're already buffered.
func TestCollectPortsDeadline(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		slow := buffered{Reader: events(t, snapshotEvents), end: nil, delay: 50 * time.Millisecond}

		_, err := collectPorts(slow)
		if !errors.Is(err, errSnapshotDeadline) || time.Since(start) != snapshotLimit {
			t.Fatalf("after %v: %v", time.Since(start), err)
		}
	})
}

// A guest that sends port events for ever fails the snapshot, which fails the boot.
func TestSnapshotPortsFlood(t *testing.T) {
	t.Chdir(t.TempDir())

	left, right := net.Pipe()
	host, hostErr := rpc.New(left, false)
	guest, guestErr := rpc.New(right, true)

	err := errors.Join(hostErr, guestErr)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = host.Close(); _ = guest.Close() })

	go func() {
		_ = guest.Serve(func(conn net.Conn, _ string, _ rpc.Request) error {
			for {
				err := rpc.Send(conn, rpc.Frame{Kind: "listening", Offset: 1, Data: nil})
				if err != nil {
					return errors.Join(err)
				}
			}
		})
	}()

	err = snapshotPorts(host)
	if !errors.Is(err, errSnapshotEvents) {
		t.Fatal(err)
	}
}
