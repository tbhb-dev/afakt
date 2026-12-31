// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A running server whose gateway reaches a model provider of the test's own, and
// the requests of a workload's proxy to it.

package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	modelsserver "go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

const (
	modelPath = "/v1/llm/requests"
	// The sign-ins of the two LLM profiles.
	signInOne = "sk-ant-" + "oat01-afaktfixtureforthesigninoftheprimaryprofile"
	signInTwo = "sk-ant-" + "oat01-afaktfixtureforthesigninofthesecondprofile"

	primary   = "claude-code:primary"
	secondary = "claude-code:secondary"

	gatewayCode = "Afakt-Llm-Gateway-Error"
	// The codes of the refusals of a caller.
	tokenInvalid  = "token-invalid"
	otherInstance = "instance-not-current"

	// A request body that the provider answers at once, and in full.
	whole       = "whole"
	wholeAnswer = "data: OK"
	// abort as a piece of an answer has the provider break it off.
	abort = "abort"

	// cutLimit is how long a request gets to end with its instance.
	cutLimit = time.Second
)

// modelCall is one request that reached the provider.
type modelCall struct {
	authorization, path, body string

	// pieces are what the provider sends of its answer. Closing it ends the answer.
	pieces chan string
	// closed is closed once the provider's handler has ended, because the answer is
	// complete or the gateway's connection has closed.
	closed chan struct{}
}

// modelProvider is a test server in place of a model provider.
type modelProvider struct {
	server *httptest.Server
	roots  *x509.CertPool

	calls, open atomic.Int64
	// arrived gets each call whose answer the test writes.
	arrived chan *modelCall
	// instead answers each request in place of the provider, if it isn't nil.
	instead atomic.Pointer[http.HandlerFunc]
}

func startModelProvider(t *testing.T) *modelProvider {
	t.Helper()

	key := newKey(t)

	template := new(x509.Certificate)
	template.SerialNumber, template.NotAfter = big.NewInt(1), time.Now().Add(time.Hour)
	template.DNSNames = []string{"api.anthropic.com"}

	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	provider := new(modelProvider)
	provider.roots, provider.arrived = x509.NewCertPool(), make(chan *modelCall, 256)
	provider.roots.AddCert(certificate)

	config := new(tls.Config)
	config.Certificates = make([]tls.Certificate, 1)
	pair := &config.Certificates[0]
	pair.Certificate, pair.PrivateKey = [][]byte{der}, key

	provider.server = httptest.NewUnstartedServer(provider)
	provider.server.TLS = config
	provider.server.StartTLS()
	t.Cleanup(func() {
		provider.server.CloseClientConnections()
		provider.server.Close()
	})

	return provider
}

func (p *modelProvider) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	p.calls.Add(1)
	p.open.Add(1)

	defer p.open.Add(-1)

	body, err := io.ReadAll(request.Body)
	if err != nil {
		return
	}

	if instead := p.instead.Load(); instead != nil {
		(*instead)(writer, request)

		return
	}

	call := &modelCall{
		authorization: strings.Join(request.Header.Values("Authorization"), ", "),
		path:          request.URL.RequestURI(), body: string(body),
		pieces: make(chan string, 8), closed: make(chan struct{}),
	}

	defer close(call.closed)

	if call.body == whole {
		p.arrived <- call

		_, _ = io.WriteString(writer, wholeAnswer)

		return
	}

	p.arrived <- call

	for {
		select {
		case piece, more := <-call.pieces:
			if !more {
				return
			}

			// The provider breaks the answer off.
			if piece == abort {
				panic(http.ErrAbortHandler)
			}

			_, _ = io.WriteString(writer, piece)
			_ = http.NewResponseController(writer).Flush()
		case <-request.Context().Done():
			return
		}
	}
}

func (p *modelProvider) route() *modelsserver.Provider {
	return &modelsserver.Provider{
		Roots: p.roots,
		Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, p.server.Listener.Addr().String())
		},
	}
}

// onlyOpen waits until so many of the gateway's requests are open, and no more.
func (p *modelProvider) onlyOpen(t *testing.T, want int64) {
	t.Helper()

	for deadline := time.Now().Add(cutLimit); p.open.Load() != want; {
		if time.Now().After(deadline) {
			t.Fatalf("%d requests to the provider are open, want %d", p.open.Load(), want)
		}

		time.Sleep(time.Millisecond)
	}
}

// next is the next call that reached the provider.
func (p *modelProvider) next(t *testing.T) *modelCall {
	t.Helper()

	select {
	case call := <-p.arrived:
		return call
	case <-time.After(startLimit):
		t.Fatal("no request reached the provider")

		return new(modelCall) // For the nil analyzer.
	}
}

// gatewaySecrets is what the gateway gets of the secret store.
type gatewaySecrets interface {
	ReadSecret(ctx context.Context, id string) (secrets.Secret, error)
	GetSecretsByIDs(ctx context.Context, ids []string) (map[string]secrets.Secret, error)
	GrantForProfile(ctx context.Context, secretID string) (secrets.Grant, error)
	Refresh(ctx context.Context, secretID string, version uint64) error
}

// watchedSecrets counts what the gateway asks of the secret store, and can hold up
// a value.
type watchedSecrets struct {
	inner gatewaySecrets //exhaustruct:optional
	asked atomic.Int64   //exhaustruct:optional
	// hold keeps each grant waiting until it's closed, if it isn't nil. waiting
	// gets one for each.
	hold    atomic.Pointer[chan struct{}] //exhaustruct:optional
	waiting chan struct{}
}

func (w *watchedSecrets) ReadSecret(
	ctx context.Context, secretID string,
) (secrets.Secret, error) {
	w.asked.Add(1)

	return w.inner.ReadSecret(ctx, secretID)
}

func (w *watchedSecrets) GetSecretsByIDs(
	ctx context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	w.asked.Add(1)

	return w.inner.GetSecretsByIDs(ctx, ids)
}

func (w *watchedSecrets) GrantForProfile(
	ctx context.Context, secretID string,
) (secrets.Grant, error) {
	w.asked.Add(1)

	if hold := w.hold.Load(); hold != nil {
		w.waiting <- struct{}{}

		select {
		case <-*hold:
		case <-ctx.Done():
		}
	}

	return w.inner.GrantForProfile(ctx, secretID)
}

func (w *watchedSecrets) Refresh(ctx context.Context, secretID string, version uint64) error {
	w.asked.Add(1)

	return w.inner.Refresh(ctx, secretID, version)
}

// modelRig is a server with a provider, two LLM profiles and a worker.
type modelRig struct {
	*testServer

	provider *modelProvider
	store    *watchedSecrets
	member   *holder
	// members are all workers, and member is the first.
	members []*holder
	// client is what a workload's proxy has, with its one connection.
	client *http.Client
}

// newModelServer makes a server whose gateway has the test's provider, without
// starting it.
func newModelServer(t *testing.T) (*testServer, *modelProvider, *watchedSecrets) {
	t.Helper()

	server := newTestServer(t)
	provider := startModelProvider(t)
	store := &watchedSecrets{waiting: make(chan struct{}, 16)}
	server.models = func(deps *modelsserver.Deps) {
		store.inner = deps.Secrets
		deps.Secrets, deps.Provider = store, provider.route()
	}

	return server, provider, store
}

func startModels(t *testing.T, flags ...string) *modelRig {
	t.Helper()

	server, provider, store := newModelServer(t)
	server.start(append(server.workerAPIArgs(), flags...)...)
	server.profile("primary", signInOne)
	server.profile("secondary", signInTwo)

	member := server.newHolder("studio")
	client := server.supervisor(member.token.bundle)
	client.Timeout = 3 * time.Minute

	return &modelRig{
		testServer: server, provider: provider, store: store, member: member, client: client,
		members: []*holder{member},
	}
}

// claims creates a workload that a worker claims. A worker runs one instance at a
// time, and the server offers a new one to any worker with room, so this takes a
// worker whose instance has ended, if there is one.
func (r *modelRig) claims(profile string) claimed {
	r.t.Helper()

	for _, member := range r.members {
		if len(member.instances) == 0 {
			return member.claims(profile)
		}
	}

	member := r.newHolder(fmt.Sprintf("worker-%d", len(r.members)))
	r.members = append(r.members, member)

	return member.claims(profile)
}

// profile saves a sign-in of Claude Code, and an LLM profile of it.
func (s *testServer) profile(name, signIn string) {
	s.t.Helper()

	s.secrets = append(s.secrets, signIn)

	create := func(path string, body map[string]any) string {
		content, err := json.Marshal(body)
		if err != nil {
			s.t.Fatal(err)
		}

		got := s.adminWith(http.MethodPost, path, content)

		var created struct {
			ID string `json:"id"`
		}

		err = json.Unmarshal(got.body, &created)
		if err != nil || got.status != http.StatusCreated {
			s.t.Fatalf("create %s: %s %s", path, got, got.body)
		}

		return created.ID
	}

	secret := create("/api/v1/secrets", map[string]any{
		"name": "claude-" + name, "type": "claude-code-oauth-token", "skipCheck": true,
		"data": map[string]string{"token": signIn},
	})
	create("/api/v1/models/llm-profiles", map[string]any{
		"provider": "claude-code", "name": name, "secretID": secret,
	})
}

// modelToken is a token for models, as a supervisor gets it for its proxy.
func (r *modelRig) modelToken(mine claimed) string {
	r.t.Helper()

	return newToken(r.t, r.renew(r.client, mine.token(), forModels))
}

// harnessHead is the head of a harness's request with a body of this length.
func harnessHead(length int, lines ...string) string {
	return "POST /v1/messages?beta=true HTTP/1.1\r\nHost: llm.afakt.internal\r\n" +
		"Authorization: Bearer placeholder\r\n" + strings.Join(append(lines, ""), "\r\n") +
		fmt.Sprintf("Content-Length: %d\r\n\r\n", length)
}

// harnessRequest is a harness's request as message/http.
func harnessRequest(body string, lines ...string) io.Reader {
	return strings.NewReader(harnessHead(len(body), lines...) + body)
}

// modelAnswer is what the proxy got: a status, and a body that ended or broke off.
type modelAnswer struct {
	status int
	header http.Header
	body   string
	broke  error // Nil for a complete answer.
}

func (a modelAnswer) String() string {
	return fmt.Sprintf("%d %q %s %v", a.status, a.header.Get(gatewayCode), a.body, a.broke)
}

// is says whether the answer is a refusal of the server with this status and code.
func (a modelAnswer) is(status int, code string) bool {
	return a.broke == nil && a.status == status && a.header.Get(gatewayCode) == code &&
		strings.Contains(a.body, "afakt LLM gateway: ")
}

// opened is an answer whose head has arrived, or the error in place of one.
type opened struct {
	status int
	header http.Header
	body   io.ReadCloser // Nil with an error.
	err    error
}

// read reads an answer to where it ends.
func (o opened) read() modelAnswer {
	if o.err != nil {
		return modelAnswer{status: 0, header: http.Header{}, body: "", broke: o.err}
	}

	defer func() { _ = o.body.Close() }()

	body, err := io.ReadAll(o.body)

	return modelAnswer{status: o.status, header: o.header, body: string(body), broke: err}
}

// send sends a model request as a proxy does. A change can make it another.
func (r *modelRig) send(token string, message io.Reader, change ...func(*http.Request)) opened {
	var none opened

	request, err := http.NewRequestWithContext(
		r.t.Context(), http.MethodPost, r.workloads+modelPath, message,
	)
	if err != nil || request == nil {
		none.err = fmt.Errorf("make the request: %w", err)

		return none
	}

	request.Header.Set("Content-Type", "message/http")
	request.Header.Set("X-Forwarded-Host", "llm.afakt.internal")

	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	for _, one := range change {
		one(request)
	}

	response, err := r.client.Do(request)
	if err != nil || response == nil {
		none.err = fmt.Errorf("send: %w", err)

		return none
	}

	// A stream stays open until the test ends.
	r.t.Cleanup(func() { _ = response.Body.Close() })

	return opened{
		status: response.StatusCode, header: response.Header, body: response.Body, err: nil,
	}
}

// ask sends a model request, and reads its answer. Only the test's goroutine calls it.
func (r *modelRig) ask(token string, message io.Reader, change ...func(*http.Request)) modelAnswer {
	got := r.send(token, message, change...).read()
	r.answers = append(r.answers, got.body)

	return got
}

// later sends a model request, and returns where its answer arrives.
func (r *modelRig) later(token string, message io.Reader) <-chan modelAnswer {
	done := make(chan modelAnswer, 1)

	go func() { done <- r.send(token, message).read() }()

	return done
}

// answered waits for an answer for as long as limit.
func answered(t *testing.T, done <-chan modelAnswer, limit time.Duration) modelAnswer {
	t.Helper()

	select {
	case got := <-done:
		return got
	case <-time.After(limit):
		t.Fatalf("no end of the answer within %s", limit)

		return modelAnswer{status: 0, header: nil, body: "", broke: nil}
	}
}

// stream is an answer whose first piece has arrived.
type stream struct {
	call *modelCall
	body io.ReadCloser
}

// stream starts an answer, and reads its first piece.
func (r *modelRig) stream(token string) stream {
	r.t.Helper()

	// The head of the answer arrives with its first piece.
	started := make(chan opened, 1)

	go func() { started <- r.send(token, harnessRequest("stream")) }()

	call := r.provider.next(r.t)
	call.pieces <- "data: one\n"

	var answer opened

	select {
	case answer = <-started:
	case <-time.After(startLimit):
	}

	if answer.body == nil || answer.status != http.StatusOK {
		r.t.Fatalf("no stream: %d %v", answer.status, answer.err)

		return stream{call: nil, body: nil}
	}

	running := stream{call: call, body: answer.body}
	running.expect(r.t, "data: one\n")

	return running
}

// expect reads the next piece of an answer.
func (s stream) expect(t *testing.T, want string) {
	t.Helper()

	got := make([]byte, len(want))

	_, err := io.ReadFull(s.body, got)
	if err != nil || string(got) != want {
		t.Fatalf("the stream has %q, %v, want %q", got, err, want)
	}
}

// goesOn sends one more piece through the stream.
func (s stream) goesOn(t *testing.T) {
	t.Helper()

	s.call.pieces <- "data: more\n"

	s.expect(t, "data: more\n")
}

// closedWithin fails unless the gateway's connection of a call closes in time.
func closedWithin(t *testing.T, call *modelCall) {
	t.Helper()

	select {
	case <-call.closed:
	case <-time.After(cutLimit):
		t.Errorf("the provider's connection is still open after %s", cutLimit)
	}
}

// checkNothingRecorded searches the log, every row of the database, the audit
// records among them, and each answer for the tokens and the sign-ins.
func (r *modelRig) checkNothingRecorded() {
	r.t.Helper()

	records := r.everyRow()
	log := r.log.String()
	all := slices.Concat([]string{log, records}, r.answers)

	// The search has something to find them in, and something to find.
	if !strings.Contains(records, "claude-code") || !strings.Contains(log, `"msg"`) ||
		len(r.secrets) < 4 {
		r.t.Errorf("%d secrets, records %s", len(r.secrets), records)
	}

	for _, secret := range r.secrets {
		for _, text := range all {
			if strings.Contains(text, secret) {
				r.t.Errorf("%q has a secret %q", text, secret)
			}
		}
	}
}

// everyRow is every value of every row of every table of the database, in one text.
func (s *testServer) everyRow() string {
	s.t.Helper()

	var all strings.Builder

	for _, table := range s.texts("SELECT name FROM sqlite_master WHERE type='table'") {
		columns := s.texts("SELECT name FROM pragma_table_info('" + table + "')")
		// Every value becomes a text, whatever its type is.
		values := make([]string, len(columns))
		for number, column := range columns {
			values[number] = `coalesce(CAST("` + column + `" AS TEXT), '')`
		}

		query := "SELECT " + strings.Join(values, " || ' ' || ") + ` FROM "` + table + `"`

		for _, row := range s.texts(query) {
			all.WriteString(table + " " + row + "\n")
		}
	}

	return all.String()
}

// texts are the values of a statement with one column.
func (s *testServer) texts(query string) []string {
	s.t.Helper()

	rows, err := s.querier("audit").QueryContext(s.t.Context(), query)
	if err != nil || rows == nil {
		s.t.Fatal(query, err)

		return nil
	}

	defer func() { _ = rows.Close() }()

	var found []string

	for rows.Next() {
		var one string

		err = rows.Scan(&one)
		if err != nil {
			s.t.Fatal(query, err)
		}

		found = append(found, one)
	}

	err = rows.Err()
	if err != nil {
		s.t.Fatal(err)
	}

	return found
}
