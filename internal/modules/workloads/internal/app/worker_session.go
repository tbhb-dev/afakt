// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	// The session looks at the clock at least this often, because timers stand
	// still while a computer sleeps.
	look = time.Minute
	// The shortest wait between two looks, and from a certificate to its renewal.
	lookAgain, youngest = 100 * time.Millisecond, time.Minute
	// A certificate is renewed at a random moment of this part of its time.
	renewFrom, renewSpread = 0.4, 0.2
)

// Session has the worker's present certificate, renews it, and sends the
// requests of the rest of the worker with it. After [workloads.ErrRemoved] or
// [Session.End], it sends nothing more. It ends no workload.
type Session struct {
	member  Membership
	log     *slog.Logger
	address string
	worker  spiffe.ID
	// trust is what a handshake checks the server with.
	trust atomic.Pointer[spiffe.Bundle]
	ended chan struct{} // Closed once final is set.

	mu      sync.Mutex
	present *connection // The present certificate's, nil before the first.
	refused bool        // The server takes the present one no longer.
	// renewed is closed, and replaced, when a new certificate takes the place of
	// another one.
	renewed chan struct{}
	// doubted has the next renewal use a statement, after one with the present
	// certificate got no answer.
	doubted bool
	renewal chan struct{} // Closed when the renewal under way is over.
	final   error
	// The last failure since a success, how many in a row, when, and the
	// earliest time of the next try.
	failure         error
	failures        int
	failedAt, retry time.Time
}

// connection is a link, with the times of the certificate that it shows. A link
// without one has no times.
type connection struct {
	link          Link
	renewAt, ends time.Time
}

// NewSession returns the session of the worker's server. It fails with
// [ErrNoServer] without one. It sends nothing before [Session.Run] or
// [Session.Do].
func NewSession(member Membership, log *slog.Logger) (*Session, error) {
	var domain spiffe.TrustDomain

	server, err := member.Records.Read()
	if err != nil {
		return nil, err
	}

	session := &Session{
		member: member, log: log, address: server.Address, worker: spiffe.ID{},
		trust: atomic.Pointer[spiffe.Bundle]{}, ended: make(chan struct{}),
		mu: sync.Mutex{}, present: nil, refused: false, renewed: make(chan struct{}),
		doubted: false, renewal: nil, final: nil,
		failure: nil, failures: 0, failedAt: time.Time{}, retry: time.Time{},
	}

	var bundle spiffe.Bundle

	domain, err = spiffe.ParseTrustDomain(server.TrustDomain)
	if err == nil {
		bundle, err = spiffe.ParseBundle(domain, server.TrustBundle)
	}

	if err == nil {
		session.worker, err = spiffe.WorkerID(domain, server.WorkerID)
	}

	if err != nil {
		return nil, fmt.Errorf("read the worker's server: %w", err)
	}

	session.trust.Store(&bundle)

	return session, nil
}

// WorkerID is the ID of the worker that the session is of.
func (s *Session) WorkerID() string { return s.worker.Part() }

// Renewed is closed once a new certificate has taken the place of the one that
// requests show now. A request that stays open goes on with the old one, so a long
// one is opened again then.
func (s *Session) Renewed() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.renewed
}

// End ends the session for good, for this reason. No request leaves after it.
func (s *Session) End(ctx context.Context, reason error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.end(ctx, reason)
}

// Final returns why the session has ended for good, or nil.
func (s *Session) Final() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.final
}

// TrustDomain is the deployment of the worker's server.
func (s *Session) TrustDomain() string { return s.trust.Load().TrustDomain().String() }

// URL is the base URL of the worker API, for a client that sends through
// [Session.Do].
func (s *Session) URL() string { return s.address }

// Run keeps the certificate current until ctx ends, and then returns nil. It
// returns why the session has ended before that: [workloads.ErrRemoved], or
// [ErrNoServer] after the worker left. At its end, it closes the kept connection.
func (s *Session) Run(ctx context.Context) error {
	defer s.hangUp()

	for {
		// A failure is in the log, and the session tries again.
		_, _ = s.current(ctx)

		wait, final := s.pause()
		if final != nil {
			return final
		}

		select {
		case <-ctx.Done():
			return nil
		case <-s.ended:
		case <-time.After(wait):
		}
	}
}

// Do sends a request of the worker API with a current certificate, which it
// renews first if that's due.
func (s *Session) Do(request *http.Request) (*http.Response, error) {
	used, err := s.current(request.Context())
	if err != nil {
		if request.Body != nil {
			_ = request.Body.Close()
		}

		return nil, err
	}

	response, err := used.link.Do(request)
	if err != nil {
		s.heed(request.Context(), used, err)
	}

	return response, err
}

// heed takes in what the answer to a request says about the session.
func (s *Session) heed(ctx context.Context, used *connection, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case errors.Is(err, workloads.ErrRemoved):
		s.end(ctx, workloads.ErrRemoved)
	case errors.Is(err, ErrCertificateRefused) && s.present == used:
		s.refused = true
	}
}

// hangUp closes the kept connection. A request that's open on it finishes.
//
// The HTTP/2 transport lets go of a request that was given up only a moment after
// the request has returned, and keeps its connection until then. So hangUp closes
// once more after that moment.
func (s *Session) hangUp() {
	s.closePresent()
	time.Sleep(lookAgain)
	s.closePresent()
}

func (s *Session) closePresent() {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.present != nil {
		s.present.link.Close()
	}
}

// end ends the session for good. The caller holds mu.
func (s *Session) end(ctx context.Context, final error) {
	if s.final != nil {
		return
	}

	s.final = final
	close(s.ended)

	if s.present != nil {
		s.present.link.Close()
	}

	level := slog.LevelWarn
	if errors.Is(final, ErrNoServer) { // The worker left, which it was told to.
		level = slog.LevelDebug
	}

	s.log.Log(ctx, level, "the worker's session has ended", "error", final)
}

// valid says whether the present certificate can still prove the worker. The
// caller holds mu.
func (s *Session) valid(now time.Time) bool {
	return s.present != nil && !s.refused && now.Before(s.present.ends)
}

// mayTry says whether the wait after a failure is over. A clock that went back
// ends it too. The caller holds mu.
func (s *Session) mayTry(now time.Time) bool {
	return s.failure == nil || !now.Before(s.retry) || now.Before(s.failedAt)
}

// current returns the connection of a certificate that works, after a renewal
// if one is due.
func (s *Session) current(ctx context.Context) (*connection, error) {
	for {
		use, under, err := s.choose()

		switch {
		case use != nil || err != nil:
			return use, err
		case under != nil:
			select {
			case <-under:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		default:
			use, err = s.renew(ctx)

			switch {
			case err == nil:
				return use, nil
			case ctx.Err() != nil:
				return nil, fmt.Errorf("%w: %w", ctx.Err(), err)
			}
			// The next round has the present certificate, or the failure.
		}
	}
}

// choose looks at the wall clock and says what a request does now: it uses a
// connection, it fails, it waits for the renewal under way, or, with none of
// these, it renews. While one renews, or after a failure, the others use the
// present certificate until it ends.
func (s *Session) choose() (*connection, <-chan struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.member.now()
	valid, may := s.valid(now), s.mayTry(now)
	due := !valid || !now.Before(s.present.renewAt)

	switch {
	case s.final != nil:
		return nil, nil, s.final
	case valid && (!due || !may || s.renewal != nil):
		return s.present, nil, nil
	case !may:
		return nil, nil, s.failure
	case s.renewal != nil:
		return nil, s.renewal, nil
	}

	s.renewal = make(chan struct{})

	return nil, nil, nil
}

// pause is how long [Session.Run] waits before it looks at the clock again.
func (s *Session) pause() (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.member.now()

	var next time.Time

	if s.valid(now) {
		next = s.present.renewAt
	}

	if s.failure != nil && next.Before(s.retry) {
		next = s.retry
	}

	return min(max(next.Sub(now), lookAgain), look), s.final
}

// renew gets a certificate for a new key, and makes it the present one.
func (s *Session) renew(ctx context.Context) (*connection, error) {
	next, err := s.certify(ctx)

	s.mu.Lock()
	defer s.mu.Unlock()

	close(s.renewal)
	s.renewal = nil

	switch {
	case s.final != nil || errors.Is(err, workloads.ErrRemoved) || errors.Is(err, ErrNoServer):
		if next != nil {
			next.link.Close()
		}

		s.end(ctx, err) // It keeps the first reason.

		return nil, s.final
	case err != nil:
		s.failed(ctx, err)

		return nil, err
	}

	// New requests use a new connection, and open ones finish on the old.
	if s.present != nil {
		s.present.link.Close()
		close(s.renewed)
		s.renewed = make(chan struct{})
	}

	s.present, s.refused, s.doubted, s.failure, s.failures = next, false, false, nil, 0
	s.log.DebugContext(ctx, "the worker has a new certificate", "ends", next.ends)

	return next, nil
}

// failed sets the time of the next try, and logs a failure that's new. A caller
// that gave up says nothing about the server. The caller holds mu.
func (s *Session) failed(ctx context.Context, err error) {
	if ctx.Err() != nil {
		return
	}

	if s.failure == nil || s.failure.Error() != err.Error() {
		s.log.WarnContext(ctx, "the worker has no new certificate, and tries again", "error", err)
	}

	s.failures++
	s.failure, s.failedAt = err, s.member.now()

	wait := s.member.backoff(s.failures)
	if errors.Is(err, ErrKeyUnavailable) {
		wait = look // A locked keychain waits for a person.
	}

	s.retry = s.failedAt.Add(wait)
}

// certify gets a certificate for a new key, and the connection that shows it.
func (s *Session) certify(ctx context.Context) (*connection, error) {
	server, err := s.member.Records.Read()

	// A worker that has left must not make itself a new lasting key.
	switch {
	case err != nil:
		return nil, err
	case server.WorkerID != s.worker.Part() || server.Address != s.address:
		return nil, ErrNoServer
	}

	key, request, err := s.member.NewRequest()
	if err != nil {
		return nil, err
	}

	issued, err := s.ask(ctx, request)
	if err != nil {
		return nil, timed(err, s.member.now())
	}

	certificate, err := workerCertificate(issued.Certificate, s.worker, key)
	if err == nil {
		err = s.trustNewer(issued.TrustBundle)
	}

	if err != nil {
		return nil, err
	}

	return s.certified(certificate)
}

// ask asks for a certificate, with the present one as the proof, and after its
// end with a statement of the lasting key.
func (s *Session) ask(ctx context.Context, request spiffe.Secret) (Issued, error) {
	var none Issued

	issued, done, err := s.askWithCertificate(ctx, request)
	if done {
		return issued, err
	}

	statement, err := s.member.Key.Statement(ctx, s.worker, request, s.member.now())
	if err != nil {
		return none, fmt.Errorf("%w: %w", ErrKeyUnavailable, err)
	}

	without, err := s.connect(nil)
	if err != nil {
		return none, err
	}

	defer without.link.Close()

	return without.link.Renew(ctx, request, statement)
}

// askWithCertificate asks with the present certificate, if there's one that can
// still be a proof. It's not done if a statement has to prove the worker now.
func (s *Session) askWithCertificate(ctx context.Context, request spiffe.Secret) (
	Issued, bool, error,
) {
	s.mu.Lock()

	var shown *connection
	if s.valid(s.member.now()) && !s.doubted {
		shown = s.present
	}

	s.mu.Unlock()

	var none Issued

	if shown == nil {
		return none, false, nil
	}

	issued, err := shown.link.Renew(ctx, request, spiffe.Secret{})

	s.mu.Lock()
	defer s.mu.Unlock()

	// A server that refuses a certificate at the handshake can also look like a
	// lost answer. The requests keep the certificate, and the next try has a
	// statement.
	s.doubted = errors.Is(err, ErrAnswerLost) && ctx.Err() == nil

	// The server's clock may be ahead, or it may not know the certificate.
	if errors.Is(err, ErrCertificateRefused) {
		s.refused = true

		return none, false, nil
	}

	return issued, true, err
}

// connect makes a connection that shows this certificate, or none.
func (s *Session) connect(certificate *tls.Certificate) (*connection, error) {
	var source spiffe.CertificateSource
	if certificate != nil {
		source = shows(certificate)
	}

	link, err := s.member.Connect(s.address,
		spiffe.ClientConfig(func() spiffe.Bundle { return *s.trust.Load() }, source))
	if err != nil {
		return nil, err
	}

	return &connection{link: link, renewAt: time.Time{}, ends: time.Time{}}, nil
}

// certified is the connection of a certificate, with the moment of its renewal.
func (s *Session) certified(certificate *tls.Certificate) (*connection, error) {
	made, err := s.connect(certificate)
	if err != nil {
		return nil, err
	}

	begins := certificate.Leaf.NotBefore
	made.ends = certificate.Leaf.NotAfter
	part := renewFrom + renewSpread*s.member.Random()
	made.renewAt = begins.Add(time.Duration(part * float64(made.ends.Sub(begins))))

	// A clock that's ahead would otherwise renew over and over.
	if soonest := s.member.now().Add(youngest); made.renewAt.Before(soonest) {
		made.renewAt = soonest
	}

	return made, nil
}

// trustNewer keeps the trust bundle of an answer, unless it's older than the one
// that the worker has. Handshakes use it once it's written down.
func (s *Session) trustNewer(answered jsontext.Value) error {
	var was, now []byte

	present := s.trust.Load()

	next, err := spiffe.ParseBundle(present.TrustDomain(), answered)
	if err == nil {
		now, err = next.Marshal()
	}

	if err == nil {
		was, err = present.Marshal()
	}

	switch {
	case err != nil:
		return fmt.Errorf("read the server's trust bundle: %w", err)
	case next.Sequence() < present.Sequence() || bytes.Equal(was, now):
		return nil
	}

	err = s.member.Records.SetTrustBundle(answered)
	if err != nil {
		return fmt.Errorf("write the server's trust bundle down: %w", err)
	}

	s.trust.Store(&next)

	return nil
}
