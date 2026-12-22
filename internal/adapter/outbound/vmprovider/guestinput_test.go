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

const (
	blobName   = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	blobText   = `{"schemaVersion":2}`
	secretText = "host secret"
)

// cycle repeats data for ever and counts what was taken.
type cycle struct {
	data  []byte
	taken int
}

func (c *cycle) Read(p []byte) (int, error) {
	n := copy(p, c.data[c.taken%len(c.data):])
	c.taken += n

	return n, nil
}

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

func wire(t *testing.T, frames ...rpc.Frame) []byte {
	t.Helper()

	var data bytes.Buffer

	for _, frame := range frames {
		err := rpc.Send(&data, frame)
		if err != nil {
			t.Fatal(err)
		}
	}

	return data.Bytes()
}

func listening(t *testing.T) []byte {
	t.Helper()

	return wire(t, rpc.Frame{Kind: "listening", Offset: 29174, Data: nil})
}

func FuzzReadOutput(f *testing.F) {
	f.Fuzz(func(t *testing.T, data []byte) {
		var out, stderr bytes.Buffer

		exit, _ := readOutput(bytes.NewReader(data), &out, &stderr)

		if exit.Code != 0 && !bytes.Contains(data, []byte("exit")) {
			t.Fatalf("exit status %d without an exit frame", exit.Code)
		}

		if out.Len()+stderr.Len() > len(data) {
			t.Fatalf("wrote %d bytes from %d", out.Len()+stderr.Len(), len(data))
		}
	})
}

// Output has no bound of its own: the stream's deadline ends it.
func TestReadOutputEndlessStream(t *testing.T) {
	t.Parallel()

	frame := wire(t, rpc.Frame{Kind: "stdout", Data: []byte("y\n"), Offset: 0})
	stream := io.MultiReader(
		io.LimitReader(&cycle{data: frame, taken: 0}, int64(len(frame))*10000),
		buffered{Reader: strings.NewReader(""), end: os.ErrDeadlineExceeded, delay: 0},
	)

	_, err := readOutput(stream, io.Discard, io.Discard)
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal(err)
	}
}

// mirrorAssets holds one blob, beside a file that no request may reach.
func mirrorAssets(tb testing.TB) string {
	tb.Helper()

	dir := tb.TempDir()
	blobs := filepath.Join(dir, "oci/blobs/sha256")

	err := errors.Join(
		os.MkdirAll(blobs, 0o700),
		os.WriteFile(filepath.Join(blobs, blobName), []byte(blobText), privateFile),
		os.WriteFile(filepath.Join(dir, "secret"), []byte(secretText), privateFile),
	)
	if err != nil {
		tb.Fatal(err)
	}

	return dir
}

type exchange struct {
	io.Reader

	reply bytes.Buffer
}

func (e *exchange) Write(data []byte) (int, error) {
	return e.reply.Write(data) //nolint:wrapcheck // A buffer write doesn't fail.
}

func FuzzMirror(f *testing.F) {
	assets := mirrorAssets(f)

	f.Fuzz(func(t *testing.T, data []byte) {
		conn := &exchange{Reader: bytes.NewReader(data), reply: bytes.Buffer{}}

		err := serveMirror(conn, assets)
		reply := conn.reply.String()

		if strings.Contains(reply, secretText) || len(reply) > 512 {
			t.Fatalf("replied %q", reply)
		}

		if err == nil && !strings.HasPrefix(reply, "HTTP/1.1 200 OK\r\n") {
			t.Fatalf("accepted a request and replied %q", reply)
		}
	})
}

func TestMirror(t *testing.T) {
	t.Parallel()

	assets := mirrorAssets(t)

	for _, test := range []struct {
		method, path, want string
	}{
		{"GET", "/v2/", "{}"},
		{"GET", "/v2/library/go/manifests/sha256:" + blobName, blobText},
		{"HEAD", "/v2/library/go/blobs/sha256:" + blobName, "Content-Length: 19\r\n\r\n"},
	} {
		conn := &exchange{
			Reader: strings.NewReader(test.method + " " + test.path + " HTTP/1.1\r\n\r\n"),
			reply:  bytes.Buffer{},
		}

		err := serveMirror(conn, assets)
		if err != nil || !strings.HasSuffix(conn.reply.String(), test.want) {
			t.Fatalf("%s %s: %q, %v", test.method, test.path, conn.reply.String(), err)
		}
	}
}

func TestMirrorEndlessRequest(t *testing.T) {
	t.Parallel()

	source := &cycle{data: []byte("x"), taken: 0}
	request := io.MultiReader(strings.NewReader("GET /v2/ HTTP/1.1\r\nA: "), source)
	conn := &exchange{Reader: request, reply: bytes.Buffer{}}

	err := serveMirror(conn, t.TempDir())
	if err == nil || source.taken > headerLimit || conn.reply.Len() != 0 {
		t.Fatalf("took %d bytes, replied %q: %v", source.taken, conn.reply.String(), err)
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

	event := listening(t)
	full := io.LimitReader(&cycle{data: event, taken: 0}, int64(len(event))*snapshotEvents)

	ports, err := collectPorts(buffered{Reader: full, end: os.ErrDeadlineExceeded, delay: 0})
	if err != nil || bytes.Count(ports, []byte("\n")) != snapshotEvents {
		t.Fatalf("at the cap: %q, %v", ports, err)
	}

	source := &cycle{data: event, taken: 0}

	_, err = collectPorts(buffered{Reader: source, end: nil, delay: 0})
	if !errors.Is(err, errSnapshotEvents) || source.taken != len(event)*(snapshotEvents+1) {
		t.Fatalf("past the cap: took %d bytes, %v", source.taken, err)
	}
}

// The deadline holds when events keep coming, even if they're already buffered.
func TestCollectPortsDeadline(t *testing.T) {
	t.Parallel()

	event := listening(t)

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		_, err := collectPorts(buffered{
			Reader: &cycle{data: event, taken: 0}, end: nil, delay: 50 * time.Millisecond,
		})
		if !errors.Is(err, errSnapshotDeadline) || time.Since(start) < snapshotLimit ||
			time.Since(start) > snapshotLimit+time.Second {
			t.Fatalf("buffered events after %v: %v", time.Since(start), err)
		}
	})

	synctest.Test(t, func(t *testing.T) {
		host, guest := net.Pipe()
		done := make(chan struct{})

		// The bubble ends only after the sender has seen the closed pipe.
		defer func() { _ = host.Close(); <-done }()

		go func() {
			defer close(done)
			defer func() { _ = guest.Close() }()

			for {
				time.Sleep(snapshotQuiet * 3 / 4)

				_, err := guest.Write(event)
				if err != nil {
					return
				}
			}
		}()

		start := time.Now()

		_, err := collectPorts(host)
		if !errors.Is(err, errSnapshotDeadline) || time.Since(start) != snapshotLimit {
			t.Fatalf("sent events after %v: %v", time.Since(start), err)
		}
	})
}

// A guest that sends port events for ever fails the snapshot, which fails the boot.
func TestSnapshotPortsFlood(t *testing.T) {
	t.Chdir(t.TempDir())

	left, right := net.Pipe()

	host, err := rpc.New(left, false)
	if err != nil {
		t.Fatal(err)
	}

	guest, err := rpc.New(right, true)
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

	_, err = os.Stat("internal")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal("wrote a port list", err)
	}
}
