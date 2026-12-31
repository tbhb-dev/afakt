// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Tests of when a session and a join try, under a clock that the test moves. A
// fake link stands in for the network.

package workerapi_test

import (
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/jsontext"
	"encoding/pem"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/adapters/workerkey"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// try is one request that a fake server got.
type try struct {
	at        time.Time
	statement bool
}

// fake is a worker's file, key, and server, all in memory.
type fake struct {
	t      testing.TB
	ca     *issuer
	worker spiffe.ID
	ahead  atomic.Int64 // How far the wall clock is past the timers'.

	mu     sync.Mutex
	server *app.ServerRecord
	away   error // What each request gets in place of an answer.
	locked error // What each use of the lasting key gets.
	tries  []try
	signs  []time.Time
}

func newFake(t testing.TB) *fake {
	t.Helper()

	domain, err := spiffe.ParseTrustDomain(domainName)
	if err != nil {
		t.Fatal(err)
	}

	worker, err := spiffe.WorkerID(domain, "worker1")
	if err != nil {
		t.Fatal(err)
	}

	ca := newIssuer(t)

	return &fake{
		t: t, ca: ca, worker: worker, ahead: atomic.Int64{}, mu: sync.Mutex{},
		server: &app.ServerRecord{
			Address: "https://worker-api.example.com", TrustDomain: domainName,
			TrustBundle: jsontext.Value(ca.bundle(t, 1)), WorkerID: "worker1",
		},
		away: nil, locked: nil, tries: nil, signs: nil,
	}
}

func (f *fake) now() time.Time { return time.Now().Add(time.Duration(f.ahead.Load())) }

func (f *fake) member() app.Membership {
	return app.Membership{
		Records: f, Key: f, NewRequest: workerkey.NewRequest, Now: f.now, Random: rand.Float64,
		Connect: func(_ string, config *tls.Config) (app.Link, error) {
			return fakeLink{f: f, proof: config.GetClientCertificate != nil}, nil
		},
	}
}

func (f *fake) Read() (app.ServerRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.server == nil {
		return app.ServerRecord{}, app.ErrNoServer
	}

	return *f.server, nil
}

func (f *fake) Write(server app.ServerRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.server = &server

	return nil
}

func (f *fake) SetTrustBundle(jsontext.Value) error { return nil }

func (f *fake) Remove() error { return nil }

func (f *fake) Delete(context.Context) error { return nil }

func (f *fake) Key(context.Context) (crypto.Signer, error) { return newKeyPair(f.t), nil }

func (f *fake) Statement(context.Context, spiffe.ID, spiffe.Secret, time.Time) (
	spiffe.Secret, error,
) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.signs = append(f.signs, time.Now())

	return spiffe.NewSecret("made-up-statement"), f.locked
}

func (f *fake) set(away, locked error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.away, f.locked = away, locked
}

func (f *fake) tried() []try {
	f.mu.Lock()
	defer f.mu.Unlock()

	return slices.Clone(f.tries)
}

func (f *fake) arrive(statement bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.tries = append(f.tries, try{at: time.Now(), statement: statement})

	return f.away
}

type fakeLink struct {
	f     *fake
	proof bool // The link shows a certificate.
}

func (l fakeLink) Join(context.Context, app.JoinMessage) (app.Issued, error) {
	return app.Issued{}, l.f.arrive(true)
}

func (l fakeLink) Renew(_ context.Context, request, _ spiffe.Secret) (app.Issued, error) {
	err := l.f.arrive(!l.proof)
	if err != nil {
		return app.Issued{}, err
	}

	block, _ := pem.Decode([]byte(request.Reveal()))

	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return app.Issued{}, err
	}

	leaf := l.f.ca.issue(l.f.t, l.f.worker.String(), csr.PublicKey,
		l.f.now().Add(-10*time.Minute), l.f.now().Add(time.Hour))
	certificate := new(pem.Block)
	certificate.Type, certificate.Bytes = "CERTIFICATE", leaf.Raw

	return app.Issued{
		WorkerID: "", Certificate: string(pem.EncodeToMemory(certificate)),
		TrustBundle: jsontext.Value(l.f.ca.bundle(l.f.t, 1)),
	}, nil
}

func (l fakeLink) Whoami(context.Context) (string, error) { return "worker1", nil }

func (l fakeLink) Do(*http.Request) (*http.Response, error) {
	response := new(http.Response)
	response.StatusCode, response.Body = http.StatusOK, io.NopCloser(strings.NewReader(""))

	return response, nil
}

func (l fakeLink) Close() {}

// The session looks at the wall clock at least once a minute, so it renews
// after a sleep without any request.
func TestRunLooksAtTheClock(t *testing.T) {
	t.Parallel()

	for _, asleep := range []time.Duration{3 * time.Hour, 30 * 24 * time.Hour} {
		synctest.Test(t, func(t *testing.T) {
			f := newFake(t)
			ctx, cancel := context.WithCancel(t.Context())
			ended := running(ctx, newSession(f.member()))

			synctest.Wait()
			f.ahead.Add(int64(asleep))
			time.Sleep(time.Minute + time.Second)
			synctest.Wait()

			tries := f.tried()
			if len(tries) != 2 || !tries[1].statement {
				t.Errorf("after %v of sleep: %+v", asleep, tries)
			}

			cancel()

			if err := <-ended; err != nil {
				t.Error(err)
			}
		})
	}
}

// crowd runs a hundred sessions that start together, for a time, and returns
// each one's tries, counted from the start.
func crowd(t *testing.T, away error, lasts time.Duration) [][]time.Duration {
	t.Helper()

	const sessions = 100

	began := time.Now()
	ctx, cancel := context.WithCancel(t.Context())
	fakes := make([]*fake, sessions)
	running := new(sync.WaitGroup)

	for i := range fakes {
		fakes[i] = newFake(t)
		fakes[i].away = away
		session := newSession(fakes[i].member())

		running.Go(func() { _ = session.Run(ctx) })
	}

	time.Sleep(lasts)
	cancel()
	running.Wait()

	all := make([][]time.Duration, sessions)

	for i, f := range fakes {
		for _, one := range f.tried() {
			all[i] = append(all[i], one.at.Sub(began))
		}
	}

	return all
}

// busiest returns the most moments that fall into one second.
func busiest(moments []time.Duration) int {
	seconds, most := map[time.Duration]int{}, 0

	for _, moment := range moments {
		second := moment / time.Second
		seconds[second]++
		most = max(most, seconds[second])
	}

	return most
}

// A certificate is renewed at a random moment between 40% and 60% of its time,
// which is 70 minutes from 10 before its issue: 18 to 32 minutes after that.
func TestCrowdRenewsApart(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var renewals []time.Duration

		for _, tries := range crowd(t, nil, 33*time.Minute) {
			if len(tries) != 2 {
				t.Fatalf("a session tried at %v", tries)
			}

			renewals = append(renewals, tries[1])
		}

		first, last := slices.Min(renewals), slices.Max(renewals)
		if first < 18*time.Minute || last > 32*time.Minute || last-first < 10*time.Minute ||
			busiest(renewals) > 5 {
			t.Errorf("from %v to %v, %d in one second", first, last, busiest(renewals))
		}
	})
}

// permitted checks the waits between the tries of one session: a second, then
// twice as long each time up to a minute, each less at most a quarter.
func permitted(t testing.TB, tries []time.Duration) {
	t.Helper()

	wait := time.Second

	for i := 1; i < len(tries); i++ {
		gap := tries[i] - tries[i-1]
		if gap < wait*3/4 || gap > wait+100*time.Millisecond {
			t.Errorf("try %d came %v after the one before, with a wait of %v", i, gap, wait)
		}

		wait = min(2*wait, time.Minute)
	}
}

func TestCrowdWithTheServerAway(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		var second []time.Duration

		for _, tries := range crowd(t, app.ErrServerAway, 10*time.Minute) {
			// Six waits reach the minute, and then there's about one a minute.
			if len(tries) < 15 || len(tries) > 20 {
				t.Fatalf("%d tries in ten minutes", len(tries))
			}

			permitted(t, tries)
			second = append(second, tries[len(tries)-1])
		}

		if busiest(second) > 10 {
			t.Errorf("%d of the last tries are in one second", busiest(second))
		}
	})
}

// Requests of the rest of the worker don't add to the tries.
func TestRequestsAddNoTries(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newFake(t)
		f.set(app.ErrServerAway, nil)
		session := newSession(f.member())
		asked := new(sync.WaitGroup)

		for range 1200 {
			for range 5 {
				asked.Go(func() {
					_, err := report(t.Context(), session)
					if !errors.Is(err, app.ErrServerAway) {
						t.Error(err)
					}
				})
			}

			asked.Wait()
			time.Sleep(100 * time.Millisecond)
		}

		var moments []time.Duration

		for _, one := range f.tried() {
			moments = append(moments, one.at.Sub(f.tried()[0].at))
		}

		if len(moments) > 9 {
			t.Errorf("%d tries in two minutes", len(moments))
		}

		permitted(t, moments)
		f.set(nil, nil)
		time.Sleep(time.Minute)
		mustReport(t, session)
	})
}

// A locked keychain at the start is tried again each minute.
func TestLockedKeychain(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newFake(t)
		f.set(nil, secrets.ErrSecretStoreLocked)
		ctx, cancel := context.WithCancel(t.Context())
		session := newSession(f.member())
		ended := running(ctx, session)

		time.Sleep(5*time.Minute + time.Second)

		_, err := report(t.Context(), session)
		if !errors.Is(err, app.ErrKeyUnavailable) ||
			!errors.Is(err, secrets.ErrSecretStoreLocked) || len(f.tried()) != 0 {
			t.Error(err)
		}

		f.mu.Lock()
		signs := slices.Clone(f.signs)
		f.mu.Unlock()

		if len(signs) != 6 || signs[5].Sub(signs[0]) != 5*time.Minute {
			t.Errorf("signed at %v", signs)
		}

		f.set(nil, nil)
		time.Sleep(time.Minute)
		synctest.Wait()

		if len(f.tried()) != 1 {
			t.Errorf("after the unlock: %+v", f.tried())
		}

		cancel()

		<-ended
	})
}

// joinAt joins the fake's server, which answers as away says.
func joinAt(ctx context.Context, t testing.TB, f *fake) error {
	t.Helper()

	f.server = nil
	pasted := invitationTo(t, "https://worker-api.example.com", f.ca.bundle(t, 1),
		spiffetest.NewAuthority(t, domainName).JoinToken(t, tokenName))

	_, err := app.NewJoiner(f.member()).Join(ctx, pasted, who("studio"))

	return err
}

// Without an answer, the join goes out again until the token has ended.
func TestJoinUntilTheTokenEnds(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newFake(t)
		f.set(app.ErrAnswerLost, nil)
		began := time.Now()

		err := joinAt(t.Context(), t, f)
		if took := time.Since(began); !errors.Is(err, app.ErrTokenEnded) ||
			took < 5*time.Minute || took > 6*time.Minute {
			t.Errorf("after %v: %v", took, err)
		}

		var moments []time.Duration

		for _, one := range f.tried() {
			moments = append(moments, one.at.Sub(began))
		}

		permitted(t, moments)
	})
}

// A caller that gives up ends a join.
func TestJoinThatIsGivenUp(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		f := newFake(t)
		f.set(app.ErrAskAgain, nil)
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()

		err := joinAt(ctx, t, f)
		if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, app.ErrAskAgain) {
			t.Error(err)
		}
	})
}
