// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package admin_test

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	server "go.tbhb.dev/afakt/internal/httpapi/admin"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	sdk "go.tbhb.dev/afakt/sdk/go"
	"go.tbhb.dev/afakt/sdk/go/admin"
)

const (
	planted    = "not-a-real-join-token"
	tokenID    = "token_7"
	address    = "https://worker-api.example.com:8443"
	domain     = "prod.example.com"
	computer   = "studio"
	wait       = 30 * time.Second
	serverPath = "/api/v1/admin/server"
	joinPath   = "/api/v1/admin/join"
)

var errBroken = errors.New("broken")

// lines is a log that a test can read while the server writes it.
type lines struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (l *lines) Write(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	count, err := l.text.Write(data)

	return count, errors.Join(err)
}

func (l *lines) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.text.String()
}

// fake is a worker's program. join decides how a join goes.
type fake struct {
	join func(context.Context, joinstring.JoinString) error

	mu    sync.Mutex
	calls []string
	has   bool
}

func (f *fake) Server(context.Context) (workloads.WorkerServer, bool, error) {
	f.note("server")

	return joined(), f.has, nil
}

func (f *fake) Join(
	ctx context.Context, join joinstring.JoinString, name string,
) (workloads.WorkerServer, error) {
	f.note("join " + name + " " + join.Address + " " + join.TrustDomain)

	if f.join != nil {
		err := f.join(ctx, join)
		if err != nil {
			return workloads.WorkerServer{}, err
		}
	}

	f.has = true

	return joined(), nil
}

func (f *fake) note(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

func (f *fake) called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

// joining is a worker's program whose join goes as join says.
func joining(join func(context.Context, joinstring.JoinString) error) *fake {
	worker := new(fake)
	worker.join = join

	return worker
}

func joined() workloads.WorkerServer {
	return workloads.WorkerServer{Address: address, TrustDomain: domain, WorkerID: "worker_1"}
}

func routes(t *testing.T, log *slog.Logger, worker server.Worker) *http.ServeMux {
	t.Helper()

	handler, err := server.NewHandler(server.Deps{Log: log, Worker: worker})
	if err != nil || handler == nil {
		t.Fatal(err)

		return nil
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	return mux
}

// newFolder returns where a worker's folder can be: it isn't there yet, and the path of a
// socket in it is short enough, also on macOS and below Bazel's folders on Windows.
func newFolder(t *testing.T) string {
	t.Helper()

	parent, err := folderstest.Absolute()
	must(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(parent) })

	return filepath.Join(parent, "w")
}

// served is the API on a socket in a worker's folder, as a worker's program opens it.
type served struct {
	folder, socket string
	log            lines
	client         *admin.ClientWithResponses
	through        *sdk.Client
}

func serve(
	t *testing.T, worker server.Worker, caller func(*http.Request) (httpserver.Caller, error),
) *served {
	t.Helper()

	folder := newFolder(t)
	if !folderstest.ListDecides {
		// The server has to make a folder private that it finds open to others.
		must(t, os.Mkdir(folder, 0o750))
	}

	api := new(served)
	api.folder, api.socket = folder, filepath.Join(folder, workloads.WorkerSocket)
	log := slog.New(slog.NewTextHandler(&api.log,
		&slog.HandlerOptions{AddSource: false, Level: slog.LevelDebug, ReplaceAttr: nil}))

	listening := httpserver.New(log, routes(t, log, worker), httpserver.Options{
		Socket: api.socket, Runtime: folder, Caller: caller,
	})
	must(t, listening.Start(t.Context()))

	ctx, stop := context.WithCancel(context.WithoutCancel(t.Context()))
	ended := make(chan error, 1)

	go func() { ended <- listening.Run(ctx) }()

	t.Cleanup(func() {
		stop()
		must(t, <-ended)
	})

	config := reaches(api.socket)
	through, err := sdk.New(config)
	must(t, err)

	client, err := admin.New(config)
	must(t, err)

	api.through, api.client = through, client

	return api
}

// reaches is how a client gets to the socket, whoever listens there.
func reaches(socket string) sdk.Config {
	return sdk.Config{
		Address: "", Socket: socket, CheckPeer: func(*net.UnixConn) error { return nil },
		Timeout: 0, MaxAnswer: 0,
	}
}

func must(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// anybody stands for the server's own user, on systems that can't say who connects.
func anybody(*http.Request) (httpserver.Caller, error) {
	return httpserver.Caller{Actor: "uid:0"}, nil
}

func pasted(t *testing.T) string {
	t.Helper()

	text, err := joinstring.JoinString{
		Address: address, TrustDomain: domain,
		TrustBundle: jsontext.Value(`{"keys":[{"kty":"EC"}]}`),
		JoinToken:   spiffe.NewSecret(planted),
	}.Encode(workloads.WorkerJoinPrefix)
	must(t, err)

	return text
}

// call sends a request as it is, and returns the status and the body of the answer.
func (s *served) call(t *testing.T, method, path, body string) (int, string) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()

	request, err := http.NewRequestWithContext(ctx, method, s.through.URL()+path,
		strings.NewReader(body))
	if err != nil || request == nil {
		t.Fatal(err)

		return 0, ""
	}

	request.Header.Set("Content-Type", "application/json")

	answer, err := s.through.Do(request)
	if refused, ok := errors.AsType[*sdk.Error](err); ok {
		return refused.Status, string(refused.Body)
	}

	if err != nil || answer == nil {
		t.Fatal(err)

		return 0, ""
	}

	defer func() { _ = answer.Body.Close() }()

	text, err := io.ReadAll(answer.Body)
	must(t, err)

	return answer.StatusCode, string(text)
}

func request(text string) string {
	return `{"joinString":"` + text + `","name":"` + computer + `"}`
}

func TestOperations(t *testing.T) {
	t.Parallel()

	worker := new(fake)
	api := serve(t, worker, anybody)

	for _, step := range []struct {
		method, path, body string
		status             int
		answer             string
	}{
		{http.MethodGet, serverPath, "", 200, "{}"},
		{
			http.MethodPost, joinPath, request(pasted(t)), 200,
			`{"address":"` + address + `","trustDomain":"` + domain + `","workerID":"worker_1"}`,
		},
		{
			http.MethodGet, serverPath, "", 200,
			`{"server":{"address":"` + address + `","trustDomain":"` + domain +
				`","workerID":"worker_1"}}`,
		},
	} {
		status, answer := api.call(t, step.method, step.path, step.body)
		if status != step.status || strings.TrimSpace(answer) != step.answer {
			t.Errorf("%s %s: %d %s", step.method, step.path, status, answer)
		}
	}

	want := []string{
		"server",
		"join " + computer + " " + address + " " + domain,
		"server",
	}
	if got := worker.called(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("the worker got %q", got)
	}
}

// A request that isn't what its route takes reaches nothing of the worker.
func TestRefusedRequests(t *testing.T) {
	t.Parallel()

	worker := new(fake)
	api := serve(t, worker, anybody)
	text := pasted(t)

	for name, step := range map[string]struct{ path, body string }{
		"no body":        {joinPath, ""},
		"no string":      {joinPath, `{"name":"studio"}`},
		"no name":        {joinPath, `{"joinString":"` + text + `"}`},
		"a wrong name":   {joinPath, `{"joinString":"` + text + `","name":"A B"}`},
		"another member": {joinPath, `{"joinString":"` + text + `","name":"a","x":1}`},
		"the name twice": {joinPath, `{"joinString":"` + text + `","name":"a","name":"b"}`},
		"a query":        {joinPath + "?dryRun=true", request(text)},
		"a wrong string": {joinPath, request(text[:len(text)-9])},
	} {
		status, answer := api.call(t, http.MethodPost, step.path, step.body)
		if status != http.StatusBadRequest || strings.Contains(answer, text[:40]) {
			t.Errorf("%s: %d %s", name, status, answer)
		}
	}

	if got := worker.called(); got != nil {
		t.Errorf("the worker got %q", got)
	}

	if strings.Contains(api.log.String(), text[:40]) {
		t.Errorf("the log has the string: %s", api.log.String())
	}
}

// Each failure has an answer of its own, and neither an answer nor the log ever has the
// string or the token, also when the join's own errors quote them.
func TestFailures(t *testing.T) {
	t.Parallel()

	text := pasted(t)
	quoting := func(cause error) error {
		return fmt.Errorf("with %s and %s: %w", text, planted, cause)
	}
	has := &workloads.WorkerHasServerError{Server: joined()}
	used := &workloads.WorkerTokenUsedError{TokenID: tokenID}

	for name, test := range map[string]struct {
		err    error
		status int
		parts  []string
	}{
		"has a server": {has, 409, []string{`"WorkerHasServer"`, `"address":"` + address + `"`}},
		"wrong server": {workloads.ErrWorkerWrongServer, 409, []string{`"WrongServer"`}},
		"token used":   {used, 409, []string{`"WorkerTokenUsed"`, `"tokenID":"token_7"`}},
		"token ended":  {workloads.ErrWorkerTokenEnded, 409, []string{`"WorkerTokenEnded"`}},
		"name in use":  {workloads.ErrNameInUse, 409, []string{`"NameInUse"`}},
		"keychain":     {workloads.ErrWorkerKeychain, 503, []string{`"KeychainUnavailable"`}},
		"no key store": {workloads.ErrWorkerNoKeyStore, 503, []string{`"NoKeyStore"`}},
		"server away":  {workloads.ErrWorkerServerAway, 503, []string{`"ServerUnavailable"`}},
		"anything":     {errBroken, 500, []string{`"InternalError"`}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// The handler finds the two typed errors behind the text around them.
			worker := joining(func(context.Context, joinstring.JoinString) error {
				return quoting(test.err)
			})
			api := serve(t, worker, anybody)
			status, answer := api.call(t, http.MethodPost, joinPath, request(text))

			if status != test.status {
				t.Errorf("status %d: %s", status, answer)
			}

			has := func(part string) bool { return strings.Contains(answer, part) }
			for _, part := range test.parts {
				if !has(part) {
					t.Errorf("%s lacks %s", answer, part)
				}
			}

			noSecret(t, status, answer+api.log.String(), text)

			// A refusal's body has the ID of the server's record of the request.
			_, rest, _ := strings.Cut(answer, `"traceID":"`)
			traceID, _, _ := strings.Cut(rest, `"`)

			if traceID == "" || !strings.Contains(api.log.String(), "trace_id="+traceID) {
				t.Errorf("the log lacks the trace ID of %s: %s", answer, api.log.String())
			}
		})
	}
}

// noSecret fails if said, an answer and the log, has a secret of the string. A failure of
// the server's side also has to reach the log.
func noSecret(t *testing.T, status int, said, text string) {
	t.Helper()

	for _, secret := range []string{text, strings.TrimPrefix(text, "afakt_wt_"), planted} {
		if strings.Contains(said, secret) {
			t.Errorf("a secret is in %s", said)
		}
	}

	if status >= http.StatusInternalServerError && !strings.Contains(said, "[secret]") {
		t.Errorf("the log lacks the failure: %s", said)
	}
}

// A panic in a join logs no value of it.
func TestPanic(t *testing.T) {
	t.Parallel()

	text := pasted(t)
	worker := joining(func(context.Context, joinstring.JoinString) error { panic(text) })
	api := serve(t, worker, anybody)
	status, answer := api.call(t, http.MethodPost, joinPath, request(text))

	if status != http.StatusInternalServerError || strings.Contains(answer+api.log.String(), text) {
		t.Errorf("%d %s %s", status, answer, api.log.String())
	}
}

// Somebody whom the server doesn't know, such as another user, gets nothing.
func TestOtherUser(t *testing.T) {
	t.Parallel()

	worker := new(fake)
	worker.has = true
	api := serve(t, worker, func(*http.Request) (httpserver.Caller, error) {
		return httpserver.Caller{}, problemdetails.New(http.StatusForbidden, "NotAllowed", "no")
	})

	for _, step := range []struct{ method, path, body string }{
		{http.MethodGet, serverPath, ""},
		{http.MethodPost, joinPath, request(pasted(t))},
	} {
		status, answer := api.call(t, step.method, step.path, step.body)
		if status != http.StatusForbidden || strings.Contains(answer, domain) {
			t.Errorf("%s: %d %s", step.path, status, answer)
		}
	}

	if got := worker.called(); got != nil {
		t.Errorf("the worker got %q", got)
	}
}

// Without a Caller of its own, the server answers its own user, in a folder that nobody
// else can open. Where the socket's mode counts, nobody else can use the socket either.
func TestOwnUser(t *testing.T) {
	t.Parallel()

	api := serve(t, new(fake), nil)

	if got, want := folderstest.Rules(t, api.folder), folderstest.Private(t); got != want {
		t.Errorf("who can open the folder: %s, want %s", got, want)
	}

	info, err := os.Lstat(api.socket)
	if err != nil || info == nil {
		t.Fatal(err)

		return
	}

	if got := info.Mode().Perm(); !folderstest.ListDecides && got != 0o600 {
		t.Errorf("the socket has mode %o", got)
	}

	status, answer := api.call(t, http.MethodGet, serverPath, "")
	if status != http.StatusOK {
		t.Errorf("%d %s", status, answer)
	}
}

// The worker finishes a join whose command has gone away.
func TestCallerGoesAway(t *testing.T) {
	t.Parallel()

	began, release := make(chan struct{}), make(chan struct{})
	finished := make(chan error, 1)
	worker := joining(func(ctx context.Context, _ joinstring.JoinString) error {
		close(began)

		select {
		case <-release:
		case <-ctx.Done():
		}

		finished <- ctx.Err()

		return nil
	})
	api := serve(t, worker, anybody)

	ctx, leave := context.WithCancel(t.Context())
	gone := make(chan error, 1)

	go func() {
		_, err := api.client.JoinServerWithResponse(ctx,
			admin.JoinRequest{JoinString: pasted(t), Name: computer})
		gone <- err
	}()

	<-began
	leave()

	err := <-gone
	if err == nil {
		t.Fatal("the caller got an answer")
	}

	// The server sees the closed connection, and the join goes on all the same.
	select {
	case err := <-finished:
		t.Fatalf("the join ended with %v", err)
	case <-time.After(time.Second):
	}

	close(release)

	err = <-finished
	if err != nil {
		t.Errorf("the join's context ended: %v", err)
	}
}

// A join that takes longer than the server's ordinary limits still gets its answer.
func TestSlowJoin(t *testing.T) {
	t.Parallel()

	worker := joining(func(context.Context, joinstring.JoinString) error {
		time.Sleep(httpserver.Timeout + time.Second)

		return nil
	})
	api := serve(t, worker, anybody)

	ctx, cancel := context.WithTimeout(t.Context(), wait)
	defer cancel()

	answer, err := api.client.JoinServerWithResponse(ctx,
		admin.JoinRequest{JoinString: pasted(t), Name: computer})
	if err != nil || answer.JSON200 == nil {
		t.Fatalf("got %v", err)
	}
}

// The end of the worker's program ends a join, so that it doesn't wait for one.
func TestProgramEnds(t *testing.T) {
	t.Parallel()

	folder := newFolder(t)
	began := make(chan struct{})
	worker := joining(func(ctx context.Context, _ joinstring.JoinString) error {
		close(began)
		<-ctx.Done()

		return ctx.Err()
	})
	log := slog.New(slog.DiscardHandler)
	socket := filepath.Join(folder, workloads.WorkerSocket)
	listening := httpserver.New(log, routes(t, log, worker),
		httpserver.Options{Socket: socket, Runtime: folder, Caller: anybody})
	must(t, listening.Start(t.Context()))

	ctx, stop := context.WithCancel(t.Context())
	ended := make(chan error, 1)

	go func() { ended <- listening.Run(ctx) }()

	client, err := admin.New(reaches(socket))
	must(t, err)

	calling, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), wait)
	defer cancel()

	answered := make(chan struct{})

	go func() {
		defer close(answered)

		_, _ = client.JoinServerWithResponse(calling,
			admin.JoinRequest{JoinString: pasted(t), Name: computer})
	}()

	<-began

	start := time.Now()

	stop()
	must(t, <-ended)
	<-answered

	if took := time.Since(start); took >= httpserver.StopLimit {
		t.Errorf("the server took %v to stop", took)
	}
}

func TestNewHandler(t *testing.T) {
	t.Parallel()

	for _, deps := range []server.Deps{
		{Log: slog.New(slog.DiscardHandler), Worker: nil}, {Log: nil, Worker: new(fake)},
	} {
		_, err := server.NewHandler(deps)
		if err == nil {
			t.Errorf("took %+v", deps)
		}
	}
}
