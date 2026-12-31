// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity_test

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log/slog"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	identityserver "go.tbhb.dev/afakt/internal/modules/identity/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/ownership"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// certificateRequest makes a request for a new key.
func certificateRequest(t *testing.T) secrets.Bytes {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil || key == nil {
		t.Fatal(err)

		return secrets.Bytes{}
	}

	der, err := x509.CreateCertificateRequest(rand.Reader, new(x509.CertificateRequest), key)
	if err != nil {
		t.Fatal(err)
	}

	return secrets.NewBytes(pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE REQUEST", Headers: nil, Bytes: der},
	))
}

// shown is a connection over HTTP/2 whose peer shows this certificate.
func shown(certificate *x509.Certificate) tls.ConnectionState {
	var state tls.ConnectionState

	state.NegotiatedProtocol, state.PeerCertificates = "h2", []*x509.Certificate{certificate}

	return state
}

// The programs that check an identity take what the authority signs: the names, the
// audiences and the claims are the same on both sides.
func TestAuthorityAndChecksAgree(t *testing.T) {
	t.Parallel()

	pool := server(t, t.TempDir()+"/server.db")

	module, err := identityserver.New(identityserver.Deps{
		Config: identity.DefaultConfig(), DB: pool.For("identity"),
		DeploymentID: pool.DeploymentID,
		Keys:         secretsModule(t, pool, keyFile(t, "k"), &bytes.Buffer{}).ForIdentity(),
		Hold:         ownership.Hold{Lock: held{}, Path: "", Sole: true},
		Log:          slog.New(slog.DiscardHandler),
	})
	if err != nil || module == nil {
		t.Fatal(err)

		return
	}

	err = module.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	issuer := module.Issuer()

	kept, err := issuer.Bundle()
	if err != nil {
		t.Fatal(err)
	}

	domain, err := spiffe.ParseTrustDomain(kept.TrustDomain)
	if err != nil {
		t.Fatal(err)
	}

	bundle, err := spiffe.NewBundle(domain, kept.Sequence, kept.Authorities...)
	if err != nil {
		t.Fatal(err)
	}

	trust := func() spiffe.Bundle { return bundle }

	// The certificates.
	own, err := issuer.ServerCertificate(t.Context())
	if err != nil || own == nil {
		t.Fatal(err)

		return
	}

	err = spiffe.ClientConfig(trust, nil).VerifyPeerCertificate(own.Certificate, nil)
	if err != nil {
		t.Error("the server's certificate:", err)
	}

	worker, err := issuer.WorkerCertificate(t.Context(),
		"worker_01kc000000e008000000000004", certificateRequest(t))
	if err != nil || worker == nil {
		t.Fatal(err)

		return
	}

	config := spiffe.WorkerAPIConfig(trust, nil)
	connection := shown(worker)

	id, err := spiffe.WorkerAtRequest(&connection, domain, time.Now())
	if err = errors.Join(err, config.VerifyConnection(connection)); err != nil ||
		id.Part() != "worker_01kc000000e008000000000004" {
		t.Error("a worker's certificate:", err)
	}

	workload, err := issuer.WorkloadCertificate(
		t.Context(), "workload_01kc000000e008000000000009", certificateRequest(t),
	)
	if err != nil || workload == nil {
		t.Fatal(err)

		return
	}

	// The authority signed it, and it's no worker's.
	var refused *spiffe.RefusalError

	err = config.VerifyConnection(shown(workload))
	if !errors.As(err, &refused) || refused.Check != spiffe.CheckSubject {
		t.Error("a workload's certificate on the worker API:", err)
	}

	named, err := spiffe.ParseID(workload.URIs[0].String())
	if err != nil || named.Kind() != spiffe.KindWorkload || named.TrustDomain() != domain {
		t.Error("a workload's ID:", named, err)
	}

	checkTokens(t, module, domain)
}

func checkTokens(t *testing.T, module *identityserver.Module, domain spiffe.TrustDomain) {
	t.Helper()

	issuer := module.Issuer()

	join, err := issuer.JoinToken(t.Context(), "worker_token_01kc000000e008000000000007")
	if err != nil {
		t.Fatal(err)
	}

	keys, err := issuer.TokenKeys(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	find := func(keyID string) (crypto.PublicKey, bool) {
		key, found := keys[keyID]

		return key, found
	}
	bearer := func(token identity.Token) spiffe.Secret {
		return spiffe.NewSecret("Bearer " + string(token.Value.Reveal()))
	}

	checked, err := spiffe.CheckJoinToken(bearer(join), domain, find)
	if err != nil || checked.Subject.Part() != "worker_token_01kc000000e008000000000007" ||
		checked.ID != join.ID || !checked.Expiry.Equal(join.ExpiresAt) {
		t.Errorf("a join token: %+v, %v", checked, err)
	}

	vouched := time.Unix(time.Now().Add(-time.Minute).Unix(), 0)

	for audience, service := range map[identity.Audience]spiffe.Service{
		identity.AudienceWorkloadAPI: spiffe.ServiceWorkloadAPI,
		identity.AudienceAPI:         spiffe.ServiceAPI,
		identity.AudienceModels:      spiffe.ServiceLLM,
	} {
		wanted := identity.WorkloadToken{
			WorkloadID: "workload_01kc000000e008000000000009", Instance: 7, Audience: audience,
		}
		if audience == identity.AudienceWorkloadAPI {
			wanted.VouchedAt = vouched
		}

		signed, err := issuer.WorkloadToken(t.Context(), wanted)
		if err != nil {
			t.Fatal(err)
		}

		token, err := spiffe.CheckWorkloadToken(bearer(signed), domain, service, find)
		if err != nil || token.Instance != 7 || token.Subject.Part() != wanted.WorkloadID ||
			!token.VouchedAt.Equal(wanted.VouchedAt) {
			t.Errorf("a token for %s: %+v, %v", audience, token, err)
		}
	}
}
