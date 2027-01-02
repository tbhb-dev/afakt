// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Tests of when a session and a join try, under a clock that the test moves. A
// fake link stands in for the network.

package workerapi_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/jsontext"
	"encoding/pem"
	"errors"
	"fmt"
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
	t         *testing.T
	authority *issuer
	worker    spiffe.ID
	ahead     atomic.Int64 // How far the wall clock is past the timers'.

	mu     sync.Mutex
	server *app.ServerRecord
	away   error // What each request gets in place of an answer.
	locked error // What each use of the lasting key gets.
	tries  []try
	signs  []time.Time
}

func newFake(t *testing.T) *fake {
	t.Helper()

	domain, err := spiffe.ParseTrustDomain(domainName)
	if err != nil {
		t.Fatal(err)
	}

	worker, err := spiffe.WorkerID(domain, firstWorker)
	if err != nil {
		t.Fatal(err)
	}

	authority := newIssuer(t)

	return &fake{
		t: t, authority: authority, worker: worker, ahead: atomic.Int64{}, mu: sync.Mutex{},
		server: &app.ServerRecord{
			Address: "https://worker-api.example.com", TrustDomain: domainName,
			TrustBundle: jsontext.Value(authority.bundle(t, 1)), WorkerID: firstWorker,
		},
		away: nil, locked: nil, tries: nil, signs: nil,
	}
}

func (world *fake) Read() (app.ServerRecord, error) {
	world.mu.Lock()
	defer world.mu.Unlock()

	if world.server == nil {
		return app.ServerRecord{}, app.ErrNoServer
	}

	return *world.server, nil
}

func (world *fake) Write(server app.ServerRecord) error {
	world.mu.Lock()
	defer world.mu.Unlock()

	world.server = &server

	return nil
}

func (world *fake) SetTrustBundle(jsontext.Value) error { return nil }

func (world *fake) Remove() error { return nil }

func (world *fake) Delete(context.Context) error { return nil }

func (world *fake) Key(context.Context) (spiffe.Key, error) {
	return spiffe.NewKey(newKeyPair(world.t)), nil
}

func (world *fake) Statement(context.Context, spiffe.ID, spiffe.Secret, time.Time) (
	spiffe.Secret, error,
) {
	world.mu.Lock()
	defer world.mu.Unlock()

	world.signs = append(world.signs, time.Now())

	return spiffe.NewSecret("made-up-statement"), world.locked
}

func (world *fake) now() time.Time { return time.Now().Add(time.Duration(world.ahead.Load())) }

func (world *fake) member() app.Membership {
	return app.Membership{
		Records:    world,
		Key:        world,
		NewRequest: spiffe.NewRequest,
		Now:        world.now,
		Random:     rand.Float64,
		Connect: func(_ string, config *tls.Config) (app.Link, error) {
			return fakeLink{world: world, proof: config.GetClientCertificate != nil}, nil
		},
	}
}

func (world *fake) set(away, locked error) {
	world.mu.Lock()
	defer world.mu.Unlock()

	world.away, world.locked = away, locked
}

func (world *fake) tried() []try {
	world.mu.Lock()
	defer world.mu.Unlock()

	return slices.Clone(world.tries)
}

func (world *fake) arrive(statement bool) error {
	world.mu.Lock()
	defer world.mu.Unlock()

	world.tries = append(world.tries, try{at: time.Now(), statement: statement})

	return world.away
}

type fakeLink struct {
	world *fake
	proof bool // The link shows a certificate.
}

func (l fakeLink) Join(context.Context, app.JoinMessage) (app.Issued, error) {
	return app.Issued{}, l.world.arrive(true)
}

func (l fakeLink) Renew(_ context.Context, request, _ spiffe.Secret) (app.Issued, error) {
	err := l.world.arrive(!l.proof)
	if err != nil {
		return app.Issued{}, err
	}

	block, _ := pem.Decode([]byte(request.Reveal()))

	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return app.Issued{}, fmt.Errorf("read the request: %w", err)
	}

	leaf := l.world.authority.issue(l.world.t, l.world.worker.String(), csr.PublicKey,
		l.world.now().Add(-10*time.Minute), l.world.now().Add(time.Hour))
	certificate := new(pem.Block)
	certificate.Type, certificate.Bytes = "CERTIFICATE", leaf.Raw

	return app.Issued{
		WorkerID: "", Certificate: string(pem.EncodeToMemory(certificate)),
		TrustBundle: jsontext.Value(l.world.authority.bundle(l.world.t, 1)),
	}, nil
}

func (l fakeLink) Whoami(context.Context) (string, error) { return firstWorker, nil }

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
		spiffetest.FillEncoders(t)
		synctest.Test(t, func(t *testing.T) {
			world := newFake(t)
			ctx, cancel := context.WithCancel(t.Context())
			ended := running(ctx, newSession(world.member()))

			synctest.Wait()
			world.ahead.Add(int64(asleep))
			time.Sleep(time.Minute + time.Second)
			synctest.Wait()

			tries := world.tried()
			if len(tries) != 2 || !tries[1].statement {
				t.Errorf("after %v of sleep: %+v", asleep, tries)
			}

			cancel()

			err := <-ended
			if err != nil {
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

	for i, world := range fakes {
		for _, one := range world.tried() {
			all[i] = append(all[i], one.at.Sub(began))
		}
	}

	return all
}

// busiest returns the most moments that fall into one second.
func busiest(moments []time.Duration) int {
	seconds, most := map[int64]int{}, 0

	for _, moment := range moments {
		second := int64(moment / time.Second)
		seconds[second]++
		most = max(most, seconds[second])
	}

	return most
}

// A certificate is renewed at a random moment between 40% and 60% of its time,
// which is 70 minutes from 10 before its issue: 18 to 32 minutes after that.
func TestCrowdRenewsApart(t *testing.T) {
	t.Parallel()

	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		all := crowd(t, nil, 33*time.Minute)
		renewals := make([]time.Duration, 0, len(all))

		for _, tries := range all {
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
func permitted(t *testing.T, tries []time.Duration) {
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

	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		all := crowd(t, app.ErrServerAway, 10*time.Minute)
		second := make([]time.Duration, 0, len(all))

		for _, tries := range all {
			// Six waits reach the minute, and then there's about one a minute.
			if len(tries) < 15 || len(tries) > 20 {
				t.Fatalf("%d tries in ten minutes", len(tries))
			}

			permitted(t, tries)
			second = append(second, tries[len(tries)-1])
		}

		// Unspread sessions put all 100 in one second; 10 tripped by chance about once in 270 runs.
		if busiest(second) > 20 {
			t.Errorf("%d of the last tries are in one second", busiest(second))
		}
	})
}

// Requests of the rest of the worker don't add to the tries.
func TestRequestsAddNoTries(t *testing.T) {
	t.Parallel()

	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		world := newFake(t)
		world.set(app.ErrServerAway, nil)
		session := newSession(world.member())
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

		tries := world.tried()
		moments := make([]time.Duration, 0, len(tries))

		for _, one := range tries {
			moments = append(moments, one.at.Sub(tries[0].at))
		}

		if len(moments) > 9 {
			t.Errorf("%d tries in two minutes", len(moments))
		}

		permitted(t, moments)
		world.set(nil, nil)
		time.Sleep(time.Minute)
		mustReport(t, session)
	})
}

// A locked keychain at the start is tried again each minute.
func TestLockedKeychain(t *testing.T) {
	t.Parallel()

	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		world := newFake(t)
		world.set(nil, secrets.ErrSecretStoreLocked)

		ctx, cancel := context.WithCancel(t.Context())
		session := newSession(world.member())
		ended := running(ctx, session)

		time.Sleep(5*time.Minute + time.Second)

		_, err := report(t.Context(), session)
		if !errors.Is(err, app.ErrKeyUnavailable) ||
			!errors.Is(err, secrets.ErrSecretStoreLocked) || len(world.tried()) != 0 {
			t.Error(err)
		}

		world.mu.Lock()
		signs := slices.Clone(world.signs)
		world.mu.Unlock()

		if len(signs) != 6 || signs[5].Sub(signs[0]) != 5*time.Minute {
			t.Errorf("signed at %v", signs)
		}

		world.set(nil, nil)
		time.Sleep(time.Minute)
		synctest.Wait()

		if len(world.tried()) != 1 {
			t.Errorf("after the unlock: %+v", world.tried())
		}

		cancel()

		err = <-ended
		if err != nil {
			t.Error(err)
		}
	})
}

// joinAt joins the fake's server, which answers as away says.
func joinAt(ctx context.Context, t *testing.T, world *fake) error {
	t.Helper()

	world.server = nil
	pasted := invitationTo(t, "https://worker-api.example.com", world.authority.bundle(t, 1),
		spiffetest.NewAuthority(t, domainName).JoinToken(t, tokenName))

	_, err := app.NewJoiner(world.member()).Join(ctx, pasted, who("studio"))

	return err
}

// Without an answer, the join goes out again until the token has ended.
func TestJoinUntilTheTokenEnds(t *testing.T) {
	t.Parallel()

	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		world := newFake(t)
		world.set(app.ErrAnswerLost, nil)

		began := time.Now()

		err := joinAt(t.Context(), t, world)
		if took := time.Since(began); !errors.Is(err, app.ErrTokenEnded) ||
			took < 5*time.Minute || took > 6*time.Minute {
			t.Errorf("after %v: %v", took, err)
		}

		tries := world.tried()
		moments := make([]time.Duration, 0, len(tries))

		for _, one := range tries {
			moments = append(moments, one.at.Sub(began))
		}

		permitted(t, moments)
	})
}

// A caller that gives up ends a join.
func TestJoinThatIsGivenUp(t *testing.T) {
	t.Parallel()

	spiffetest.FillEncoders(t)
	synctest.Test(t, func(t *testing.T) {
		world := newFake(t)
		world.set(app.ErrAskAgain, nil)

		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()

		err := joinAt(ctx, t, world)
		if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, app.ErrAskAgain) {
			t.Error(err)
		}
	})
}
