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
	"time"

	"go.tbhb.dev/afakt/internal/support/errs"
)

const (
	madeUp = "made-up-value-3d17"
	record = `{"id":"secret_1","name":"claude","type":"token","state":"ready","version":1,` +
		`"revision":1,"expiry":"none","created_at":"2026-12-24T00:00:00Z"}`
	profile = `{"id":"llm_profile_1","provider":"claude-code","name":"primary",` +
		`"ref":"claude-code:primary","secret_id":"secret_1","secret_name":"claude","revision":7,` +
		`"state":"unavailable","state_reason":"secret-store-locked",` +
		`"created_at":"2026-12-24T00:00:00Z","updated_at":"2026-12-24T00:00:00Z"}`
	unreached  = "server-unreachable: No afakt server answers on this computer. "
	distrusted = "server-not-trusted: "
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

func at(path string) *Client { return New(func() (string, error) { return path, nil }) }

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

// callAll sends one request with each method, and returns what it got.
func callAll(t *testing.T, client *Client) string {
	t.Helper()

	secrets, err := client.Secrets(t.Context())
	requireOK(t, err)
	tool, err := client.PrepareSecret(t.Context(), "claude", "token", true)
	requireOK(t, err)
	requireOK(t, create(t, client))
	profiles, err := client.LLMProfiles(t.Context())
	requireOK(t, err)
	created, err := client.CreateLLMProfile(t.Context(), "claude-code", "primary", "secret_1")
	requireOK(t, err)
	viewed, err := client.ViewLLMProfile(t.Context(), "claude-code:primary/?")
	requireOK(t, err)

	return fmt.Sprintf("%d secret, %s, %d profile, %s, %s, %d",
		len(secrets), tool, len(profiles), created.Ref, viewed.State, viewed.Revision)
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

	want := "1 secret, /bin/claude, 1 profile, claude-code:primary, unavailable, 7"
	if got := callAll(t, client); got != want {
		t.Errorf("got %q, want %q", got, want)
	}

	for _, call := range calls {
		if got := <-requests; got != call[0] {
			t.Errorf("got the request %q, want %q", got, call[0])
		}
	}
}

func TestErrorAnswers(t *testing.T) {
	t.Parallel()

	const failed, unreadable = http.StatusBadGateway, "server-error: "

	for _, test := range []struct {
		status            int
		body, start, more string
	}{
		{failed, `{"code":"no-route","detail":"none","status":502}`, "no-route: none", ""},
		{failed, `{"code":"timeout","detail":"a\u001b[2J\nb\u009bc"}`, "timeout: a [2J b c", ""},
		{failed, `{"code":"profile-not-found","detail":"no"}`, "profile-not-found: no. Name", ":primary"},
		{
			failed, `{"code":"invalid-request","detail":"no","errors":[{"field":"secret_id"}]}`,
			"invalid-request: no. Give", "secret_",
		},
		{
			failed, `{"code":"secret-not-found","detail":"no","errors":[{"field":"secret_id"}]}`,
			"secret-not-found: no", "",
		},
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

	client.uid++
	requireCode(t, create(t, client), distrusted, "another user")

	err = create(t, New(func() (string, error) { return "", errStop }))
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
		requireCode(t, err, "server-stopped: ", "may have saved")
		requireCode(
			t,
			err,
			"server-stopped: ",
			"afakt server start. Then run this command again to",
		)
	}

	_, err = client.PrepareSecret(t.Context(), "claude", "token", false)
	if err == nil || strings.Contains(err.Error(), "saved") || len(received) != 3 {
		t.Errorf("got %v after %d requests, want 3 and no word of saving", err, len(received))
	}
}
