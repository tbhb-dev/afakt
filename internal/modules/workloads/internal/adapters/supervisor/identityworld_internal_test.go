// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The world of a test of the supervisor's identity: the workload API as the server has it, over real TLS on loopback,
// with a stand-in for what's behind it, a worker, the wire between the identity and the server, and a clock that the
// test sets.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	identityWorkload = "01kd2y8m3zf5s9q7v4x6n0t1ab"
)

var errDown = errors.New("nothing listens")

// issuedToken is what the server knows about a token that it signed.
type issuedToken struct {
	audience identity.Audience
	end      time.Duration // By the test's clock.
	vouched  time.Time
}

// call is one request that reached the server.
type call struct {
	at    time.Duration
	token string
}

// identityServer is what's behind the workload API of a test.
type identityServer struct {
	tb        testing.TB
	clock     serverlink.Clock
	authority *spiffetest.Authority

	// epoch is the server's time when the test's clock stood at nothing, so that its 24 hours pass with that clock.
	epoch time.Time

	mu     sync.Mutex //exhaustruct:optional
	issued map[string]issuedToken
	calls  []call //exhaustruct:optional
}

// Token is as [workloadapi.Proofs] says, with the end of a token by the test's clock.
func (s *identityServer) Token(
	_ context.Context, authorization secrets.Bytes, audience identity.Audience,
) (workloadapi.Proof, error) {
	var none workloadapi.Proof

	value := strings.TrimPrefix(string(authorization.Reveal()), "Bearer ")

	s.mu.Lock()
	s.calls = append(s.calls, call{at: s.clock.Now(), token: value})
	known, found := s.issued[value]
	s.mu.Unlock()

	if !found || known.audience != audience || s.clock.Now() >= known.end {
		return none, workloadapi.ErrProofRefused
	}

	err := s.checkForm(value, audience)
	if err != nil {
		return none, err
	}

	return workloadapi.Proof{
		WorkloadID: identityWorkload,
		Instance:   1,
		VouchedAt:  known.vouched,
	}, nil
}

// Current is as [workloadapi.Instances] says.
func (s *identityServer) Current(
	context.Context, string, int64,
) (workloads.CurrentInstance, error) {
	return workloads.CurrentInstance{
		ID:           "instance_1",
		ProjectID:    "project_1",
		ModelAccount: true,
	}, nil
}

// WorkloadToken is as [workloadapi.Authority] says.
func (s *identityServer) WorkloadToken(
	_ context.Context, wanted identity.WorkloadToken,
) (identity.Token, error) {
	value, lifetime := s.mint(wanted.Audience, wanted.VouchedAt)

	return identity.Token{
		Value: secrets.NewBytes([]byte(value)), ID: "jti", ExpiresAt: time.Now().Add(lifetime),
	}, nil
}

// WorkloadCertificate is never asked for, because the identity asks for no certificate.
func (s *identityServer) WorkloadCertificate(
	context.Context, string, secrets.Bytes,
) (*x509.Certificate, error) {
	s.tb.Error("the supervisor asked for a certificate")

	return nil, errDown
}

// TrustBundle is as [workloadapi.Authority] says.
func (s *identityServer) TrustBundle(context.Context) ([]byte, error) {
	return s.authority.Bundle(s.tb).Marshal()
}

// wall is the server's time.
func (s *identityServer) wall() time.Time { return s.epoch.Add(s.clock.Now()) }

func (s *identityServer) mint(
	audience identity.Audience,
	vouched time.Time,
) (string, time.Duration) {
	lifetime, service := identity.TokenLifetime, spiffe.Service(audience)
	if audience == identity.AudienceWorkloadAPI {
		lifetime = identity.WorkloadAPITokenLifetime
	}

	subject, err := spiffe.WorkloadID(s.authority.Domain, identityWorkload)
	if err != nil {
		s.tb.Error(err)
	}

	claims := s.authority.TokenClaims(s.tb, subject, service)
	issued := time.Now()
	claims["iat"], claims["exp"] = issued.Unix(), issued.Add(lifetime).Unix()

	if audience == identity.AudienceWorkloadAPI {
		claims[spiffe.ClaimVouchedAt] = vouched.Unix()
	}

	value := s.authority.SignToken(s.tb, s.authority.TokenHeader(), claims).Reveal()

	s.mu.Lock()
	defer s.mu.Unlock()

	s.issued[value] = issuedToken{
		audience: audience,
		end:      s.clock.Now() + lifetime,
		vouched:  vouched,
	}

	return value, lifetime
}

// checkForm runs the server's own checks of a token, unless the test moved the times that the token claims.
func (s *identityServer) checkForm(value string, audience identity.Audience) error {
	_, err := spiffe.CheckWorkloadToken(
		spiffe.NewSecret("Bearer "+value), s.authority.Domain, spiffe.Service(audience),
		s.authority.TokenKeys(),
	)
	if err != nil {
		return fmt.Errorf("%w: %w", workloadapi.ErrProofRefused, err)
	}

	return nil
}

func (s *identityServer) requests() []call {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.calls)
}

// token is what the server knows about a token, with a zero serial if it never signed it.
func (s *identityServer) token(value string) issuedToken {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.issued[value]
}

type identityWorld struct {
	tb        testing.TB
	authority *spiffetest.Authority
	server    *identityServer
	origin    string
}

// grant is what the worker gives now: a new token that says that it vouches now.
func (w *identityWorld) grant() Grant {
	value, lifetime := w.server.mint(identity.AudienceWorkloadAPI, w.server.wall())

	return Grant{
		Token:  serverlink.Token{Value: spiffe.NewSecret(value), Left: lifetime},
		Bundle: w.authority.Bundle(w.tb), Origin: w.origin,
	}
}

// serveWorkloadAPI opens the workload API as the server does, and returns its address.
func (w *identityWorld) serveWorkloadAPI(ctx context.Context) (string, <-chan error) {
	w.tb.Helper()

	var log record

	logger := slog.New(slog.NewTextHandler(&log, nil))

	handler, err := workloadapi.New(workloadapi.Deps{
		Claims: nil, Log: logger,
		API: &workloadapi.API{
			Proofs: w.server, Instances: w.server, Authority: w.server, VouchClock: w.server.wall,
		},
	})
	if err != nil {
		w.tb.Fatal(err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	certificate := w.authority.Server(w.tb)
	server := httpserver.New(logger, mux, httpserver.Options{
		Addresses: []string{loopback},
		TLS: spiffe.WorkloadAPIConfig(
			func() (*tls.Certificate, error) { return certificate, nil },
		),
		Caller: handler.Caller, StopLimit: time.Millisecond,
	})

	err = server.Start(ctx)
	if err != nil {
		w.tb.Fatal(err)
	}

	done := make(chan error, 1)

	go func() { done <- server.Run(ctx) }()

	listening := regexp.MustCompile(`address=(127\.0\.0\.1:\d+)`)

	for late := time.Now().Add(patience); time.Now().Before(late); time.Sleep(time.Millisecond) {
		if found := listening.FindStringSubmatch(log.String()); found != nil {
			return found[1], done
		}
	}

	w.tb.Fatal("the server doesn't listen")

	return "", done
}

// newIdentityWorld starts a server.
func newIdentityWorld(tb testing.TB) *identityWorld {
	tb.Helper()

	clock := serverlinktest.NewClock()
	made := &identityWorld{
		tb: tb, authority: spiffetest.NewAuthority(tb, serverDomain), server: nil, origin: "",
	}
	made.server = &identityServer{
		tb: tb, clock: clock, authority: made.authority,
		issued: map[string]issuedToken{}, epoch: time.Now().Add(-clock.Now()),
	}

	serving, stopServing := context.WithCancel(context.Background())
	address, served := made.serveWorkloadAPI(serving)
	made.origin = "https://" + address

	tb.Cleanup(func() {
		stopServing()

		select {
		case err := <-served:
			if err != nil {
				tb.Log("the server ended with", err)
			}
		case <-time.After(patience):
			tb.Error("the server didn't stop")
		}
	})

	return made
}
