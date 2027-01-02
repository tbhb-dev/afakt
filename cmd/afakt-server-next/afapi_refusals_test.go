// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptrace"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"go.tbhb.dev/afakt/internal/platform/spiffe"
	afs "go.tbhb.dev/afakt/sdk/go/af"
)

var errDiscardAFRegistration = errors.New("discard the certificate registration")

func TestAFLoginRefusalsCountTogether(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.start("--secrets-key-file="+server.key, afOriginFlag, afLoopbackFlag, afFreePortFlag)
	origin := "https://" + server.await(afAPIListener)
	_, _, paste := server.newAFToken()

	domain, err := spiffe.ParseTrustDomain(paste.TrustDomain)
	if err != nil {
		t.Fatal(err)
	}

	bundle, err := spiffe.ParseBundle(domain, paste.TrustBundle)
	if err != nil {
		t.Fatal(err)
	}

	client := server.client(bundle, nil)
	proof := "Bearer " + paste.JoinToken.Reveal()
	form := afs.LoginRequest{
		Id: studioAF, Computer: "AF-STUDIO", CertificateRequest: server.request(newKey(t)),
	}
	send := func(want int) {
		got := server.askAF(client, http.MethodPost, origin+afLoginPath, form, proof)
		if got.status != want {
			t.Errorf("login with status %d: %s", want, got)
		}
	}

	for range 3 {
		send(http.StatusBadRequest)
	}

	form.Computer = afTestComputer

	for range 2 {
		send(http.StatusCreated)
	}

	accepted := form
	form.CertificateRequest = server.request(newKey(t))

	for range 3 {
		send(http.StatusConflict)
	}

	checkAFLoginAudit(t, server, []int{1})
	server.clock.set(refusalWindow)
	send(http.StatusConflict)

	form = accepted
	form.Computer = "AF-STUDIO"

	send(http.StatusBadRequest)
	checkAFLoginAudit(t, server, []int{1, 3})
}

func checkAFLoginAudit(t *testing.T, server *testServer, want []int) {
	t.Helper()

	counts := make(map[string][]int)
	for _, row := range server.recordsOf("auth.login") {
		counts[row.rule] = append(counts[row.rule], row.count)
	}

	for _, rule := range []string{"request-malformed", "token-used"} {
		if got := counts[rule]; !slices.Equal(got, want) {
			t.Errorf("%s refusal counts = %v, want %v", rule, got, want)
		}
	}

	if got := len(counts[""]); got != 2 {
		t.Errorf("successful login records = %d, want 2", got)
	}
}

func TestAFAPIEveryRouteChecksItsCaller(t *testing.T) {
	skipWhileCallersAreRefused(t)
	t.Parallel()

	server := newTestServer(t)
	server.start(append(server.workerAPIArgs(), afOriginFlag, afLoopbackFlag, afFreePortFlag)...)
	origin := "https://" + server.await(afAPIListener)
	bundle, certificate := server.loginAF(origin, newKey(t))
	old := server.client(bundle, certificate)

	got := server.askAF(old, http.MethodGet, origin+afWhoamiPath, nil)
	if got.status != http.StatusOK {
		t.Fatalf("whoami before the key changes: %s", got)
	}

	unissued := server.client(bundle, server.unissuedAF())
	server.loginAF(origin, newKey(t))

	anonymous := server.client(bundle, nil)
	routes := server.afAPI.mux.patterns

	login := "POST " + afLoginPath
	if len(routes) < 2 || !slices.Contains(routes, login) {
		t.Fatalf("the af mux registered %q", routes)
	}

	for _, route := range routes {
		if route == login {
			continue
		}

		method, path := afRouteRequest(route)
		server.checkAFRefusal(anonymous, method, origin+path, "no certificate", false)
		server.checkAFRefusal(unissued, method, origin+path, "unissued certificate", false)
		server.checkAFRefusal(old, method, origin+path, "replaced key", true)
	}
}

// unissuedAF makes a certificate signed by the test authority with no committed registration.
func (s *testServer) unissuedAF() *tls.Certificate {
	s.t.Helper()

	key := newKey(s.t)
	csr := secretBytes(s.request(key))

	var leaf *x509.Certificate

	err := s.db.For("identity").InTx(s.t.Context(), func(ctx context.Context) error {
		var err error

		leaf, err = s.issuer.AFCertificate(ctx, studioAF, csr)
		if err != nil {
			return err
		}

		return errDiscardAFRegistration
	})
	if !errors.Is(err, errDiscardAFRegistration) || leaf == nil {
		s.t.Fatalf("make an unissued certificate: %v", err)

		return nil
	}

	return presented(leaf.Raw, key, leaf)
}

func (s *testServer) checkAFRefusal(
	client *http.Client, method, target, proof string, needReuse bool,
) {
	s.t.Helper()

	var reused atomic.Bool

	trace := new(httptrace.ClientTrace)
	trace.GotConn = func(info httptrace.GotConnInfo) { reused.Store(info.Reused) }
	ctx := httptrace.WithClientTrace(s.t.Context(), trace)

	request, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil || request == nil {
		s.t.Fatal(err)

		return
	}

	got := s.do(client, request)
	if got.status != http.StatusUnauthorized || got.code != "NotSignedIn" ||
		needReuse && !reused.Load() {
		s.t.Errorf(
			"%s %s with %s: %s, reused connection=%t",
			method,
			target,
			proof,
			got,
			reused.Load(),
		)
	}
}

func afRouteRequest(route string) (string, string) {
	method, path, _ := strings.Cut(route, " ")
	path = strings.NewReplacer("{id}", "none", "{instance}", "none", "{stream}", "Stdout").
		Replace(path)

	return method, path
}
