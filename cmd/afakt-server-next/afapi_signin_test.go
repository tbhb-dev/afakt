// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"crypto/ecdsa"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/shortfolder/shortfoldertest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/testutil"
	afs "go.tbhb.dev/afakt/sdk/go/af"
)

const (
	afLoginPath    = "/v1/auth/login"
	afWhoamiPath   = "/v1/auth/whoami"
	afSessionPath  = "/v1/auth/session"
	afVersionPath  = "/api/v1/system/version"
	afTestComputer = "af-studio"
)

func (s *testServer) loginAF(
	origin string, key *ecdsa.PrivateKey,
) (spiffe.Bundle, *tls.Certificate) {
	s.t.Helper()

	_, _, paste := s.newAFToken()

	domain, err := spiffe.ParseTrustDomain(paste.TrustDomain)
	if err != nil {
		s.t.Fatal(err)
	}

	bundle, err := spiffe.ParseBundle(domain, paste.TrustBundle)
	if err != nil {
		s.t.Fatal(err)
	}

	got := s.askAF(s.client(bundle, nil), http.MethodPost, origin+afLoginPath, afs.LoginRequest{
		Id: studioAF, Computer: afTestComputer, CertificateRequest: s.request(key),
	}, "Bearer "+paste.JoinToken.Reveal())
	if got.status != http.StatusCreated {
		s.t.Fatalf("login: %s", got)
	}

	var signed afs.LoginAnswer

	err = json.Unmarshal(got.body, &signed)
	if err != nil {
		s.t.Fatal(err)
	}

	block, _ := pem.Decode([]byte(signed.Certificate))
	if block == nil {
		s.t.Fatal("login returned no certificate")

		return bundle, nil
	}

	certificate := new(tls.Certificate)
	certificate.Certificate, certificate.PrivateKey = [][]byte{block.Bytes}, key

	return bundle, certificate
}

// client keeps one connection to a remote API, and accepts only the server's own
// certificate. It shows certificate, if it isn't nil.
func (s *testServer) client(bundle spiffe.Bundle, certificate *tls.Certificate) *http.Client {
	s.t.Helper()

	var source spiffe.CertificateSource
	if certificate != nil {
		source = func() (*tls.Certificate, error) { return certificate, nil }
	}

	transport := new(http.Transport)
	transport.TLSClientConfig = spiffe.ClientConfig(func() spiffe.Bundle { return bundle }, source)
	transport.ForceAttemptHTTP2 = true
	s.t.Cleanup(transport.CloseIdleConnections)

	client := new(http.Client)
	client.Transport, client.Timeout = transport, 30*time.Second

	return client
}

func (s *testServer) askAF(
	client *http.Client, method, target string, body any, authorization ...string,
) answer {
	s.t.Helper()

	got, err := s.sendTo(client, method, target, body, authorization...)
	if err != nil {
		s.t.Fatal(err)
	}

	return got
}

func TestAFBuiltServerSignIn(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server, origin := startBuiltAF(t)
	bundle, certificate := server.loginAF(origin, newKey(t))
	client := server.client(bundle, certificate)

	who := server.askAF(client, http.MethodGet, origin+afWhoamiPath, nil)
	if who.status != http.StatusOK ||
		!containsAll(string(who.body), []string{studioAF, afTestComputer}) {
		t.Errorf("whoami: %s", who)
	}

	list := server.askAF(client, http.MethodGet, origin+workloadsPath, nil)
	if list.status != http.StatusOK || !containsAll(string(list.body), []string{`"workloads":[]`}) {
		t.Errorf("list workloads: %s %s", list, list.body)
	}

	checkAFVersion(t, server, client, origin)

	logout := server.askAF(client, http.MethodDelete, origin+afSessionPath, nil)
	if logout.status != http.StatusNoContent {
		t.Fatalf("sign out: %s", logout)
	}

	checkAFEnded(t, server, origin, client, bundle, certificate)
}

func checkAFVersion(t *testing.T, server *testServer, client *http.Client, origin string) {
	t.Helper()

	version := server.askAF(client, http.MethodGet, origin+afVersionPath, nil)
	socketVersion := server.admin(http.MethodGet, afVersionPath)

	if version.status != http.StatusOK || string(version.body) != string(socketVersion.body) {
		t.Errorf("version over af: %s, over the socket: %s", version, socketVersion)
	}

	large := server.askAF(client, http.MethodGet, origin+afVersionPath,
		strings.Repeat("x", remoteAPIBody))
	if large.status != http.StatusRequestEntityTooLarge {
		t.Errorf("version with an oversized body: %s", large)
	}

	for _, name := range []string{healthListener, "status"} {
		path := "/api/v1/system/" + name

		got := server.askAF(client, http.MethodGet, origin+path, nil)
		if got.status != http.StatusNotFound {
			t.Errorf("%s: %s", path, got)
		}
	}
}

func startBuiltAF(t *testing.T) (*testServer, string) {
	t.Helper()

	server := new(testServer)
	server.t, server.dir = t, shortfoldertest.Data(t)

	root, err := os.OpenRoot(server.dir)
	if err != nil || root == nil {
		panic(err)
	}

	t.Cleanup(func() { _ = root.Close() })

	bound, err := new(
		net.ListenConfig,
	).Listen(t.Context(), "tcp", net.JoinHostPort(loopbackV4, "0"))
	if err != nil || bound == nil {
		panic(err)
	}

	origin, port := "https://"+bound.Addr().String(), strconv.Itoa(portOf(t, bound.Addr()))

	err = bound.Close()
	if err != nil {
		t.Fatal(err)
	}

	transport := unixClient(filepath.Join(server.dir, apiSocketFile))
	t.Cleanup(transport.CloseIdleConnections)

	binary := testutil.Binary(t, os.Getenv("AFAKT_SERVER_NEXT_TEST_BIN"))
	stop := startRouteProcess(t, root, binary, writeTestKeyFile(t, server.dir),
		"af-sign-in.log", transport, "--af-api-origin="+origin,
		afLoopbackFlag, "--af-api-port="+port)
	t.Cleanup(stop)

	return server, origin
}

func checkAFEnded(
	t *testing.T, server *testServer, origin string, client *http.Client,
	bundle spiffe.Bundle, certificate *tls.Certificate,
) {
	t.Helper()

	var reused atomic.Bool

	trace := new(httptrace.ClientTrace)
	trace.GotConn = func(info httptrace.GotConnInfo) { reused.Store(info.Reused) }
	ctx := httptrace.WithClientTrace(t.Context(), trace)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, origin+workloadsPath, nil)
	if err != nil || request == nil {
		t.Fatal(err)

		return
	}

	got := server.do(client, request)
	if !reused.Load() || got.status != http.StatusUnauthorized {
		t.Errorf("existing connection after sign-out: reused=%v, %s", reused.Load(), got)
	}

	got = server.askAF(
		server.client(bundle, certificate),
		http.MethodGet,
		origin+workloadsPath,
		nil,
	)
	if got.status != http.StatusUnauthorized {
		t.Errorf("new connection after sign-out: %s", got)
	}
}

func TestAFAPIRejectsOtherProofs(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.start(append(server.workerAPIArgs(), afOriginFlag, afLoopbackFlag, afFreePortFlag)...)
	origin := "https://" + server.await(afAPIListener)
	member := server.newHolder("af-proofs")
	work := member.claims("")
	bundle, certificate := server.loginAF(origin, newKey(t))
	_, _, paste := server.newAFToken()

	paths := [][2]string{
		{http.MethodGet, afWhoamiPath},
		{http.MethodDelete, afSessionPath},
		{http.MethodGet, afVersionPath},
	}
	for _, route := range paths {
		for _, authorization := range [][]string{
			nil, {"Bearer " + paste.JoinToken.Reveal()}, {"Bearer " + work.token()},
		} {
			got := server.askAF(server.client(bundle, nil), route[0], origin+route[1], nil,
				authorization...)
			if got.status != http.StatusUnauthorized {
				t.Errorf("%s %s with a proof other than a certificate: %s", route[0], route[1], got)
			}
		}

		_, err := server.sendTo(member.held(), route[0], origin+route[1], nil)
		if err == nil {
			t.Errorf("%s %s accepted a worker's certificate in TLS", route[0], route[1])
		}
	}

	_, err := server.send(server.client(bundle, certificate), http.MethodGet, whoamiPath, nil)
	if err == nil {
		t.Error("worker API accepted an af certificate in TLS")
	}

	got := server.askAF(server.client(bundle, certificate), http.MethodPost,
		server.workloads+tokenPath, nil)
	if got.status != http.StatusUnauthorized {
		t.Errorf("workload API with an af certificate: %s", got)
	}
}
