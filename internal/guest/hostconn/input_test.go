// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package hostconn_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/guest/hostconn"
	"go.tbhb.dev/afakt/internal/guest/tasklog"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

// reporter is a process that lists its input, the end as $, and the sizes. It's
// busy with the first size until release closes.
type reporter struct {
	strings.Builder

	release, exit chan struct{}
}

func (r *reporter) ExitCode(ctx context.Context) (*int, error) {
	select {
	case <-r.exit:
	case <-ctx.Done():
	}

	return new(int), ctx.Err()
}

func (r *reporter) CloseWrite() error { return r.WriteByte('$') } //nolint:wrapcheck // test

func (r *reporter) Resize(_ context.Context, width, height uint32) error {
	<-r.release
	_, _ = fmt.Fprintf(r, "[%d %d]", width, height)

	return errors.ErrUnsupported // The input goes on.
}

// The process gets what comes before a frame that breaks the format. Then the
// guest resets the input stream, and the output still ends with the status.
func TestInputFrames(t *testing.T) {
	t.Parallel()

	const input, end = "\x00\x00\x01a", "\xff\x00\x01\x00"

	size := func(width int) string {
		return fmt.Sprintf("\x04\x00\x1a"+`{"width":%5d,"height":8}`, width)
	}

	for name, test := range map[string]struct{ first, rest, calls string }{
		"output":      {input, "\x01\x00\x01a", "a"},
		"too long":    {"\x00\x80\x01", "", ""},
		"late input":  {end, input, "$"},
		"second end":  {input + end, size(9) + end, "a$[9 8]"},
		"no size":     {"\x04\x00\x02{]", "", ""},
		"wide window": {size(65_536), "", ""},
		// Only the newest size waits for the first one, and the input for both.
		"sizes": {size(1), size(2) + size(3) + input + size(0), "[1 8][3 8]a"},
	} {
		synctest.Test(t, func(t *testing.T) {
			if calls := sendFrames(t, test.first, test.rest); calls != test.calls {
				t.Errorf("%s: got %q, want %q", name, calls, test.calls)
			}
		})
	}
}

// sendFrames is a host that sends the rest once the process is busy with the
// first. It returns the calls that the process got.
func sendFrames(t *testing.T, first, rest string) string {
	t.Helper()

	log, err := tasklog.Create(t.TempDir(), "a")
	if err != nil || log == nil {
		panic(err)
	}

	output, _ := log.Attach(0)

	process := &reporter{strings.Builder{}, make(chan struct{}), make(chan struct{})}
	session, _ := dial(t, func(writer http.ResponseWriter, request *http.Request) {
		switch request.Header.Get("Afakt-Tunnel") {
		case "":
			echo(writer, request)
		case "out":
			_ = http.NewResponseController(writer).Flush()
			_, _ = io.Copy(io.Discard, request.Body)
		case "in":
			for _, frames := range []string{first, rest} {
				_, _ = io.WriteString(writer, frames)
				_ = http.NewResponseController(writer).Flush()

				synctest.Wait()
			}

			close(process.release)
			<-request.Context().Done()
			close(process.exit)
			log.Close()
		}
	})

	tunnel := guestv1.ExecTunnel{Id: "out", InputId: "in", Offset: nil}

	task := &hostconn.Task{Process: process, Output: output}

	err = session.ServeExec(t.Context(), "a", tunnel, task)
	if !errors.Is(err, shared.ErrMalformed) {
		t.Error("want ErrMalformed:", err)
	}

	return process.String()
}
