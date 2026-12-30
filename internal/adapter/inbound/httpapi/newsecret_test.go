// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package httpapi_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/inbound/httpapi"
	"go.tbhb.dev/afakt/internal/app/secrets"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/support/health"
)

const tcpNetwork, unixNetwork = "tcp", "unix"

const (
	madeUp    = "made-up-value-9c41"
	newSecret = `{"name":"claude","type":"claude-code-oauth-token"`
	create    = "POST /api/v1/secrets"
	invalid   = "invalid-request"
	large     = "secret-too-large"
	dryRun    = "?dryRun=true"
)

type fakeCreator func(context.Context, secrets.NewSecret) (secret.Secret, error)

func (f fakeCreator) Create(ctx context.Context, asked secrets.NewSecret) (secret.Secret, error) {
	return f(ctx, asked)
}

func (f fakeCreator) Prepare(
	ctx context.Context, record secret.Secret, skipTool bool,
) (string, error) {
	_, err := f(ctx, secrets.NewSecret{
		Record: record, Data: secret.NewData(nil), SkipCheck: skipTool, Actor: "",
	})

	return fmt.Sprintf("/%s/%s/%t", record.ProjectID, record.Name, skipTool), err
}

type server struct {
	network, address string
	logs             serverLog
	stop             func() error
}

// serverLog is a log that a test can read while the server still writes to it.
type serverLog struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *serverLog) Write(line []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	_, _ = l.text.Write(line) // A strings.Builder never returns an error.

	return len(line), nil
}

func (l *serverLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

// start serves the route to the user uid.
func start(t *testing.T, network string, uid int, creator fakeCreator) *server {
	t.Helper()

	return serve(t, network, func(ctx context.Context, mux *http.ServeMux, log *slog.Logger) error {
		return httpapi.RegisterNewSecret(ctx, mux, log, creator, "project", uid)
	})
}

type registerFunc func(context.Context, *http.ServeMux, *slog.Logger) error

// serve runs ServeListener with the routes that register adds.
func serve(t *testing.T, network string, register registerFunc) *server {
	t.Helper()

	address := map[string]string{unixNetwork: socketFolder(t) + "/s", tcpNetwork: "127.0.0.1:0"}[network]

	var lc net.ListenConfig

	listener, err := lc.Listen(t.Context(), network, address)
	if err != nil {
		t.Fatal(err)

		return new(server)
	}

	ctx, cancel := context.WithCancel(context.WithoutCancel(t.Context()))
	done, mux, srv := make(chan error, 1), http.NewServeMux(), new(server)
	srv.network, srv.address = network, listener.Addr().String()
	srv.stop = func() error {
		cancel()

		return <-done
	}
	log := slog.New(slog.NewTextHandler(&srv.logs, nil))
	requireOK(t, register(ctx, mux, log))

	// A request that runs the checks panics.
	checks := health.Checks{"down": nil}

	go func() { done <- httpapi.ServeListener(ctx, log, listener, mux, checks) }()

	return srv
}

func requireOK(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

func (s *server) dial(t *testing.T) net.Conn {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), s.network, s.address)
	requireOK(t, err)

	return conn
}

// send promises length bytes, sends body, and leaves after the answer. An answer that
// never came has no status.
func send(conn net.Conn, target string, length int, body string) (int, http.Header, string) {
	return sendWith(conn, target, "Content-Length: "+strconv.Itoa(length), body)
}

// sendWith is send with the lines of a request's header.
func sendWith(conn net.Conn, target, header, body string) (int, http.Header, string) {
	defer func() { _ = conn.Close() }()

	_, _ = fmt.Fprintf(conn, "%s HTTP/1.1\r\nHost: a\r\n%s\r\n\r\n%s", target, header, body)

	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return 0, nil, err.Error()
	}
	defer func() { _ = resp.Body.Close() }()

	text, err := io.ReadAll(resp.Body)

	return resp.StatusCode, resp.Header, fmt.Sprint(string(text), err)
}

func encode(value string) string { return base64.StdEncoding.EncodeToString([]byte(value)) }

// withToken is a request with a value that JSON takes as it is.
func withToken(value string) string { return newSecret + `,"data":{"token":"` + value + `"}}` }

func failure(code secret.Code) error {
	return &secret.Error{Code: code, Detail: "detail of " + string(code)}
}

type answerTest struct {
	query, body string
	err         error
	status      int
	want        string
}

func answerTests(good string) []answerTest {
	return []answerTest{
		{"", withToken(strings.Repeat("x", 32768)), nil, 201, `"id":"secret_1","name":"claude"`},
		{"", good + strings.Repeat(" ", 64<<10), nil, 413, "request-too-large"},
		{"", newSecret + "}", nil, 400, invalid},
		{"", newSecret + `,"data":null}`, nil, 400, invalid},
		{"", newSecret + `,"data":"` + madeUp + `"}`, nil, 400, invalid},
		{"", newSecret + `,"data":{"token":"` + madeUp, nil, 400, invalid},
		{"", newSecret + `,"value":"` + madeUp + `"}`, nil, 400, invalid},
		{"", newSecret + `,"` + madeUp + `":{}}`, nil, 400, invalid},
		// Neither a byte that isn't UTF-8 nor half of a surrogate pair is repaired.
		{"", newSecret + `,"data":{"token":"` + madeUp + "\xff" + `"}}`, nil, 400, invalid},
		{"", newSecret + `,"data":{"token":"` + madeUp + `\ud800"}}`, nil, 400, invalid},
		{dryRun, newSecret + "}", nil, 200, `{"tool":"/project/claude/false"}`},
		{dryRun, newSecret + `,"skipCheck":true}`, nil, 200, "/project/claude/true"},
		{dryRun, newSecret + "}", failure(secret.ToolMissing), 422, "detail of tool"},
		{dryRun, newSecret + "}", secret.ErrNameTaken, 409, "secret-exists"},
		{dryRun, good, nil, 400, invalid},
		{"?dryRun=false", good, nil, 400, invalid},
		{"?dryRun=false", newSecret + "}", nil, 400, invalid},
		{dryRun + "&dryRun=false", newSecret + "}", nil, 400, invalid},
		{"", good, secret.ErrNameTaken, 409, "secret-exists"},
		{"", good, secret.ErrSecretTooLarge, 413, large},
		{"", good, secret.ErrInvalidName, 422, "invalid-name"},
		{"", good, secrets.ErrUnknownType, 422, "unknown-type"},
		{"", good, secrets.ErrTypeUnavailable, 422, "type-unavailable"},
		{"", good, failure(secret.ValueInvalid), 422, "detail of value-invalid"},
		{"", good, failure(secret.ValueRefused), 422, "value-refused"},
		{"", good, failure(secret.ToolMissing), 422, "tool-missing"},
		{"", good, failure(secret.ToolUntested), 422, "tool-untested"},
		{"", good, failure(secret.ToolFailed), 422, "tool-failed"},
		{"", good, failure(secret.Internal), 500, "internal-error"},
		{"", good, io.ErrUnexpectedEOF, 500, "internal-error"},
		{"", good, failure(secret.CheckFailed), 502, "check-failed"},
		{"", good, failure(secret.Timeout), 504, "timeout"},
		{"", good, secret.ErrSecretStoreLocked, 503, "secret-store-locked"},
		{"", good, secret.ErrSecretStoreUnanswered, 503, "secret-store-unanswered"},
		{"", good, secret.ErrSecretStoreDenied, 503, "secret-store-denied"},
		{dryRun, newSecret + "}", secret.ErrNoSecretStore, 503, "AFAKT_SECRET_KEY_FILE"},
		{dryRun, newSecret + "}", secrets.ErrPostgres, 503, "AFAKT_SECRET_KEY_FILE"},
		{"", good, secret.ErrSecretStoreUnavailable, 503, "see the server's log"},
		{"", good, secrets.ErrAuditUnavailable, 503, "audit-unavailable"},
	}
}

// holds reports whether text has each part. Each text has an empty part.
func holds(text string, parts ...string) bool {
	return !slices.ContainsFunc(parts, func(part string) bool {
		return !strings.Contains(text, part)
	})
}

func TestNewSecretAnswers(t *testing.T) {
	t.Parallel()

	var shown strings.Builder

	fails, created := error(nil), 0

	srv := start(t, "unix", os.Geteuid(),
		func(_ context.Context, asked secrets.NewSecret) (secret.Secret, error) {
			created++
			asked.Record.ID = "secret_1"

			return asked.Record, fails
		})

	// Where the keychain stopped a create, the answer also says that there's no secret.
	said := map[string]string{
		"secret-store-locked": "the keychain is locked, so the server didn't create the secret",
		"secret-store-unanswered": "the keychain didn't answer in time, so the server " +
			"didn't create the secret",
		"secret-store-denied": "refused access to the keychain, so the server didn't create",
	}

	for _, test := range answerTests(withToken(madeUp)) {
		fails, created = test.err, 0
		status, header, body := send(srv.dial(t), create+test.query, len(test.body), test.body)
		shown.WriteString(body)

		if status != test.status || !holds(body, test.want, said[test.want]) ||
			header.Get("Cache-Control") != noStore ||
			(status == 201) != (header.Get("Location") == "/api/v1/secrets/secret_1") ||
			(status < 300 || test.err != nil) != (created == 1) {
			t.Errorf("%+v: got %d %v %s", test, status, header, body)
		}
	}

	live, _, _ := send(srv.dial(t), "GET /healthz", 0, "")
	if live != http.StatusOK {
		t.Errorf("/healthz: got %d, and it runs no checks", live)
	}

	requireOK(t, srv.stop())

	text := shown.String() + srv.logs.String()
	if strings.Count(text, madeUp) > 0 {
		t.Errorf("the value left the server: %s", text)
	}
}

// The body never comes, and ServeListener gives up on it only after 5 seconds.
func TestNewSecretRefusesCallerFirst(t *testing.T) {
	t.Parallel()

	for network, uid := range map[string]int{tcpNetwork: os.Geteuid(), unixNetwork: os.Geteuid() + 1} {
		srv := start(t, network, uid, nil)
		begin := time.Now()

		status, _, body := send(srv.dial(t), create, 99, "")
		if took := time.Since(begin); took > 4*time.Second ||
			status != http.StatusForbidden || !strings.Contains(body, "not-allowed") {
			t.Errorf("%s: got %d %s after %s", network, status, body, took)
		}

		requireOK(t, srv.stop())
	}
}

// ServeListener's own limits are 5 seconds.
func TestNewSecretOutlastsLimits(t *testing.T) {
	t.Parallel()

	var got secrets.NewSecret

	srv := start(t, "unix", os.Geteuid(),
		func(ctx context.Context, asked secrets.NewSecret) (secret.Secret, error) {
			got = asked

			select {
			case <-ctx.Done():
			case <-time.After(6 * time.Second):
			}

			return asked.Record, ctx.Err()
		})
	body := strings.TrimSuffix(withToken(madeUp), "}") + `,"skipCheck":true}`
	status, _, text := send(srv.dial(t), create, len(body), body)
	requireOK(t, srv.stop())

	if status != http.StatusCreated || got.Data.Text("token") != madeUp || !got.SkipCheck ||
		got.Record.ProjectID != "project" || got.Actor != "uid:"+strconv.Itoa(os.Geteuid()) {
		t.Errorf("got %d %s, and the creator got %+v", status, text, got)
	}
}

// The client leaves or the server stops, during a check or during a save, which goes on.
func TestNewSecretCancelled(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		leaves, saving bool
		status         int
	}{{true, false, 0}, {true, true, 0}, {false, false, 503}, {false, true, 201}} {
		conn, srv := net.Conn(nil), new(server)
		stored, stopped, begin := false, make(chan error, 1), time.Now()

		srv = start(t, "unix", os.Geteuid(),
			func(ctx context.Context, asked secrets.NewSecret) (secret.Secret, error) {
				if test.leaves {
					_ = conn.Close()

					<-ctx.Done()
				}

				go func() { stopped <- srv.stop() }()

				<-ctx.Done()

				if !test.saving {
					return secret.Secret{}, failure(secret.Cancelled)
				}

				stored = true

				return asked.Record, nil
			})

		conn = srv.dial(t)

		status, _, body := send(conn, create, len(withToken(madeUp)), withToken(madeUp))

		requireOK(t, <-stopped) // Fails if the request held up the server.

		if status != test.status || stored != test.saving || time.Since(begin) > time.Minute ||
			strings.Contains(srv.logs.String(), "panic") {
			t.Errorf("%+v: got %d %s, stored %t", test, status, body, stored)
		}
	}
}

func TestPackagesSkipCheck(t *testing.T) {
	t.Parallel()

	// A nil backend makes any attempt to reach the store fail.
	creator := secrets.NewCreator(nil, nil, nil, nil)
	srv := serve(t, "unix", func(ctx context.Context, mux *http.ServeMux, log *slog.Logger) error {
		return httpapi.RegisterNewSecret(ctx, mux, log, creator, "project", os.Geteuid())
	})
	token := "ghp_" + strings.Repeat("X", 36)
	prefix := `{"name":"images","type":"github-packages-token","skipCheck":true`

	var output strings.Builder

	for query, data := range map[string]string{
		"": prefix + `,"data":{"token":"` + token + `"}}`, dryRun: prefix + "}",
	} {
		status, _, body := send(srv.dial(t), create+query, len(data), data)
		if status != http.StatusUnprocessableEntity || !strings.Contains(body, "value-invalid") {
			t.Errorf("skip check with query %q: status %d, want value-invalid", query, status)
		}

		output.WriteString(body)
	}

	requireOK(t, srv.stop())

	output.WriteString(srv.logs.String())

	if strings.Contains(output.String(), token) {
		t.Fatal("the token left the server")
	}
}

// A made-up secret in a wrong place of data is in no answer and no log, and stores
// nothing. The error names a field and a rule, and never an unknown field.
func TestNewSecretDataErrors(t *testing.T) {
	t.Parallel()

	// A nil backend makes any attempt to reach the store fail.
	creator := secrets.NewCreator(nil, nil, nil, nil)
	srv := serve(t, "unix", func(ctx context.Context, mux *http.ServeMux, log *slog.Logger) error {
		return httpapi.RegisterNewSecret(ctx, mux, log, creator, "project", os.Geteuid())
	})

	var output strings.Builder

	for _, test := range []struct {
		data, want string
		status     int
	}{
		{`{"token":"a","` + madeUp + `":"` + madeUp + `"}`, "value-invalid: data: UnknownField", 422},
		{`{"` + madeUp + `":1}`, "value-invalid: data: UnknownField", 422},
		{`{}`, "value-invalid: token: Required", 422},
		{`{"token":""}`, "value-invalid: token: TooShort", 422},
		{`{"token":9417305}`, "value-invalid: token: NotString", 422},
		{`{"token":["` + madeUp + `"]}`, "value-invalid: token: NotString", 422},
		{`{"token":"` + strings.Repeat(madeUp, 2000) + `"}`, "value-invalid: token: TooLong", 422},
		{`{"token":"` + madeUp + `}`, invalid, 400},
		{`{"token":"` + madeUp + `","token":"b"}`, invalid, 400},
		{`{"token":` + madeUp + `}`, invalid, 400},
	} {
		body := newSecret + `,"data":` + test.data + `}`
		status, _, answer := send(srv.dial(t), create, len(body), body)
		output.WriteString(answer)

		var problem struct {
			Code   string `json:"code"`
			Detail string `json:"detail"`
		}

		// The answer ends with the error of the read, which is nil.
		err := json.Unmarshal([]byte(strings.TrimSuffix(answer, "<nil>")), &problem)

		got := problem.Code
		if status == http.StatusUnprocessableEntity {
			got += ": " + problem.Detail
		}

		if status != test.status || err != nil || got != test.want {
			t.Errorf("%.60s: got %d %q, %v", test.data, status, answer, err)
		}
	}

	requireOK(t, srv.stop())
	output.WriteString(srv.logs.String())

	if strings.Contains(output.String(), madeUp) || strings.Contains(output.String(), "9417305") {
		t.Errorf("the data left the server: %s", output.String())
	}
}
