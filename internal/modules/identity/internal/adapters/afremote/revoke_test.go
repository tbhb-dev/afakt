// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afremote_test

import (
	"crypto/tls"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afremote"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

func TestRevoke(t *testing.T) {
	t.Parallel()

	authority := spiffetest.NewAuthority(t, domain)
	proof := authority.AF(t, clientID)
	key := spiffe.NewKey(proof.PrivateKey)
	certificate := pem.EncodeToMemory(
		&pem.Block{Type: "CERTIFICATE", Headers: nil, Bytes: proof.Leaf.Raw},
	)

	var status atomic.Int32

	status.Store(http.StatusNoContent)

	server := newRevokeServer(t, authority, &status)

	saved := identity.LocalSignIn{
		Address: server.URL, TrustDomain: domain, TrustBundle: bundleAt(t, authority, 1),
		ClientID: clientID, Certificate: string(certificate), KeyInFile: false,
	}
	now := time.Now()

	err := afremote.Revoke(t.Context(), saved, key, now)
	if err != nil {
		t.Fatal(err)
	}

	status.Store(http.StatusUnauthorized)

	err = afremote.Revoke(t.Context(), saved, key, now)
	if !errors.Is(err, identity.ErrAFRemoteRefused) {
		t.Errorf("the server's refusal returned %v", err)
	}

	err = afremote.Revoke(t.Context(), saved, key, proof.Leaf.NotAfter)
	if !errors.Is(err, identity.ErrAFExpired) {
		t.Errorf("sign-out after certificate expiry returned %v", err)
	}

	server.Close()

	err = afremote.Revoke(t.Context(), saved, key, now)
	if !errors.Is(err, identity.ErrAFNoAnswer) {
		t.Errorf("sign-out with no server returned %v", err)
	}
}

func newRevokeServer(
	t *testing.T, authority *spiffetest.Authority, status *atomic.Int32,
) *httptest.Server {
	t.Helper()

	handler := http.HandlerFunc(func(out http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/v1/auth/session" || request.Method != http.MethodDelete ||
			len(request.TLS.PeerCertificates) != 1 {
			t.Error("sign-out did not use the session route and its certificate")
		}

		out.WriteHeader(int(status.Load()))
	})
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	certificate := authority.Server(t)
	server.TLS = spiffe.AFAPIConfig(authority.Trust(t), spiffetest.Source(certificate))
	server.TLS.Certificates = []tls.Certificate{*certificate}
	server.StartTLS()
	t.Cleanup(server.Close)

	return server
}
