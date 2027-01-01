// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Never: a listener of the worker API that is weaker than it looks.

package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/sdk/go/worker"
)

// Never: a listener that's weaker than it looks.
func TestWorkerAPIListener(t *testing.T) {
	t.Parallel()

	server := startWorkerAPI(t)
	member := server.joined("studio")
	address := strings.TrimPrefix(server.address, "https://")

	for name, check := range map[string]func(*testing.T){
		"no plain HTTP": func(t *testing.T) {
			t.Helper()
			checkNoPlainHTTP(t, address)
		},
		"no HTTP/1.1 and no TLS 1.2": func(t *testing.T) {
			t.Helper()
			checkProtocols(t, member, address)
		},
		"no resumed session": func(t *testing.T) {
			t.Helper()
			checkNoResumption(t, member, member.server.address+whoamiPath)
		},
		"a body up to 64 KiB": func(t *testing.T) {
			t.Helper()
			checkBodyLimit(t, member)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			check(t)
		})
	}

	// These count connections and answers, so nothing runs beside them.
	checkRoutesApart(t, member)
	checkUnproven(t, member, address)
}

// Each route refuses a body over its limit before a handler reads it: 128 KiB for a
// part of the output, and 64 KiB for a JSON message.
func checkBodyLimit(t *testing.T, member *joiner) {
	t.Helper()

	for _, route := range provenRoutes() {
		method, address := target(route, testInstance, 1)
		// A join reads its body only behind its token, which another test has.
		if method != http.MethodPost || strings.HasSuffix(route, joinPath) {
			continue
		}

		limit := 64 << 10
		if strings.HasSuffix(route, "/output") {
			limit = 128 << 10
		}

		body := worker.RenewalRequest{CertificateRequest: strings.Repeat("a", limit)}

		got := member.server.must(member.held(), method, address, body)
		if got.status != http.StatusRequestEntityTooLarge {
			t.Errorf("a long body for %s: %s", route, got)
		}
	}
}

func checkNoPlainHTTP(t *testing.T, address string) {
	t.Helper()

	request, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, "http://"+address+whoamiPath, nil,
	)
	if err != nil || request == nil {
		t.Fatal(err)

		return
	}

	response, err := tcpClient().Do(request)
	if err != nil || response == nil {
		return
	}

	defer func() { _ = response.Body.Close() }()

	if response.StatusCode != http.StatusBadRequest ||
		response.Header.Get("Content-Type") == "application/problem+json" {
		t.Errorf("plain HTTP got %s", response.Status)
	}
}

// dialAndAsk sends a request of HTTP/1.1 over TLS, and says whether an answer came.
func dialAndAsk(t *testing.T, address string, config *tls.Config) error {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	dialer := new(tls.Dialer)
	dialer.Config = config

	conn, err := dialer.DialContext(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("shake hands: %w", err)
	}

	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))

	_, err = conn.Write([]byte("GET /v1/whoami HTTP/1.1\r\nHost: worker-api\r\n\r\n"))
	if err == nil {
		_, err = conn.Read(make([]byte, 1))
	}

	if err != nil {
		return fmt.Errorf("ask over HTTP/1.1: %w", err)
	}

	return nil
}

func checkProtocols(t *testing.T, member *joiner, address string) {
	t.Helper()

	config := func() *tls.Config {
		return spiffe.ClientConfig(func() spiffe.Bundle { return member.token.bundle }, nil)
	}

	old := config()
	old.MinVersion, old.MaxVersion = tls.VersionTLS12, tls.VersionTLS12

	// The client's own check of the protocol would stop it first.
	first := config()
	first.NextProtos, first.VerifyConnection = []string{"http/1.1"}, nil

	none := config()
	none.NextProtos, none.VerifyConnection = nil, nil

	// These two end in the handshake, with an alert that the client reads.
	for name, config := range map[string]*tls.Config{"TLS 1.2": old, "HTTP/1.1": first} {
		err := dialAndAsk(t, address, config)
		if err == nil || !strings.Contains(err.Error(), "tls: ") {
			t.Errorf("%s: %v", name, err)
		}
	}

	err := dialAndAsk(t, address, none)
	if err == nil {
		t.Error("an answer without an agreed protocol")
	}
}

func checkNoResumption(t *testing.T, member *joiner, address string) {
	t.Helper()

	config := spiffe.ClientConfig(func() spiffe.Bundle { return member.token.bundle }, nil)
	config.SessionTicketsDisabled = false
	config.ClientSessionCache = tls.NewLRUClientSessionCache(2)

	for range 2 {
		transport := new(http.Transport)
		transport.TLSClientConfig, transport.ForceAttemptHTTP2 = config.Clone(), true
		client := new(http.Client)
		client.Transport = transport

		request, err := http.NewRequestWithContext(
			t.Context(), http.MethodGet, address, nil,
		)
		if err != nil || request == nil {
			t.Fatal(err)

			return
		}

		response, err := client.Do(request)
		if err != nil || response == nil {
			t.Fatal(err)

			return
		}

		_ = response.Body.Close()

		if response.TLS == nil || response.TLS.DidResume {
			t.Error("a resumed session")
		}

		transport.CloseIdleConnections()
	}
}

// Each caller has one way at any time: a worker the worker API, and proxies link.sock
// for model requests, which has no route of a worker anymore.
func checkRoutesApart(t *testing.T, member *joiner) {
	t.Helper()

	server := member.server

	for name, client := range map[string]*http.Client{
		"a worker": member.held(), "a stranger": server.client(member.token.bundle, nil),
	} {
		for _, route := range []string{
			"POST /v1/llm/requests",
			"GET " + grantsPath,
			"GET /api/v1/system/health",
			"GET /healthz",
		} {
			method, path, _ := strings.Cut(route, " ")

			got := server.must(client, method, path, map[string]string{})
			if got.status != http.StatusNotFound {
				t.Errorf("%s on the worker API, %s: %s", route, name, got)
			}
		}
	}

	link := unixClient(filepath.Join(server.dir, linkSocketFile))

	for _, route := range []string{
		"POST " + joinPath, "POST " + renewPath, "GET " + whoamiPath, "POST " + reportRoute,
		"POST /v1/workload-instances/" + testInstance + "/claim",
		"POST /v1/workload-instances/" + testInstance + "/reissue",
	} {
		method, path, _ := strings.Cut(route, " ")

		status, body := doRequest(t, link, method, "http://unix"+path)
		if status != http.StatusNotFound {
			t.Errorf("%s on link.sock: %d %s", route, status, body)
		}
	}
}

// A 65th connection waits until one of the 64 without a proof ends.
func checkUnproven(t *testing.T, member *joiner, address string) {
	t.Helper()

	idle := make([]net.Conn, 0, remoteAPIUnproven)

	closeIdle := func() {
		for _, conn := range idle {
			_ = conn.Close()
		}
	}
	defer closeIdle()

	for range remoteAPIUnproven {
		conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", address)
		if err != nil {
			t.Fatal(err)
		}

		idle = append(idle, conn)
	}

	handshake := func(limit time.Duration) error {
		ctx, cancel := context.WithTimeout(t.Context(), limit)
		defer cancel()

		dialer := new(tls.Dialer)
		dialer.Config = spiffe.ClientConfig(
			func() spiffe.Bundle { return member.token.bundle }, nil,
		)

		conn, err := dialer.DialContext(ctx, "tcp", address)
		if err != nil {
			return fmt.Errorf("shake hands: %w", err)
		}

		return errors.Join(conn.Close())
	}

	if handshake(time.Second) == nil {
		t.Error("a connection beyond the limit got through")
	}

	closeIdle()

	err := handshake(10 * time.Second)
	if err != nil {
		t.Errorf("after the others ended: %v", err)
	}
}
