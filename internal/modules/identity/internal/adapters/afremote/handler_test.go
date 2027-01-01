// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afremote_test

import (
	"context"
	"crypto"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	httpaf "go.tbhb.dev/afakt/internal/httpapi/af"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/identity/internal/adapters/afremote"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/joinstring"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

func TestExchangeWithAFHandler(t *testing.T) {
	t.Parallel()

	server, address := listenAF(t)

	key, _ := spiffetest.NewKey(t)
	token := server.ca.AFToken(t, "01234567-89ab-4def-a123-456789abcdef")

	saved, err := afremote.Exchange(t.Context(), joinstring.JoinString{
		Address: "https://" + address, TrustDomain: domain, TrustBundle: bundleAt(t, server.ca, 1),
		JoinToken: token,
	}, clientID, "studio.local", key)
	if err != nil || saved.ClientID != clientID {
		t.Fatalf("exchange did not authenticate the new certificate: %v", err)
	}

	err = afremote.Revoke(t.Context(), saved, key, time.Now())
	if err != nil {
		t.Fatalf("confirmed sign-out: %v", err)
	}

	err = afremote.Revoke(t.Context(), saved, key, time.Now())
	if !errors.Is(err, identity.ErrAFRemoteRefused) {
		t.Fatalf("the server accepted the old certificate after sign-out: %v", err)
	}
}

func listenAF(t *testing.T) (*signIns, string) {
	t.Helper()

	server := &signIns{t: t, ca: spiffetest.NewAuthority(t, domain), mu: sync.Mutex{}, cert: nil}
	logs := &serverLog{address: make(chan string, 1)}
	log := slog.New(slog.NewTextHandler(logs, nil))

	handler, err := httpaf.NewHandler(httpaf.Deps{
		SignIns: server, Authority: server, Audit: server, Log: log, Now: time.Now,
	})
	if err != nil || handler == nil {
		panic(fmt.Sprint("make the handler: ", err)) // The nil analyzer follows it.
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)
	opts := handler.Options()
	opts.Addresses = []string{"127.0.0.1:0"}
	opts.TLS = spiffe.AFAPIConfig(server.ca.Trust(t), spiffetest.Source(server.ca.Server(t)))

	listener := httpserver.New(log, mux, opts)

	err = listener.Start(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- listener.Run(t.Context()) }()

	t.Cleanup(func() {
		err := <-done
		if err != nil {
			t.Error(err)
		}
	})

	var address string
	select {
	case address = <-logs.address:
	case err := <-done:
		done <- err

		t.Fatalf("af API stopped before listening: %v", err)
	case <-time.After(10 * time.Second):
		t.Fatal("af API did not start")
	}

	return server, address
}

type serverLog struct{ address chan string }

func (s *serverLog) Write(data []byte) (int, error) {
	_, address, found := strings.Cut(string(data), "msg=listening address=")
	if found {
		s.address <- strings.TrimSpace(address)
	}

	return len(data), nil
}

type signIns struct {
	t  *testing.T
	ca *spiffetest.Authority

	mu   sync.Mutex
	cert *x509.Certificate
}

func (s *signIns) Bundle() (identity.Bundle, error) {
	return identity.Bundle{
		TrustDomain: domain, Sequence: 1, Authorities: []*x509.Certificate{s.ca.Certificate},
	}, nil
}

func (s *signIns) TokenKeys(context.Context) (map[string]crypto.PublicKey, error) {
	key, _ := s.ca.TokenKeys()(s.ca.KeyID)

	return map[string]crypto.PublicKey{s.ca.KeyID: key}, nil
}

func (s *signIns) Login(
	_ context.Context, login identity.AFLogin,
) (*x509.Certificate, identity.Bundle, error) {
	block, _ := pem.Decode(login.Request.Reveal())
	if block == nil {
		return nil, identity.Bundle{}, identity.ErrAFRequest
	}

	request, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil || request.CheckSignature() != nil {
		return nil, identity.Bundle{}, identity.ErrAFRequest
	}

	wanted, err := spiffe.AFID(s.ca.Domain, login.AFID)
	if err != nil {
		return nil, identity.Bundle{}, err
	}

	cert := s.ca.IssueFor(s.t, request.PublicKey, []string{wanted.String()})
	s.mu.Lock()
	s.cert = cert
	s.mu.Unlock()
	trust, err := s.Bundle()

	return cert, trust, err
}

func (*signIns) EnterRequest(
	ctx context.Context,
	_ string,
	_ *x509.Certificate,
) (context.Context, func()) {
	return ctx, func() {}
}

func (s *signIns) CheckRequest(
	_ context.Context, clientID string, presented *x509.Certificate,
) (identity.AFCaller, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cert == nil || !s.cert.Equal(presented) {
		return identity.AFCaller{}, identity.ErrAFNotSignedIn
	}

	return identity.AFCaller{
		ID:               clientID,
		Computer:         "studio.local",
		CertificateUntil: presented.NotAfter,
	}, nil
}

func (s *signIns) Logout(context.Context, string, *x509.Certificate) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.cert = nil

	return nil
}

func (*signIns) Refused(context.Context, httpaf.Refusal) error { return nil }

var _ io.Writer = (*serverLog)(nil)
