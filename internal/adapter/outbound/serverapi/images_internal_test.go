// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

var digest = "sha256:" + strings.Repeat("a", 64)

// The answer has to be a digest, and the one that was asked for if it was one.
func TestPullImage(t *testing.T) {
	t.Parallel()

	other := "sha256:" + strings.Repeat("b", 64)

	for _, test := range []struct{ reference, answer, want string }{
		{"latest", digest, ""},
		{digest, digest, ""},
		{digest, other, "server-error: "},
		{"latest", "", "server-error: "},
		{"latest", digest[:70], "server-error: "},
		{"latest", digest + "0", "server-error: "},
		{"latest", strings.ToUpper(digest), "server-error: "},
		{"latest", "latest", "server-error: "},
	} {
		asked := make(chan string, 1)
		client, _ := serve(t, func(conn net.Conn) {
			asked <- reply(conn, http.StatusOK, `{"digest":"`+test.answer+`"}`)
		})

		returned := test.answer

		got, err := client.PullImage(t.Context(), test.reference)
		if test.want != "" {
			requireCode(t, err, test.want, "")
			returned = ""
		}

		sent := <-asked
		if got != returned || (test.want == "") != (err == nil) ||
			sent != `POST /api/v1/image-pulls {"reference":"`+test.reference+`"}` {
			t.Errorf("%s answered %q: got %q, %v after %s", test.reference, test.answer, got, err, sent)
		}
	}
}

// The client waits out the server's 30 minutes, and gives up a minute later.
func TestSlowPull(t *testing.T) {
	t.Parallel()

	for takes, want := range map[time.Duration]time.Duration{
		30 * time.Minute: 30 * time.Minute, time.Hour: 31 * time.Minute,
	} {
		synctest.Test(t, func(t *testing.T) {
			client, begin := at(""), time.Now()
			client.open = func(context.Context) (net.Conn, error) {
				near, far := net.Pipe()

				go func() {
					time.Sleep(takes)
					reply(far, http.StatusOK, `{"digest":"`+digest+`"}`)
				}()

				return near, nil
			}

			got, err := client.PullImage(t.Context(), "latest")
			if took := time.Since(begin); took != want || (got == digest) != (takes < time.Hour) {
				t.Errorf("after %s: %q, %v, want it after %s", took, got, err, want)
			}

			if takes >= time.Hour {
				requireCode(t, err, "server-timeout: ", "")
				time.Sleep(takes) // The answer finds nobody, and ends.
			}
		})
	}
}

// Ctrl+C while the server downloads stays an interruption.
func TestCancelledPull(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	client, _ := serve(t, func(conn net.Conn) {
		cancel()

		_, _ = io.Copy(io.Discard, conn)
	})

	_, err := client.PullImage(ctx, "latest")
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}
