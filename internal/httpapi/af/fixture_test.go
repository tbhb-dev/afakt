// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The handler with a stand-in for the module of identity.
package af_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/httpapi/af"
	"go.tbhb.dev/afakt/internal/modules/identity"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	domain   = "test.example.com"
	idA      = "0b6f0a57-6a2d-5c4e-9d3b-1f2a3c4d5e6a"
	idB      = "0b6f0a57-6a2d-5c4e-9d3b-1f2a3c4d5e6b"
	computer = "studio-2.local"

	whoami = "GET /v1/auth/whoami"

	notSignedIn = "401 NotSignedIn"
	noDatabase  = "503 DatabaseUnavailable"
)

var errBroken = errors.New("the stand-in is broken")

// stand is the sign-ins, the authority and the audit records of one server.
type stand struct {
	t    *testing.T
	ca   *spiffetest.Authority
	logs *logBuffer

	mu        sync.Mutex
	keys      map[string]string // The public key of each current sign-in.
	listed    map[string]bool   // The serial numbers of the certificates.
	refusals  []af.Refusal
	database  error // What the database fails with.
	noRecords error // What an audit record fails with.

	// The open requests, as the module keeps them, and what a test does between
	// the steps of a request.
	requests     identity.AFRequests
	afterCheck   func()
	beforeLogout func()
	logoutError  error

	// What each login handed over, and what the next one fails with.
	logins     []identity.AFLogin
	loginError error
}

type logBuffer struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	count, _ := b.text.Write(p) // A buffer never fails.

	return count, nil
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.text.String()
}

// newStand has the handler of one server.
func newStand(t *testing.T) (*stand, *af.Handler) {
	t.Helper()

	made := &stand{
		t:            t,
		ca:           spiffetest.NewAuthority(t, domain),
		logs:         new(logBuffer),
		mu:           sync.Mutex{},
		keys:         map[string]string{},
		listed:       map[string]bool{},
		refusals:     nil,
		database:     nil,
		noRecords:    nil,
		requests:     identity.AFRequests{},
		afterCheck:   func() {},
		beforeLogout: func() {},
		logoutError:  nil,
		logins:       nil,
		loginError:   nil,
	}
	log := slog.New(slog.NewTextHandler(made.logs, nil))

	handler, err := af.NewHandler(af.Deps{
		SignIns: made, Authority: made, Audit: made, Log: log, Now: time.Now,
	})
	if err != nil || handler == nil {
		panic(fmt.Sprint("make the handler: ", err)) // The nil analyzer follows it.
	}

	return made, handler
}

// Bundle implements af.Authority.
func (s *stand) Bundle() (identity.Bundle, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return identity.Bundle{
		TrustDomain: domain, Authorities: []*x509.Certificate{s.ca.Certificate}, Sequence: 1,
	}, nil
}

// TokenKeys implements af.Authority.
func (s *stand) TokenKeys(context.Context) (map[string]crypto.PublicKey, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	key, _ := s.ca.TokenKeys()(s.ca.KeyID)

	return map[string]crypto.PublicKey{s.ca.KeyID: key}, s.database
}

// Login implements af.SignIns.
func (s *stand) Login(
	_ context.Context, login identity.AFLogin,
) (*x509.Certificate, identity.Bundle, error) {
	certificate := s.ca.AF(s.t, login.AFID).Leaf
	bundle, err := s.Bundle()

	s.mu.Lock()
	defer s.mu.Unlock()

	s.logins = append(s.logins, login)

	return certificate, bundle, errors.Join(err, s.loginError)
}

// EnterRequest implements af.SignIns.
func (s *stand) EnterRequest(
	ctx context.Context, afID string, presented *x509.Certificate,
) (context.Context, func()) {
	return s.requests.Enter(ctx, afID, string(presented.RawSubjectPublicKeyInfo))
}

// CheckRequest implements af.SignIns.
func (s *stand) CheckRequest(
	_ context.Context, afID string, presented *x509.Certificate,
) (identity.AFCaller, error) {
	defer s.afterCheck()

	s.mu.Lock()
	defer s.mu.Unlock()

	var caller identity.AFCaller

	switch {
	case s.database != nil:
		return caller, s.database
	case !s.listed[presented.SerialNumber.String()]:
		return caller, errors.Join(identity.ErrAFNotSignedIn, identity.ErrCertificateUnknown)
	case s.keys[afID] != string(presented.RawSubjectPublicKeyInfo):
		return caller, identity.ErrAFNotSignedIn
	}

	caller.ID, caller.Computer, caller.Kind = afID, computer, "superuser"
	caller.CertificateUntil = presented.NotAfter

	return caller, nil
}

func (*stand) Access(context.Context, identity.AFCaller, string, string) error { return nil }

// Refused implements af.Audit.
func (s *stand) Refused(_ context.Context, refusal af.Refusal) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refusals = append(s.refusals, refusal)

	return s.noRecords
}

// issue signs a certificate for the sign-in with this ID, and lists it.
func (s *stand) issue(afID string) *tls.Certificate {
	certificate := s.ca.AF(s.t, afID)
	s.list(afID, certificate.Leaf)

	return certificate
}

// list records a certificate and its key as the current ones of a sign-in, which
// ends the open requests with another key, as a login does.
func (s *stand) list(afID string, certificate *x509.Certificate) {
	s.mu.Lock()
	defer s.mu.Unlock()

	key := string(certificate.RawSubjectPublicKeyInfo)
	s.keys[afID] = key
	s.listed[certificate.SerialNumber.String()] = true
	s.requests.End(afID, key)
}

// delete ends a sign-in, as the server's own user does.
func (s *stand) delete(afID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	delete(s.keys, afID)
	s.requests.End(afID, "")
}

func (s *stand) records() []af.Refusal {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.refusals)
}
