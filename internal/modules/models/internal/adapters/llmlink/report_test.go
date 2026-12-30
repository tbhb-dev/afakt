// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmlink_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/models/internal/adapters/llmlink"
	"go.tbhb.dev/afakt/internal/platform/faults"
)

var (
	errNoSocket = errors.New("no socket")
	errNoAnswer = errors.New("no answer")
)

// A dial that the guest cancels says nothing about the server. The log then still
// has each new reason of the other dials, and none twice in a row.
func TestLogged(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var (
			logs       bytes.Buffer
			next, last error
		)

		near, far := net.Pipe()
		defer func() { _, _ = near.Close(), far.Close() }()

		dial := llmlink.Logged(slog.New(slog.NewTextHandler(&logs, nil)),
			func(context.Context) (net.Conn, error) {
				if next == nil {
					return near, nil
				}

				return nil, fmt.Errorf("dial: %w", next) // Each dial's error is a new one.
			})

		for range rapid.IntRange(1, 8).Draw(run, "dials") {
			next = rapid.SampledFrom([]error{nil, errNoSocket, errNoAnswer}).Draw(run, "reason")
			canceled := rapid.Bool().Draw(run, "canceled")
			// A dial that fails after its context has ended leaves no trace.
			want := ""
			if !canceled || next == nil {
				want, last = newReason(next, last), next
			}

			logs.Reset()

			err := dialWith(dial, canceled)
			if !errors.Is(err, next) || !strings.Contains(logs.String(), want) ||
				(want == "") != (logs.Len() == 0) {
				run.Fatalf("got %v and the log %q, want %v and %q", err, &logs, next, want)
			}
		}
	})
}

// newReason is what the log gets for a dial that ended with next, after one that
// ended with last.
func newReason(next, last error) string {
	if next == nil || errors.Is(next, last) {
		return ""
	}

	return next.Error()
}

// dialWith dials with a context that may have ended.
func dialWith(dial llmlink.Dial, canceled bool) error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if canceled {
		cancel()
	}

	_, err := dial(ctx)

	return errors.Join(err)
}

func TestTimeout(t *testing.T) {
	t.Parallel()

	var logs bytes.Buffer

	llmlink.Timeout(faults.LogReporter{Log: slog.New(slog.NewTextHandler(&logs, nil))})(t.Context())

	if strings.Count(logs.String(), "fault=server-hangs") != 1 {
		t.Errorf("a timeout was reported as %q, want one server-hangs fault", &logs)
	}
}
