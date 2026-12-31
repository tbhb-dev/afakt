// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// A running server whose gateway reaches a model provider of the test's own, and
// the requests of a workload's proxy to it.

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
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

	// A request body that the provider answers at once, and in full.
	whole       = "whole"
	wholeAnswer = "data: OK"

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
	template := &x509.Certificate{
		Subject:      pkix.Name{CommonName: "api.anthropic.com"},
		DNSNames:     []string{"api.anthropic.com"},
		NotAfter:     time.Now().Add(time.Hour),
		SerialNumber: nil,
	}

	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}

	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}

	provider := &modelProvider{roots: x509.NewCertPool(), arrived: make(chan *modelCall, 256)}
	provider.roots.AddCert(certificate)
	provider.server = httptest.NewUnstartedServer(provider)
	provider.server.TLS = &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	}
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
	inner gatewaySecrets
	asked atomic.Int64
	// hold keeps each grant waiting until it's closed, if it isn't nil. waiting
	// gets one for each.
	hold    atomic.Pointer[chan struct{}]
	waiting chan struct{}
}

func (w *watchedSecrets) ReadSecret(ctx context.Context, id string) (secrets.Secret, error) {
	w.asked.Add(1)

	return w.inner.ReadSecret(ctx, id)
}

func (w *watchedSecrets) GetSecretsByIDs(
	ctx context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	w.asked.Add(1)

	return w.inner.GetSecretsByIDs(ctx, ids)
}

func (w *watchedSecrets) GrantForProfile(ctx context.Context, id string) (secrets.Grant, error) {
	w.asked.Add(1)

	if hold := w.hold.Load(); hold != nil {
		w.waiting <- struct{}{}

		select {
		case <-*hold:
		case <-ctx.Done():
		}
	}

	return w.inner.GrantForProfile(ctx, id)
}

func (w *watchedSecrets) Refresh(ctx context.Context, id string, version uint64) error {
	w.asked.Add(1)

	return w.inner.Refresh(ctx, id, version)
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

func startModels(t *testing.T) *modelRig {
	t.Helper()

	server, provider, store := newModelServer(t)
	server.start(server.workerAPIArgs()...)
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

// is says whether the answer is a refusal of the server with this status and code.
func (a modelAnswer) is(status int, code string) bool {
	return a.broke == nil && a.status == status && a.header.Get(gatewayCode) == code &&
		strings.Contains(a.body, "afakt LLM gateway: ")
}

func (a modelAnswer) String() string {
	return fmt.Sprintf("%d %q %s %v", a.status, a.header.Get(gatewayCode), a.body, a.broke)
}

// send sends a model request as a proxy does. A change can make it another.
func (r *modelRig) send(
	token string, message io.Reader, change ...func(*http.Request),
) (*http.Response, error) {
	request, err := http.NewRequestWithContext(
		r.t.Context(), http.MethodPost, r.workloads+modelPath, message,
	)
	if err != nil {
		return nil, fmt.Errorf("make the request: %w", err)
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
	if err != nil {
		return nil, fmt.Errorf("send: %w", err)
	}

	return response, nil
}

// read reads an answer to where it ends.
func read(response *http.Response, err error) modelAnswer {
	if err != nil {
		return modelAnswer{status: 0, header: http.Header{}, body: "", broke: err}
	}

	defer func() { _ = response.Body.Close() }()

	body, err := io.ReadAll(response.Body)

	return modelAnswer{
		status: response.StatusCode, header: response.Header, body: string(body), broke: err,
	}
}

// ask sends a model request, and reads its answer. Only the test's goroutine calls it.
func (r *modelRig) ask(token string, message io.Reader, change ...func(*http.Request)) modelAnswer {
	got := read(r.send(token, message, change...))
	r.answers = append(r.answers, got.body)

	return got
}

// later sends a model request, and returns where its answer arrives.
func (r *modelRig) later(token string, message io.Reader) <-chan modelAnswer {
	done := make(chan modelAnswer, 1)

	go func() { done <- read(r.send(token, message)) }()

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
	started := make(chan *http.Response, 1)

	go func() {
		response, err := r.send(token, harnessRequest("stream"))
		if err != nil {
			response = nil
		}

		started <- response
	}()

	call := r.provider.next(r.t)
	call.pieces <- "data: one\n"

	var response *http.Response

	select {
	case response = <-started:
	case <-time.After(startLimit):
	}

	if response == nil || response.StatusCode != http.StatusOK {
		r.t.Fatalf("no stream: %+v", response)

		return stream{call: nil, body: nil}
	}

	r.t.Cleanup(func() { _ = response.Body.Close() })

	running := stream{call: call, body: response.Body}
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

// checkNothingRecorded searches the log, the audit records and each answer for the
// tokens and the sign-ins.
func (r *modelRig) checkNothingRecorded() {
	r.t.Helper()

	audit := r.everyColumn("audit", "SELECT * FROM audit_events")
	log := r.log.String()
	all := slices.Concat([]string{log, audit}, r.answers)

	// The search has something to find them in, and something to find.
	if !strings.Contains(audit, "secret") || !strings.Contains(log, `"msg"`) ||
		len(r.secrets) < 4 {
		r.t.Errorf("%d secrets, records %s", len(r.secrets), audit)
	}

	for _, secret := range r.secrets {
		for _, text := range all {
			if strings.Contains(text, secret) {
				r.t.Errorf("%q has a secret %q", text, secret)
			}
		}
	}
}

// everyColumn is every value of every row of a statement, in one text.
func (s *testServer) everyColumn(module, query string) string {
	s.t.Helper()

	rows, err := s.querier(module).QueryContext(s.t.Context(), query)
	if err != nil || rows == nil {
		s.t.Fatal(err)

		return ""
	}

	defer func() { _ = rows.Close() }()

	columns, err := rows.Columns()
	if err != nil {
		s.t.Fatal(err)
	}

	var all strings.Builder

	for rows.Next() {
		values, targets := make([]any, len(columns)), make([]any, len(columns))
		for i := range values {
			targets[i] = &values[i]
		}

		err = rows.Scan(targets...)
		if err != nil {
			s.t.Fatal(err)
		}

		for _, value := range values {
			if text, ok := value.([]byte); ok {
				value = string(text)
			}

			fmt.Fprint(&all, value, " ")
		}

		all.WriteString("\n")
	}

	err = rows.Err()
	if err != nil {
		s.t.Fatal(err)
	}

	return all.String()
}
