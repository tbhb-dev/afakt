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
	"strings"
	"sync/atomic"
	"testing"
	"time"

	modelsserver "go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
)

const (
	modelPath = "/v1/llm/requests"
	// The sign-in of an LLM profile.
	signInOne = "sk-ant-" + "oat01-afaktfixtureforthesigninoftheprimaryprofile"

	primary = "claude-code:primary"

	// A request body that the provider answers at once, and in full.
	whole       = "whole"
	wholeAnswer = "data: OK"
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

// watchedSecrets counts what the gateway asks of the secret store.
type watchedSecrets struct {
	inner gatewaySecrets //exhaustruct:optional
	asked atomic.Int64   //exhaustruct:optional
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

	return w.inner.GrantForProfile(ctx, secretID)
}

func (w *watchedSecrets) Refresh(ctx context.Context, secretID string, version uint64) error {
	w.asked.Add(1)

	return w.inner.Refresh(ctx, secretID, version)
}

// newModelServer makes a server whose gateway has the test's provider, without
// starting it.
func newModelServer(t *testing.T) (*testServer, *modelProvider, *watchedSecrets) {
	t.Helper()

	server := newTestServer(t)
	provider := startModelProvider(t)
	store := new(watchedSecrets)
	server.models = func(deps *modelsserver.Deps) {
		store.inner = deps.Secrets
		deps.Secrets, deps.Provider = store, provider.route()
	}

	return server, provider, store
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
