// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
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
// requests of the rest of the worker with it. After [workloads.ErrRemoved], it
// sends nothing more. It ends no workload.
type Session struct {
	member  Membership
	log     *slog.Logger
	address string
	worker  spiffe.ID
	// trust is what a handshake checks the server with.
	trust atomic.Pointer[spiffe.Bundle]
	ended chan struct{} // Closed once final is set.

	mu      sync.Mutex
	present *certified    // Nil before the first certificate.
	refused bool          // The server takes the present one no longer.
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

// certified is one certificate, with the link that shows it.
type certified struct {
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
		mu: sync.Mutex{}, present: nil, refused: false, doubted: false, renewal: nil, final: nil,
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

// URL is the base URL of the worker API, for a client that sends through
// [Session.Do].
func (s *Session) URL() string { return s.address }

// Run keeps the certificate current until ctx ends, and then returns nil. It
// returns why the session has ended before that: [workloads.ErrRemoved], or
// [ErrNoServer] after the worker left.
func (s *Session) Run(ctx context.Context) error {
	for {
		// A failure is in the log, and the session tries again.
		_, _ = s.link(ctx)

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
	link, err := s.link(request.Context())
	if err != nil {
		if request.Body != nil {
			_ = request.Body.Close()
		}

		return nil, err
	}

	response, err := link.Do(request)
	if err != nil {
		s.heed(request.Context(), link, err)
	}

	return response, err
}

// heed takes in what the answer to a request says about the session.
func (s *Session) heed(ctx context.Context, link Link, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case errors.Is(err, workloads.ErrRemoved):
		s.end(ctx, workloads.ErrRemoved)
	case errors.Is(err, ErrCertificateRefused) && s.present != nil && s.present.link == link:
		s.refused = true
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

	s.log.WarnContext(ctx, "the worker's session has ended", "error", final)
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

// link returns the link of a certificate that works, after a renewal if one is
// due. It looks at the wall clock each time. While one request renews, or after
// a failure, the others use the present certificate until it ends.
func (s *Session) link(ctx context.Context) (Link, error) {
	for {
		s.mu.Lock()

		now := s.member.now()
		valid := s.valid(now)
		due := !valid || !now.Before(s.present.renewAt)

		switch {
		case s.final != nil:
			defer s.mu.Unlock()

			return nil, s.final
		case valid && (!due || !s.mayTry(now) || s.renewal != nil):
			defer s.mu.Unlock()

			return s.present.link, nil
		case !s.mayTry(now):
			defer s.mu.Unlock()

			return nil, s.failure
		}

		under := s.renewal
		if under == nil {
			s.renewal = make(chan struct{})
		}

		s.mu.Unlock()

		if under != nil {
			select {
			case <-under:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}

		link, err := s.renew(ctx)

		switch {
		case err == nil:
			return link, nil
		case ctx.Err() != nil:
			return nil, fmt.Errorf("%w: %w", ctx.Err(), err)
		}
		// The next round has the present certificate, or the failure.
	}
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
func (s *Session) renew(ctx context.Context) (Link, error) {
	next, err := s.certify(ctx)

	s.mu.Lock()
	defer s.mu.Unlock()

	close(s.renewal)
	s.renewal = nil

	switch {
	case s.final != nil:
		if err == nil {
			next.link.Close()
		}

		return nil, s.final
	case errors.Is(err, workloads.ErrRemoved) || errors.Is(err, ErrNoServer):
		s.end(ctx, err)

		return nil, s.final
	case err != nil:
		s.failed(ctx, err)

		return nil, err
	}

	// New requests use a new connection, and open ones finish on the old.
	if s.present != nil {
		s.present.link.Close()
	}

	s.present, s.refused, s.doubted, s.failure, s.failures = &next, false, false, nil, 0
	s.log.DebugContext(ctx, "the worker has a new certificate", "ends", next.ends)

	return next.link, nil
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

// certify asks for a certificate, with the present one as the proof, and after
// its end with a statement of the lasting key.
func (s *Session) certify(ctx context.Context) (certified, error) {
	var none certified

	server, err := s.member.Records.Read()

	// A worker that has left must not make itself a new lasting key.
	switch {
	case err != nil:
		return none, err
	case server.WorkerID != s.worker.Part() || server.Address != s.address:
		return none, ErrNoServer
	}

	key, request, err := s.member.NewRequest()
	if err != nil {
		return none, err
	}

	issued, err := s.ask(ctx, request)
	if err != nil {
		return none, timed(err, s.member.now())
	}

	s.trustNewer(ctx, issued.TrustBundle)

	certificate, err := workerCertificate(issued.Certificate, s.worker, key)
	if err != nil {
		return none, err
	}

	return s.certified(certificate)
}

func (s *Session) ask(ctx context.Context, request spiffe.Secret) (Issued, error) {
	var none Issued

	s.mu.Lock()

	var shown Link
	if s.valid(s.member.now()) && !s.doubted {
		shown = s.present.link
	}

	s.mu.Unlock()

	if shown != nil {
		issued, err := shown.Renew(ctx, request, spiffe.Secret{})

		s.mu.Lock()
		// A server that refuses a certificate at the handshake can also look
		// like a lost answer. The requests keep the certificate, and the next
		// try has a statement.
		s.doubted = errors.Is(err, ErrAnswerLost) && ctx.Err() == nil
		refused := errors.Is(err, ErrCertificateRefused)
		s.refused = s.refused || refused
		s.mu.Unlock()

		// The server's clock may be ahead, or it may not know the certificate.
		if !refused {
			return issued, err
		}
	}

	statement, err := s.member.Key.Statement(ctx, s.worker, request, s.member.now())
	if err != nil {
		return none, fmt.Errorf("%w: %w", ErrKeyUnavailable, err)
	}

	link, err := s.connect(nil)
	if err != nil {
		return none, err
	}

	defer link.Close()

	return link.Renew(ctx, request, statement)
}

// connect makes a link that shows this certificate, or none.
func (s *Session) connect(certificate *tls.Certificate) (Link, error) {
	var source spiffe.CertificateSource
	if certificate != nil {
		source = shows(certificate)
	}

	return s.member.Connect(s.address,
		spiffe.ClientConfig(func() spiffe.Bundle { return *s.trust.Load() }, source))
}

func (s *Session) certified(certificate *tls.Certificate) (certified, error) {
	link, err := s.connect(certificate)
	if err != nil {
		return certified{}, err
	}

	begins, ends := certificate.Leaf.NotBefore, certificate.Leaf.NotAfter
	part := renewFrom + renewSpread*s.member.Random()
	renewAt := begins.Add(time.Duration(part * float64(ends.Sub(begins))))

	// A clock that's ahead would otherwise renew over and over.
	if soonest := s.member.now().Add(youngest); renewAt.Before(soonest) {
		renewAt = soonest
	}

	return certified{link: link, renewAt: renewAt, ends: ends}, nil
}

// trustNewer keeps the trust bundle of an answer, unless it's older than the one
// that the worker has.
func (s *Session) trustNewer(ctx context.Context, answered jsontext.Value) {
	present := s.trust.Load()

	next, err := spiffe.ParseBundle(present.TrustDomain(), answered)

	switch {
	case err != nil:
		s.log.WarnContext(ctx, "the server's trust bundle can't be read", "error", err)

		return
	case next.Sequence() < present.Sequence():
		return
	}

	s.trust.Store(&next)

	err = s.member.Records.SetTrustBundle(answered)
	if err != nil {
		s.log.WarnContext(ctx, "the server's trust bundle isn't written down", "error", err)
	}
}
