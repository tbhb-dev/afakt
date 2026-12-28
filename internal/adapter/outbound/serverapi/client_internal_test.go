// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/driver/files"
	"go.tbhb.dev/afakt/internal/support/errs"
)

const (
	madeUp = "made-up-value-3d17"
	record = `{"id":"secret_1","name":"claude","type":"token","state":"ready","version":1,` +
		`"revision":1,"expiry":"none","created_at":"2026-12-24T00:00:00Z"}`
	profile    = `{"ref":"claude-code:primary","state":"unavailable","revision":7}`
	unreached  = "server-unreachable: No afakt server answers on this computer. "
	distrusted = "server-not-trusted: "
	latestTag  = "latest"
)

var errStop = errors.New("the test ends the call")

// serve gives each connection to answer, and returns a client for its socket.
func serve(t *testing.T, answer func(net.Conn)) (*Client, string) {
	t.Helper()

	dir, err := os.MkdirTemp("/tmp", "afakt-") //nolint:usetesting // Short socket path.
	requireOK(t, err)
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: dir + "/s", Net: "unix"})
	requireOK(t, err)
	t.Cleanup(func() { _ = errors.Join(listener.Close(), os.RemoveAll(dir)) })

	go func() {
		for conn, err := listener.Accept(); err == nil; conn, err = listener.Accept() {
			answer(conn)

			_ = conn.Close()
		}
	}()

	return at(dir + "/s"), dir + "/s"
}

func at(path string) *Client { return New("dev", func() (string, error) { return path, nil }) }

// reply answers one request, and returns its first line and its body.
func reply(conn net.Conn, status int, body string) string {
	request, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return err.Error()
	}

	asked, _ := io.ReadAll(request.Body)
	_, _ = fmt.Fprintf(conn, "HTTP/1.1 %d Text\r\nLocation: /other\r\nContent-Length: %d\r\n\r\n%s",
		status, len(body), body)

	return request.Method + " " + request.RequestURI + " " + string(asked)
}

func create(t *testing.T, client *Client) error {
	t.Helper()

	created, err := client.CreateSecret(t.Context(), "claude", "token", []byte(madeUp), false)
	if err == nil && created.Id != "secret_1" {
		t.Errorf("got %v, want the record", created)
	}

	return err
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// requireCode wants the start of a code and its text, and more of the text after it.
func requireCode(t *testing.T, err error, start, more string) {
	t.Helper()

	failure, ok := errors.AsType[*errs.CodeError](err)
	if !ok || !strings.HasPrefix(failure.Code+": "+failure.Message, start) ||
		!strings.Contains(failure.Message, more) || strings.Contains(failure.Message, madeUp) {
		t.Errorf("got %#v, want %q and %q without the value", err, start, more)
	}
}

func TestCalls(t *testing.T) {
	t.Parallel()

	const saved = `POST /api/v1/secrets {"name":"claude","skip_check":false,"type":"token","value":"`

	calls := [][2]string{
		{"GET /api/v1/secrets ", `{"secrets":[` + record + `]}`},
		{
			`POST /api/v1/secrets?dry_run=true {"name":"claude","skip_check":true,"type":"token"}`,
			`{"tool":"/bin/claude"}`,
		},
		{saved + base64.StdEncoding.EncodeToString([]byte(madeUp)) + `"}`, record},
		{"GET /api/v1/llm-profiles ", `{"profiles":[` + profile + `]}`},
		{
			`POST /api/v1/llm-profiles {"name":"primary","provider":"claude-code","secret_id":"secret_1"}`,
			profile,
		},
		{"GET /api/v1/llm-profiles/claude-code:primary%2F%3F ", profile},
	}
	requests := make(chan string, len(calls))
	client, _ := serve(t, func(conn net.Conn) {
		requests <- reply(conn, http.StatusOK, calls[len(requests)][1])
	})

	ctx := t.Context()
	secrets, failed := client.Secrets(ctx)
	tool, err := client.PrepareSecret(ctx, "claude", "token", true)
	failed = errors.Join(failed, err, create(t, client))
	profiles, err := client.LLMProfiles(ctx)
	failed = errors.Join(failed, err)
	created, err := client.CreateLLMProfile(ctx, "claude-code", "primary", "secret_1")
	failed = errors.Join(failed, err)
	viewed, err := client.ViewLLMProfile(ctx, "claude-code:primary/?")
	requireOK(t, errors.Join(failed, err))

	got := fmt.Sprintf("%d secret, %s, %d profile, %s, %s, %d",
		len(secrets), tool, len(profiles), created.Ref, viewed.State, viewed.Revision)
	if got != "1 secret, /bin/claude, 1 profile, claude-code:primary, unavailable, 7" {
		t.Errorf("got %q", got)
	}

	for _, call := range calls {
		if got := <-requests; got != call[0] {
			t.Errorf("got the request %q, want %q", got, call[0])
		}
	}
}

// Only the digest that the server checked counts. For a digest, that's the same one.
func TestPullImage(t *testing.T) {
	t.Parallel()

	signed, other := "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)

	for _, test := range []struct{ asked, answered, want string }{
		{latestTag, signed, signed},
		{signed, signed, signed},
		{signed, other, ""},
		{latestTag, latestTag, ""},
		{latestTag, signed + "/..", ""},
		{latestTag, "", ""},
	} {
		requests := make(chan string, 1)
		client, _ := serve(t, func(conn net.Conn) {
			requests <- reply(conn, http.StatusOK, fmt.Sprintf(`{"digest":%q}`, test.answered))
		})

		got, err := client.PullImage(t.Context(), test.asked)
		if got != test.want || (err == nil) != (test.want != "") {
			t.Errorf("%s: got %q for the answer %q: %v", test.asked, got, test.answered, err)
		}

		if err != nil {
			requireCode(t, err, "server-error: ", "without the digest")
		}

		want := fmt.Sprintf("POST /api/v1/image-pulls {\"reference\":%q}", test.asked)
		if request := <-requests; request != want {
			t.Errorf("got the request %q, want %q", request, want)
		}
	}
}

func TestErrorAnswers(t *testing.T) {
	t.Parallel()

	const failed, unreadable = http.StatusBadGateway, "server-error: "

	const field = `,"errors":[{"field":"secret_id"}]}`

	for _, test := range []struct {
		status            int
		body, start, more string
	}{
		{failed, `{"code":"no-route","detail":"none","status":502}`, "no-route: none", ""},
		{failed, `{"code":"timeout","detail":"a\u001b[2J\nb\u009bc"}`, "timeout: a [2J b c", ""},
		{failed, `{"code":"profile-not-found"}`, "profile-not-found: . Name", ":primary"},
		{failed, `{"code":"invalid-request"` + field, "invalid-request: . Give", "secret_"},
		{failed, "<p>" + madeUp, unreadable, "status 502"},
		{failed, `{"detail":"` + madeUp + `"}`, unreadable, "status 502"},
		{http.StatusTemporaryRedirect, "", unreadable, "status 307"},
		{http.StatusOK, `{"` + madeUp + `":1}`, unreadable, "status 200"},
		{http.StatusOK, strings.Repeat(" ", maxAnswer) + record, unreadable, "status 200"},
	} {
		client, _ := serve(t, func(conn net.Conn) { reply(conn, test.status, test.body) })
		requireCode(t, create(t, client), test.start, test.more)
	}
}

func TestSocketPath(t *testing.T) {
	t.Parallel()

	connected := make(chan struct{}, 1)
	client, path := serve(t, func(net.Conn) { connected <- struct{}{} })
	requireOK(t, os.Symlink(path, path+"-link"))
	requireOK(t, os.WriteFile(path+"-file", nil, 0o600))

	left, err := net.ListenUnix("unix", &net.UnixAddr{Name: path + "-left", Net: "unix"})
	requireOK(t, err)
	left.SetUnlinkOnClose(false)
	requireOK(t, left.Close())

	for path, want := range map[string][2]string{
		"":             {unreached, "server.socket"},
		path + "-none": {unreached, "in another terminal: afakt server start"},
		path + "-left": {unreached, ""},
		"s":            {distrusted, "absolute"},
		path + "-file": {distrusted, "isn't a socket"},
		path + "-link": {distrusted, "a link"},
	} {
		requireCode(t, create(t, at(path)), want[0], want[1])
	}

	// A system that can't tell the user has no trusted server.
	_, err = files.SocketOwner(path, func(os.FileInfo) (int, bool) { return client.uid, false })
	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("got %v for an unknown owner, want %v", err, errors.ErrUnsupported)
	}

	client.uid++
	requireCode(t, create(t, client), distrusted, "another user")

	err = create(t, New("dev", func() (string, error) { return "", errStop }))
	if !errors.Is(err, errStop) || len(connected) > 0 {
		t.Errorf("got %v and %d connections, want the configuration's error", err, len(connected))
	}
}

func TestPeer(t *testing.T) {
	t.Parallel()

	for others, unknown := range map[int]error{1: nil, 0: errStop} {
		received := make(chan int, 1)
		client, _ := serve(t, func(conn net.Conn) {
			sent, _ := io.ReadAll(conn)
			received <- len(sent)
		})
		client.peerUID = func(uintptr) (int, error) { return client.uid + others, unknown }

		requireCode(t, create(t, client), distrusted, "doesn't run as your user")

		if <-received > 0 {
			t.Error("the server got a part of the request")
		}
	}
}

func TestInterruptions(t *testing.T) {
	t.Parallel()

	for _, start := range []string{"", "HTTP/1.1 200 OK\r\nContent-Length: 9\r\n\r\n{"} {
		client, _ := serve(t, func(conn net.Conn) {
			_, _ = http.ReadRequest(bufio.NewReader(conn))
			_, _ = io.WriteString(conn, start)
		})
		requireCode(t, create(t, client), "server-stopped: ", "afakt server start")
	}

	// This server never answers, and sees that the client leaves.
	ctx, cancel := context.WithCancelCause(t.Context())
	client, _ := serve(t, func(conn net.Conn) {
		_, _ = http.ReadRequest(bufio.NewReader(conn))

		cancel(errStop)

		_, _ = io.Copy(io.Discard, conn)
	})

	_, err := client.Secrets(ctx)
	if !errors.Is(err, errStop) {
		t.Errorf("got %v, want the cause", err)
	}

	short := call{http.MethodGet, "/", nil, 50 * time.Millisecond, maxAnswer, false}
	requireCode(t, client.do(t.Context(), short, nil), "server-timeout: ", "")

	short.saves = true
	requireCode(t, client.do(t.Context(), short, nil), "server-timeout: ", "may have saved")
}

// Once the server has a request that saves something, only its answer says what
// happened. The client says so, and never sends the request again.
func TestLostAnswer(t *testing.T) {
	t.Parallel()

	received := make(chan string, 9)
	client, _ := serve(t, func(conn net.Conn) {
		request, err := http.ReadRequest(bufio.NewReader(conn))
		if err == nil {
			received <- request.Method
		}
	})

	_, err := client.CreateLLMProfile(t.Context(), "claude-code", "primary", "secret_1")
	for _, err := range []error{err, create(t, client)} {
		requireCode(t, err, "server-stopped: ", "It may have saved your request. Start it in "+
			"another terminal: afakt server start. Then run this command again.")
	}

	_, err = client.PrepareSecret(t.Context(), "claude", "token", false)
	if err == nil || strings.Contains(err.Error(), "saved") || len(received) != 3 {
		t.Errorf("got %v after %d requests, want 3 and no word of saving", err, len(received))
	}
}

// A server that never answers ends the request for a profile after 45 seconds, and the
// one for a download a minute after the server's own 30.
func TestSilentProfile(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		client, begin := at(""), time.Now()
		client.open = func(context.Context) (net.Conn, error) {
			near, far := net.Pipe()

			go func() { _, _ = io.Copy(io.Discard, far) }()

			return near, nil
		}

		_, err := client.ViewLLMProfile(t.Context(), "claude-code:primary")
		requireCode(t, err, "server-timeout: ", "")

		if took := time.Since(begin); took != 45*time.Second {
			t.Errorf("it took %s", took)
		}

		begin = time.Now()
		_, err = client.PullImage(t.Context(), latestTag)
		requireCode(t, err, "server-timeout: ", "")

		if took := time.Since(begin); took != 31*time.Minute {
			t.Errorf("the download took %s", took)
		}
	})
}
