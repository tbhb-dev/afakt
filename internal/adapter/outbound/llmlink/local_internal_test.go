// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/llm"
	"go.tbhb.dev/afakt/internal/support/faults"
)

var errUnknown = errors.New("the system can't say")

// leaveSocket makes a socket at path that nobody listens on.
func leaveSocket(t *testing.T, path string) {
	t.Helper()

	left := probeListener(t, path)
	left.SetUnlinkOnClose(false)

	err := left.Close()
	if err != nil {
		t.Fatal(err)
	}
}

// The client refuses each of these before it sends a byte, and changes nothing.
func TestRefusedSockets(t *testing.T) {
	t.Parallel()

	if errNoSocket.Error() != "link.sock or its folder is missing" {
		t.Fatalf("errNoSocket = %q", errNoSocket)
	}

	const socketName = "link.sock"

	for name, test := range map[string]struct {
		path   string
		change func(socket *serverSocket)
		reason error
	}{
		"no folder":          {"none/link.sock", nil, errNoSocket},
		"link to the folder": {"folder/link.sock", nil, errFolder},
		"open folder": {socketName, func(socket *serverSocket) {
			_ = os.Chmod(filepath.Dir(socket.path), 0o755) //nolint:gosec // The client has to refuse it.
		}, errFolder},
		"no socket":          {"none", nil, errNoSocket},
		"plain file":         {"file", nil, errSocket},
		"link to the socket": {"link", nil, errSocket},
		"another owner":      {socketName, func(socket *serverSocket) { socket.uid++ }, errSocket},
		"no server":          {"left", nil, errNoAnswer},
		"another user's server": {socketName, func(socket *serverSocket) {
			socket.peerUID = func(uintptr) (int, error) { return socket.uid + 1, nil }
		}, errPeer},
		"unknown user's server": {socketName, func(socket *serverSocket) {
			socket.peerUID = func(uintptr) (int, error) { return socket.uid, errUnknown }
		}, errPeer},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			folder, listener := refusedPaths(t)

			var logs bytes.Buffer

			socket := newServerSocket(
				slog.New(slog.NewTextHandler(&logs, nil)),
				filepath.Join(folder, test.path),
			)
			if test.change != nil {
				test.change(socket)
			}

			err := refusal(t, socket, listener)
			if !errors.Is(err, test.reason) || !errors.Is(err, llm.ErrModelServerUnreachable) {
				t.Errorf("got %v, want %v", err, test.reason)
			}

			if !strings.Contains(logs.String(), test.reason.Error()) ||
				strings.Contains(logs.String(), folder) {
				t.Errorf("got the log %q, want %q without the path", &logs, test.reason)
			}
		})
	}
}

// refusedPaths makes a folder with a server on link.sock, and beside it one of each
// other thing that a path can lead to.
func refusedPaths(t *testing.T) (string, net.Listener) {
	t.Helper()

	folder := probeFolder(t)
	link := filepath.Join(folder, "link.sock")
	listener := probeListener(t, link)

	leaveSocket(t, folder+"/left")

	err := errors.Join(os.Symlink(folder, folder+"/folder"),
		os.Symlink(link, folder+"/link"), os.WriteFile(folder+"/file", nil, 0o600))
	if err != nil {
		t.Fatal(err)
	}

	return folder, listener
}

// refusal sends a request through socket, and returns the error. It wants no byte of
// the request at listener, and the folder's mode as it was.
func refusal(t *testing.T, socket *serverSocket, listener net.Listener) error {
	t.Helper()

	received := make(chan int, 1)

	go func() {
		defer close(received)

		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			// A client that sends something would wait for an answer.
			_ = conn.SetReadDeadline(time.Now().Add(time.Second))
			sent, _ := io.ReadAll(conn)
			_ = conn.Close()

			received <- len(sent)
		}
	}()

	folder := filepath.Dir(socket.path)
	before := mode(folder)
	client := New(socket.dial, "workload-1", "claude-code:try", func(context.Context) {})

	_, body, refused := client.Send(
		t.Context(),
		"llm.afakt.internal",
		strings.NewReader("GET / HTTP/1.1\r\n\r\n"),
	)
	if body != nil {
		_ = body.Close()
	}

	if after := mode(folder); after != before {
		t.Errorf("the folder was %q and is %q", before, after)
	}

	// This connection comes after any that the client made, and sends one byte.
	conn, err := new(net.Dialer).DialContext(t.Context(), "unix", listener.Addr().String())
	if conn == nil {
		t.Fatal(err)

		return nil // For the nil analyzer.
	}

	_, err = conn.Write([]byte{0})

	err = errors.Join(err, conn.Close())
	if err != nil {
		t.Fatal(err)
	}

	total := <-received
	for total == 0 {
		total += <-received
	}

	if total != 1 {
		t.Errorf("the server got %d bytes of the request", total)
	}

	return refused
}

// mode returns the mode of the file at path, or "" if there's none.
func mode(path string) string {
	info, err := os.Lstat(path)
	if err != nil {
		return ""
	}

	return info.Mode().String()
}

// Each dial checks the folder again. A folder that others can open after the first request stops
// the next one, and the request after it goes through once the folder is private again.
func TestFolderOpensLater(t *testing.T) {
	t.Parallel()

	folder := probeFolder(t)
	path := filepath.Join(folder, "link.sock")
	listener := probeListener(t, path)

	go func() {
		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			_, _ = io.Copy(io.Discard, conn)
			_ = conn.Close()
		}
	}()

	socket := newServerSocket(slog.New(slog.DiscardHandler), path)

	for _, step := range []struct {
		mode os.FileMode
		want error
	}{{0o700, nil}, {0o755, errFolder}, {0o700, nil}} {
		err := os.Chmod(folder, step.mode)
		if err != nil {
			t.Fatal(err)
		}

		err = dialOnce(t.Context(), socket, false)
		if !errors.Is(err, step.want) {
			t.Errorf("folder mode %v: got %v, want %v", step.mode, err, step.want)
		}
	}
}

// The client logs through the logger that it got, and its timeout report names a hanging server.
func TestLocalLogs(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	log := slog.New(slog.NewTextHandler(&logs, nil))
	path := filepath.Join(probeFolder(t), "link.sock")
	client := NewLocal(log, path, "workload-1", "claude-code:try")

	request := strings.NewReader("GET / HTTP/1.1\r\n\r\n")
	_, body, _ := client.Send(t.Context(), "llm.afakt.internal", request)

	if body != nil {
		_ = body.Close()
	}

	if !strings.Contains(logs.String(), errNoSocket.Error()) {
		t.Errorf("the warning didn't go to the logger: %q", &logs)
	}

	logs.Reset()
	Timeout(faults.LogReporter{Log: log})(t.Context())

	if strings.Count(logs.String(), "fault=server-hangs") != 1 {
		t.Errorf("a timeout was reported as %q, want one server-hangs fault", &logs)
	}
}

// A dial that the guest cancels says nothing about the server. The log then still
// has each new reason of the other dials, and none twice in a row.
func TestCanceledDials(t *testing.T) {
	t.Parallel()

	path := filepath.Join(probeFolder(t), "link.sock")
	listener := probeListener(t, path)
	leaveSocket(t, path+".left")

	go func() {
		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			// Not before the client's end, because macOS then can't say who the peer is.
			_, _ = io.Copy(io.Discard, conn)
			_ = conn.Close()
		}
	}()

	reasons := map[string]error{path: nil, path + ".none": errNoSocket, path + ".left": errNoAnswer}

	rapid.Check(t, func(run *rapid.T) {
		var (
			logs bytes.Buffer
			last error
		)

		socket := newServerSocket(slog.New(slog.NewTextHandler(&logs, nil)), path)

		for range rapid.IntRange(1, 8).Draw(run, "dials") {
			socket.path = rapid.SampledFrom(slices.Sorted(maps.Keys(reasons))).Draw(run, "path")
			canceled := rapid.Bool().Draw(run, "canceled")
			want, line := reasons[socket.path], ""

			switch {
			case canceled:
				want = context.Canceled
			case want != nil && !errors.Is(want, last):
				line = want.Error()

				fallthrough
			default:
				last = want
			}

			logs.Reset()

			err := dialOnce(t.Context(), socket, canceled)
			if !errors.Is(err, want) || !strings.Contains(logs.String(), line) ||
				(line == "") != (logs.Len() == 0) {
				run.Fatalf("got %v and the log %q, want %v and %q", err, &logs, want, line)
			}
		}
	})
}

// dialOnce dials with a context that may have ended, and returns the error. If it
// connects, it waits until the server has taken the connection. Otherwise a slow
// server's queue fills up, and the system refuses the next dial.
func dialOnce(ctx context.Context, socket *serverSocket, canceled bool) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if canceled {
		cancel()
	}

	conn, err := socket.dial(ctx)
	if err != nil {
		return err
	}

	// The server closes its end after this one, and only once it has accepted it.
	if half, ok := conn.(*net.UnixConn); ok {
		_ = half.CloseWrite() // Fails only if the server has closed already.
	}

	_, err = io.Copy(io.Discard, conn)

	return errors.Join(err, conn.Close())
}
