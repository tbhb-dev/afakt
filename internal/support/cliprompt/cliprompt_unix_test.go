// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package cliprompt_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"go.tbhb.dev/afakt/internal/support/cliprompt"
)

var errTestCause = errors.New("test cause")

type syncBuf struct {
	lock  sync.Mutex
	buf   bytes.Buffer
	ready chan struct{}
	sent  bool
}

func (b *syncBuf) Write(data []byte) (int, error) {
	b.lock.Lock()
	written, err := b.buf.Write(data)

	if !b.sent && bytes.Contains(b.buf.Bytes(), []byte("Token: ")) {
		close(b.ready)
		b.sent = true
	}

	b.lock.Unlock()

	return written, err //nolint:wrapcheck // Test helper mirrors bytes.Buffer.
}

func openPTY(t *testing.T) (*os.File, *os.File, *term.State, *syncBuf) {
	t.Helper()

	master, slave, err := pty.Open()
	if err != nil {
		t.Fatalf("open pty: %v", err)
	}

	before, err := term.GetState(int(slave.Fd()))
	if err != nil {
		t.Fatalf("get state: %v", err)
	}

	out := &syncBuf{sync.Mutex{}, bytes.Buffer{}, make(chan struct{}), false}
	done := make(chan struct{})

	go func() {
		defer close(done)

		_, _ = io.Copy(out, master)
	}()

	t.Cleanup(func() {
		_ = slave.Close()
		_ = master.Close()

		<-done
	})

	return master, slave, before, out
}

func checkPTY(t *testing.T, slave *os.File, before *term.State, out *syncBuf, leak string) {
	t.Helper()

	termFD := int(slave.Fd())

	after, err := term.GetState(termFD)
	if err != nil || after == nil || before == nil || *after != *before {
		t.Fatalf("state mismatch: err=%v", err)
	}

	var fds unix.FdSet

	fds.Set(termFD)

	count, err := unix.Select(termFD+1, &fds, nil, nil, new(unix.Timeval))
	if err != nil || count > 0 {
		t.Fatalf("leftover input: count=%d err=%v", count, err)
	}

	out.lock.Lock()
	text := out.buf.String()
	out.lock.Unlock()

	if leak != "" && strings.Contains(text, leak) {
		t.Fatal("output leaked secret")
	}
}

func TestSecret(t *testing.T) {
	t.Parallel()

	big := strings.Repeat("a", 32<<10)
	for _, testCase := range []struct {
		name, in, want, leak string
		wantErr              error
	}{
		{"multiline", "x\ny\r\n\x04", "xy", "xy", nil},
		{"32KiB", big + "\x04", big, strings.Repeat("a", 16), nil},
		{"overflow", big + "z\x04", "", "z", cliprompt.ErrTooLong},
		{"backspace", "\r\n\x01abx\x7fc\x04", "abc", "abc", nil},
		{"ctrl-c", "sec\x03", "", "sec", cliprompt.ErrCanceled},
		{"ctrl-d-empty", "\x04", "", "", cliprompt.ErrCanceled},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			master, slave, before, out := openPTY(t)
			done := make(chan error, 1)

			go func() {
				<-out.ready

				_, err := io.WriteString(master, testCase.in)
				done <- err
			}()

			got, err := cliprompt.New(slave, slave, true).Secret(t.Context(), "Token: ")
			if <-done != nil || !errors.Is(err, testCase.wantErr) || string(got) != testCase.want {
				t.Fatalf("got=%q err=%v want=%q %v", got, err, testCase.want, testCase.wantErr)
			}

			checkPTY(t, slave, before, out, testCase.leak)
		})
	}
}

func TestSecretCancelAndPipe(t *testing.T) {
	t.Parallel()

	_, slave, before, out := openPTY(t)
	ctx, cancel := context.WithCancelCause(t.Context())
	timer := time.AfterFunc(40*time.Millisecond, func() { cancel(errTestCause) })

	defer timer.Stop()

	_, err := cliprompt.New(slave, slave, true).Secret(ctx, "Token: ")
	if !errors.Is(err, errTestCause) {
		t.Fatalf("err=%v want %v", err, errTestCause)
	}

	checkPTY(t, slave, before, out, "")

	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}

	defer func() { _ = reader.Close(); _ = writer.Close() }()

	_, err = cliprompt.New(reader, &bytes.Buffer{}, true).Secret(t.Context(), "T: ")
	if !errors.Is(err, cliprompt.ErrInteractiveRequired) {
		t.Fatalf("pipe err=%v", err)
	}
}
