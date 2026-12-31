// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverlinktest

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"slices"
	"sync"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// Request is a request that reached the server.
type Request struct {
	Method, Path, Host string
	Header             http.Header
}

// Server is the server's side of the workload API on loopback, with real TLS. It answers 200 with the token that it got,
// unless the test says otherwise.
type Server struct {
	// Address is where it listens, as 127.0.0.1:PORT.
	Address string

	tb          testing.TB
	certificate spiffe.CertificateSource

	mutex    sync.Mutex
	web      *http.Server
	requests []Request
	answer   http.HandlerFunc
}

// NewServer starts a server that shows this certificate.
func NewServer(tb testing.TB, certificate *tls.Certificate) *Server {
	tb.Helper()

	made := &Server{
		Address: "127.0.0.1:0", tb: tb, certificate: spiffetest.Source(certificate),
		mutex: sync.Mutex{}, web: nil, requests: nil, answer: nil,
	}
	made.Start()
	tb.Cleanup(made.Stop)

	return made
}

// Start listens again at the same address, after [Server.Stop].
func (s *Server) Start() {
	s.tb.Helper()

	listener, err := new(net.ListenConfig).Listen(context.Background(), "tcp", s.Address)
	if err != nil {
		s.tb.Fatal(err)
	}

	var protocols http.Protocols

	protocols.SetHTTP2(true)

	//nolint:exhaustruct_v5,gosec // A test's server, on loopback.
	web := &http.Server{
		Handler: s, Protocols: &protocols, TLSConfig: spiffe.WorkloadAPIConfig(s.certificate),
	}

	s.mutex.Lock()
	s.Address, s.web = listener.Addr().String(), web
	s.mutex.Unlock()

	go func() { _ = web.ServeTLS(listener, "", "") }()
}

// Stop ends the server and each of its connections.
func (s *Server) Stop() {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	_ = s.web.Close()
}

// Answer sets what the server answers each request with. Nil means the default.
func (s *Server) Answer(answer http.HandlerFunc) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	s.answer = answer
}

// Requests returns the requests so far, in order.
func (s *Server) Requests() []Request {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	return slices.Clone(s.requests)
}

// ServeHTTP records the request and answers it.
func (s *Server) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	s.mutex.Lock()
	s.requests = append(s.requests, Request{
		Method: request.Method, Path: request.URL.Path, Host: request.Host, Header: request.Header.Clone(),
	})
	answer := s.answer
	s.mutex.Unlock()

	if answer != nil {
		answer(writer, request)

		return
	}

	writer.Header().Set("Got-Authorization", request.Header.Get("Authorization"))
}

// Refuse answers as the server's model gateway does to a token that it doesn't take.
func Refuse(writer http.ResponseWriter, _ *http.Request) {
	writer.Header().Set("Afakt-Llm-Gateway-Error", "token-refused")
	writer.WriteHeader(http.StatusUnauthorized)
}
