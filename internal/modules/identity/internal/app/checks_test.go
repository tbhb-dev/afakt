// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

// What the issuer makes has to pass the checks that each program runs, so these tests
// have both sides.

import (
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"net/http"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/app"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// startNow starts a server whose clock is right, because the checks read the computer's.
func startNow(t *testing.T) (*app.Issuer, spiffe.TrustDomain) {
	t.Helper()

	made := newServer(t)
	*made.now = time.Now()

	domain, err := spiffe.ParseTrustDomain(trustDomain)
	if err != nil {
		t.Fatal(err)
	}

	return made.start(t), domain
}

// bearer is the Authorization header that carries a token.
func bearer(t *testing.T, token identity.Token, err error) spiffe.Secret {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}

	return spiffe.NewSecret("Bearer " + string(token.Value.Reveal()))
}

func services() []spiffe.Service {
	return []spiffe.Service{
		spiffe.ServiceWorkerAPI, spiffe.ServiceWorkloadAPI, spiffe.ServiceLLM,
		spiffe.ServiceAPI, spiffe.ServiceAFAPI,
	}
}

func tokenKeyFinder(t *testing.T, issuer *app.Issuer) spiffe.TokenKeys {
	t.Helper()

	keys := tokenKeys(t, issuer)

	return func(id string) (crypto.PublicKey, bool) {
		key, found := keys[id]

		return key, found
	}
}

func TestJoinTokenPassesTheChecks(t *testing.T) {
	t.Parallel()

	issuer, domain := startNow(t)
	made, err := issuer.JoinToken(t.Context(), "token-1")
	join := bearer(t, made, err)
	find := tokenKeyFinder(t, issuer)

	got, err := spiffe.CheckJoinToken(join, domain, find)
	if err != nil || got.Subject.Part() != "token-1" {
		t.Errorf("the join token: %+v, %v", got, err)
	}

	for _, service := range services() {
		_, err = spiffe.CheckWorkloadToken(join, domain, service, find)
		if err == nil {
			t.Errorf("the join token is a workload's at %s", service)
		}
	}

	_, err = spiffe.CheckAFToken(join, domain, find)
	if err == nil {
		t.Error("the join token signs in af")
	}
}

func TestAFTokenPassesTheChecks(t *testing.T) {
	t.Parallel()

	issuer, domain := startNow(t)
	made, err := issuer.AFToken(t.Context(), "af-token-1")
	afToken := bearer(t, made, err)
	find := tokenKeyFinder(t, issuer)

	got, err := spiffe.CheckAFToken(afToken, domain, find)
	if err != nil || got.Subject.Part() != "af-token-1" {
		t.Errorf("the af token: %+v, %v", got, err)
	}

	_, err = spiffe.CheckJoinToken(afToken, domain, find)
	if err == nil {
		t.Error("the af token joins a worker")
	}

	for _, service := range services() {
		_, err = spiffe.CheckWorkloadToken(afToken, domain, service, find)
		if err == nil {
			t.Errorf("the af token is a workload's at %s", service)
		}
	}
}

func TestWorkloadTokensPassTheChecks(t *testing.T) {
	t.Parallel()

	issuer, domain := startNow(t)

	for _, one := range []struct {
		audience identity.Audience
		vouched  int64
		service  spiffe.Service
	}{
		{identity.AudienceWorkloadAPI, time.Now().Unix(), spiffe.ServiceWorkloadAPI},
		{identity.AudienceModels, noZeroTime, spiffe.ServiceLLM},
		{identity.AudienceAPI, noZeroTime, spiffe.ServiceAPI},
	} {
		asked := wanted(workload, 7, one.audience, one.vouched)
		made, err := issuer.WorkloadToken(t.Context(), asked)
		checkOnlyFor(t, bearer(t, made, err), asked, domain, one.service,
			tokenKeyFinder(t, issuer))
	}
}

// checkOnlyFor expects a workload's token to pass for its own service and nothing else.
func checkOnlyFor(
	t *testing.T, token spiffe.Secret, asked identity.WorkloadToken, domain spiffe.TrustDomain,
	own spiffe.Service, find spiffe.TokenKeys,
) {
	t.Helper()

	for _, service := range services() {
		got, err := spiffe.CheckWorkloadToken(token, domain, service, find)
		if (err == nil) != (service == own) {
			t.Errorf("the token for %s at %s: %v", own, service, err)
		}

		if err == nil && (got.Subject.Part() != asked.WorkloadID ||
			got.Instance != asked.Instance || !got.VouchedAt.Equal(asked.VouchedAt)) {
			t.Errorf("the token for %s says %+v", own, got)
		}
	}

	_, err := spiffe.CheckJoinToken(token, domain, find)
	if err == nil {
		t.Errorf("the token for %s joins a worker", own)
	}

	_, err = spiffe.CheckAFToken(token, domain, find)
	if err == nil {
		t.Errorf("the token for %s signs in af", own)
	}
}

// presented is a certificate of the issuer with the key of its request.
func presented(
	t *testing.T, key crypto.Signer, certificate *x509.Certificate, err error,
) spiffe.CertificateSource {
	t.Helper()

	certificate = must(t, certificate, err)

	var made tls.Certificate

	made.Certificate, made.PrivateKey, made.Leaf = [][]byte{certificate.Raw}, key, certificate

	return func() (*tls.Certificate, error) { return &made, nil }
}

func trustOf(t *testing.T, issuer *app.Issuer, domain spiffe.TrustDomain) spiffe.BundleSource {
	t.Helper()

	bundle, err := issuer.Bundle()
	if err != nil {
		t.Fatal(err)
	}

	trusted, err := spiffe.NewBundle(domain, bundle.Sequence, bundle.Authorities...)
	if err != nil {
		t.Fatal(err)
	}

	return func() spiffe.Bundle { return trusted }
}

type certPair struct {
	server, client spiffe.CertificateSource
	passes         bool
}

func checkCertPairs(
	t *testing.T,
	trust spiffe.BundleSource,
	domain spiffe.TrustDomain,
	want string,
	apiConfig func(spiffe.BundleSource, spiffe.CertificateSource) *tls.Config,
	atRequest func(*tls.ConnectionState, spiffe.TrustDomain, time.Time) (spiffe.ID, error),
	cases map[string]certPair,
) {
	t.Helper()

	for name, one := range cases {
		got, err := call(
			t, apiConfig(trust, one.server), spiffe.ClientConfig(trust, one.client),
			domain, atRequest,
		)
		if (err == nil) != one.passes || one.passes && got != want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestCertificatesPassTheChecks(t *testing.T) {
	t.Parallel()

	issuer, domain := startNow(t)
	trust := trustOf(t, issuer, domain)
	key := newKey(t)
	ofServer := func() (*tls.Certificate, error) { return issuer.ServerCertificate(t.Context()) }

	var empty x509.CertificateRequest

	wish := request(t, empty, key)
	certificate, err := issuer.WorkerCertificate(t.Context(), worker, wish)
	ofWorker := presented(t, key, certificate, err)
	certificate, err = issuer.AFCertificate(t.Context(), worker, wish)
	ofAF := presented(t, key, certificate, err)
	certificate, err = issuer.WorkloadCertificate(t.Context(), workload, wish)
	ofWorkload := presented(t, key, certificate, err)

	namedWorker, err := spiffe.WorkerID(domain, worker)
	if err != nil {
		t.Fatal(err)
	}

	namedAF, err := spiffe.AFID(domain, worker)
	if err != nil {
		t.Fatal(err)
	}

	checkCertPairs(t, trust, domain, namedWorker.String(),
		spiffe.WorkerAPIConfig, spiffe.WorkerAtRequest,
		map[string]certPair{
			"a worker at the server":   {ofServer, ofWorker, true},
			"an af as a worker":        {ofServer, ofAF, false},
			"a workload as a worker":   {ofServer, ofWorkload, false},
			"a worker as the server":   {ofWorker, ofWorker, false},
			"an af as the server":      {ofAF, ofWorker, false},
			"a workload as the server": {ofWorkload, ofWorker, false},
		})

	checkCertPairs(t, trust, domain, namedAF.String(),
		spiffe.AFAPIConfig, spiffe.AFAtRequest,
		map[string]certPair{
			"an af at the server":     {ofServer, ofAF, true},
			"a worker as an af":       {ofServer, ofWorker, false},
			"a workload as an af":     {ofServer, ofWorkload, false},
			"an af as the af server":  {ofAF, ofAF, false},
			"a worker as the server":  {ofWorker, ofAF, false},
			"a workload as af server": {ofWorkload, ofAF, false},
		})
}

func listen(tb testing.TB) net.Listener {
	tb.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(tb.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatal(err)
	}

	return listener
}

// call sends one request from a caller to a server, and returns the caller that the
// server's handler found.
func call(
	t *testing.T, serving, calling *tls.Config, domain spiffe.TrustDomain,
	atRequest func(*tls.ConnectionState, spiffe.TrustDomain, time.Time) (spiffe.ID, error),
) (string, error) {
	t.Helper()

	const callerHeader = "Caller"

	protocols := new(http.Protocols)
	protocols.SetHTTP2(true)

	running := new(http.Server)
	running.TLSConfig, running.Protocols, running.ReadHeaderTimeout = serving, protocols, time.Minute
	running.Handler = http.HandlerFunc(func(answer http.ResponseWriter, got *http.Request) {
		caller, err := atRequest(got.TLS, domain, time.Now())
		if err == nil {
			answer.Header().Set(callerHeader, caller.String())
		}
	})

	listener := listen(t)
	done := make(chan error, 1)

	go func() { done <- running.ServeTLS(listener, "", "") }()

	defer func() {
		err := running.Close()
		if err != nil {
			t.Error(err)
		}

		err = <-done
		if !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	}()

	transport := new(http.Transport)
	transport.TLSClientConfig, transport.Protocols = calling, protocols

	defer transport.CloseIdleConnections()

	sent, err := http.NewRequestWithContext(
		t.Context(), http.MethodGet, "https://"+listener.Addr().String(), http.NoBody,
	)
	if err != nil {
		t.Fatal(err)
	}

	answered, err := transport.RoundTrip(sent)
	if err != nil {
		return "", fmt.Errorf("call the server: %w", err)
	}

	err = answered.Body.Close()
	if err != nil {
		t.Error(err)
	}

	return answered.Header.Get(callerHeader), nil
}
