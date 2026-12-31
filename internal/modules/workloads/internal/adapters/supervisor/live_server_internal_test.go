// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// Restartable loopback TLS 1.3 server for live renewal tests, serving the real
// workload API and an LLM token-check route validated against a test clock.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	workloadapi "go.tbhb.dev/afakt/internal/httpapi/workload"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

type liveIssued struct {
	workloadID string
	instance   uint64
	audience   identity.Audience
	end        time.Duration
	vouched    time.Time
}

type liveEntry struct {
	instanceID  string
	ended       atomic.Bool
	credentials []workloads.Credential
}

// liveServer serves the workload API and an LLM token-check route over TLS 1.3 on loopback.
type liveServer struct {
	t         *testing.T
	clock     *serverlinktest.Clock
	authority *spiffetest.Authority
	epoch     time.Time
	address   string
	handler   *http.ServeMux
	caller    func(*http.Request) (httpserver.Caller, error)
	serverLog *record

	holdTokens atomic.Bool
	held       chan struct{}
	release    chan struct{}

	mu        sync.Mutex
	http      *httpserver.Server
	cancel    context.CancelFunc
	served    chan struct{}
	workloads map[string]*liveEntry
	issued    map[string]liveIssued
}

func newLiveServer(t *testing.T, clock *serverlinktest.Clock) *liveServer {
	t.Helper()

	var serverLog record

	made := &liveServer{
		t: t, clock: clock, authority: spiffetest.NewAuthority(t, serverDomain),
		epoch: time.Now(), address: "", handler: nil, caller: nil,
		serverLog:  &serverLog,
		holdTokens: atomic.Bool{}, held: make(chan struct{}, 8), release: make(chan struct{}),
		mu: sync.Mutex{}, http: nil, cancel: nil, served: nil,
		workloads: map[string]*liveEntry{}, issued: map[string]liveIssued{},
	}

	api, err := workloadapi.New(workloadapi.Deps{
		Log: slog.New(slog.NewTextHandler(made.serverLog, nil)),
		API: &workloadapi.API{
			Proofs: made, Instances: made, Requests: noGateway{}, Models: made,
			Authority: made, VouchClock: made.wall,
		},
	})
	if err != nil || api == nil {
		t.Fatal(err)

		return made
	}

	mux := http.NewServeMux()
	api.RegisterHTTP(mux)
	made.handler = mux
	made.caller = api.Caller

	made.start()
	t.Cleanup(made.stop)

	return made
}

// noGateway stands in for the open requests and the gateway of a server, which these
// tests of tokens don't use.
type noGateway struct{}

func (noGateway) EnterRequest(ctx context.Context, _ string) (context.Context, func()) {
	return ctx, func() {}
}

func (noGateway) ServeModelRequest(http.ResponseWriter, *http.Request, string, string) {}

func (noGateway) RefuseModelRequest(writer http.ResponseWriter, status int, _, _ string) {
	writer.WriteHeader(status)
}

func (s *liveServer) Token(
	ctx context.Context, authorization secrets.Bytes, audience identity.Audience,
) (workloadapi.Proof, error) {
	var none workloadapi.Proof

	err := s.waitIfHeld(ctx, audience)
	if err != nil {
		return none, err
	}

	value := strings.TrimPrefix(string(authorization.Reveal()), "Bearer ")

	s.mu.Lock()
	known, found := s.issued[value]
	s.mu.Unlock()

	if !found || known.audience != audience || s.clock.Now() >= known.end {
		return none, workloadapi.ErrProofRefused
	}

	_, err = spiffe.CheckWorkloadToken(
		spiffe.NewSecret("Bearer "+value), s.authority.Domain,
		spiffe.Service(audience), s.authority.TokenKeys(),
	)
	if err != nil {
		return none, workloadapi.ErrProofRefused
	}

	return workloadapi.Proof{
		WorkloadID: known.workloadID, Instance: known.instance, VouchedAt: known.vouched,
	}, nil
}

func (s *liveServer) Current(
	_ context.Context, workloadID string, _ int64,
) (workloads.CurrentInstance, error) {
	s.mu.Lock()
	entry := s.workloads[workloadID]
	s.mu.Unlock()

	if entry == nil || entry.ended.Load() {
		return workloads.CurrentInstance{}, workloads.ErrInstanceNotCurrent
	}

	return workloads.CurrentInstance{
		ID: entry.instanceID, ProjectID: "project_1",
		Stopped: false, LLMProfile: "claude-code:x", Credentials: nil,
	}, nil
}

func (s *liveServer) Credentials(
	_ context.Context, workloadID string, _ int64,
) ([]workloads.Credential, error) {
	s.mu.Lock()
	entry := s.workloads[workloadID]
	s.mu.Unlock()

	if entry == nil || entry.ended.Load() {
		return nil, workloads.ErrInstanceNotCurrent
	}

	return slices.Clone(entry.credentials), nil
}

func (*liveServer) RecordWorkspace(
	context.Context, string, int64, workloads.WorkspaceStatus,
) error {
	return nil
}

func (s *liveServer) WorkloadToken(
	_ context.Context, wanted identity.WorkloadToken,
) (identity.Token, error) {
	value, lifetime := s.mint(
		wanted.WorkloadID, wanted.Instance, wanted.Audience, wanted.VouchedAt,
	)

	return identity.Token{
		Value: secrets.NewBytes([]byte(value)), ID: "jti", ExpiresAt: time.Now().Add(lifetime),
	}, nil
}

func (s *liveServer) WorkloadCertificate(
	context.Context, string, secrets.Bytes,
) (*x509.Certificate, error) {
	s.t.Error("the supervisor asked for a certificate")

	return nil, errDown
}

func (s *liveServer) TrustBundle(context.Context) ([]byte, error) {
	return s.authority.Bundle(s.t).Marshal()
}

func (s *liveServer) wall() time.Time { return s.epoch.Add(s.clock.Now()) }

func (s *liveServer) waitIfHeld(ctx context.Context, audience identity.Audience) error {
	if audience != identity.AudienceWorkloadAPI || !s.holdTokens.Load() {
		return nil
	}

	select {
	case s.held <- struct{}{}:
	default:
	}

	select {
	case <-s.release:
		return nil
	case <-ctx.Done():
		return errors.Join(ctx.Err())
	}
}

func (s *liveServer) start() {
	s.t.Helper()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.http != nil {
		return
	}

	addr := s.address
	if addr == "" {
		addr = loopback
	}

	var startLog record

	cert := s.authority.Server(s.t)
	srv := httpserver.New(
		slog.New(slog.NewTextHandler(&startLog, nil)),
		s.handler,
		httpserver.Options{
			Addresses: []string{addr},
			TLS: spiffe.WorkloadAPIConfig(
				func() (*tls.Certificate, error) { return cert, nil },
			),
			Caller:    s.caller,
			StopLimit: time.Millisecond,
		},
	)

	ctx, cancel := context.WithCancel(context.Background())

	err := srv.Start(ctx)
	if err != nil {
		cancel()
		s.t.Fatal(err)
	}

	served := make(chan struct{})
	s.http, s.cancel, s.served = srv, cancel, served

	go func() { defer close(served); _ = srv.Run(ctx) }()

	listening := regexp.MustCompile(`address=(127\.0\.0\.1:\d+)`)
	for late := time.Now().Add(patience); time.Now().Before(late); time.Sleep(time.Millisecond) {
		if found := listening.FindStringSubmatch(startLog.String()); found != nil {
			s.address = found[1]

			return
		}
	}

	s.t.Fatal("the live server did not listen")
}

func (s *liveServer) stop() {
	s.mu.Lock()
	srv, cancel, served := s.http, s.cancel, s.served
	s.http, s.cancel, s.served = nil, nil, nil
	s.mu.Unlock()

	if srv != nil {
		cancel()
		<-served
	}
}

func (s *liveServer) access(workloadID string) handover.Access {
	s.t.Helper()

	bundle, err := s.authority.Bundle(s.t).Marshal()
	if err != nil {
		s.t.Fatal(err)
	}

	value, lifetime := s.mint(workloadID, 1, identity.AudienceWorkloadAPI, s.wall())

	return handover.Access{
		Origin: "https://" + s.address, TrustDomain: s.authority.Domain.String(),
		TrustBundle: bundle, Token: handover.NewToken(value), ExpiresIn: lifetime,
	}
}

func (s *liveServer) mint(
	workloadID string, inst uint64, audience identity.Audience, vouched time.Time,
) (string, time.Duration) {
	lifetime, service := identity.TokenLifetime, spiffe.Service(audience)
	if audience == identity.AudienceWorkloadAPI {
		lifetime = identity.WorkloadAPITokenLifetime
	}

	subject, err := spiffe.WorkloadID(s.authority.Domain, workloadID)
	if err != nil {
		s.t.Error(err)
	}

	claims := s.authority.TokenClaims(s.t, subject, service)
	issued := time.Now()
	claims["iat"], claims["exp"] = issued.Unix(), issued.Add(lifetime).Unix()

	if audience == identity.AudienceWorkloadAPI {
		claims[spiffe.ClaimVouchedAt] = vouched.Unix()
	}

	value := s.authority.SignToken(s.t, s.authority.TokenHeader(), claims).Reveal()

	s.mu.Lock()
	s.issued[value] = liveIssued{
		workloadID: workloadID, instance: inst, audience: audience,
		end: s.clock.Now() + lifetime, vouched: vouched,
	}
	s.mu.Unlock()

	return value, lifetime
}

// ServeModelRequest answers a request with a token for the models, and names the
// workload that the server took it for.
func (s *liveServer) ServeModelRequest(
	writer http.ResponseWriter, _ *http.Request, workloadID, _ string,
) {
	writer.Header().Set("X-Workload-Id", workloadID)
	writer.WriteHeader(http.StatusOK)
}

// RefuseModelRequest answers a request that gets no model.
func (s *liveServer) RefuseModelRequest(
	writer http.ResponseWriter, status int, _, _ string,
) {
	writer.WriteHeader(status)
}

func (s *liveServer) endWorkload(workloadID string) {
	s.mu.Lock()
	entry := s.workloads[workloadID]
	s.mu.Unlock()

	if entry != nil {
		entry.ended.Store(true)
	}
}

func (s *liveServer) everyToken() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	all := make([]string, 0, len(s.issued))
	for value := range s.issued {
		all = append(all, value)
	}

	return all
}

func TestLiveServerRestartsOnSameAddress(t *testing.T) {
	t.Parallel()

	clock := serverlinktest.NewClock()
	server := newLiveServer(t, clock)
	first := server.address

	server.stop()
	server.start()

	if server.address != first {
		t.Fatalf("address changed on restart: %s != %s", server.address, first)
	}

	got := server.access(identityWorkload)
	if got.Origin != "https://"+first || got.ExpiresIn != identity.WorkloadAPITokenLifetime {
		t.Fatalf("unexpected access: %+v", got)
	}
}
