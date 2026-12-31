// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The supervisor's identity for one instance (RFC 0023): its token for the workload API, the trust bundle, and the
// server's address. It renews the token, gets its proxy's tokens with it, and asks its worker for a new one when it
// can't renew by itself. Tokens are only in memory. Only the goroutine of [Identity.Run] touches what changes, and it
// waits for nothing in particular: each dial, request, and question runs beside it.

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"slices"
	"time"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

const (
	// After a failure, the next try comes after firstRetry, and then twice as long each time, up to maxRetry. A random
	// part of up to half of each wait comes off.
	firstRetry = time.Second
	maxRetry   = time.Minute
	randomPart = 2
)

var (
	// ErrInstanceEnded means that the instance has ended, or that a newer one has its place.
	ErrInstanceEnded = errors.New("the instance has ended")

	errGrant = errors.New(
		"the token, the trust bundle, or the server's address isn't valid",
	)
)

// Grant is what a supervisor has from its worker: at its start, and again when it can't renew by itself.
type Grant struct {
	// Token is the one for the workload API.
	Token  serverlink.Token
	Bundle spiffe.Bundle
	// Origin is the address of the workload API, such as https://workload-api.example.com:8443.
	Origin string
}

func (g Grant) check() error {
	err := serverlink.Access{Origin: g.Origin, Bundle: g.Bundle, LLM: &g.Token, API: nil}.Check()
	if err != nil || g.Token.Left <= 0 {
		return errGrant
	}

	return nil
}

// IdentityConfig is what an [Identity] needs.
type IdentityConfig struct {
	Start Grant
	// Dial connects to the server, and Connect starts HTTP/2 on the connection, with its pings.
	Dial    func(ctx context.Context, network, address string) (net.Conn, error)
	Connect func(ctx context.Context, conn *tls.Conn) (*http.ClientConn, error)
	Log     io.Writer
	// Clock is the computer's, unless a test sets its own.
	//exhaustruct:optional
	Clock serverlink.Clock
}

// Identity is a supervisor's identity for one instance.
type Identity struct {
	config IdentityConfig
	// stopped closes when [Identity.Run] returns.
	stopped chan struct{}

	// Only Run touches what follows.
	bundle spiffe.Bundle
	origin string

	link linking
}

// waits is the time between tries, which each try for the server or the worker keeps to.
type waits struct {
	next  time.Duration // The wait after the next failure, without its random part.
	until time.Duration // The earliest time of the next try.
}

func (w *waits) failed(now time.Duration) {
	next := cmp.Or(w.next, firstRetry)
	w.until, w.next = now+next-random(next/randomPart), min(dialGrowth*next, maxRetry)
}

func (w *waits) startOver() { *w = waits{next: 0, until: 0} }

// random returns a duration from 0 up to below.
func random(below time.Duration) time.Duration {
	picked, err := rand.Int(rand.Reader, big.NewInt(max(int64(below), 1)))
	if err != nil {
		return 0 // The computer's source of randomness never fails.
	}

	return time.Duration(picked.Int64())
}

// NewIdentity returns the identity that starts with what the worker gave. It does nothing until [Identity.Run].
func NewIdentity(config IdentityConfig) (*Identity, error) {
	err := config.Start.check()
	if err != nil {
		return nil, err
	}

	// The identity keeps only its own copy of the grant.
	var none Grant

	start := config.Start
	config.Start = none
	config.Clock = cmp.Or[serverlink.Clock](config.Clock, serverlink.SystemClock{})
	made := &Identity{
		config:  config,
		stopped: make(chan struct{}),
		bundle:  start.Bundle,
		origin:  start.Origin,
		link:    newLinking(),
	}

	return made, nil
}

// Run keeps the identity's connection to the server until ctx ends, and then returns nil.
func (i *Identity) Run(ctx context.Context) error {
	defer close(i.stopped)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // It ends each dial, request, and question.

	defer i.link.close()

	for ctx.Err() == nil {
		i.act(ctx)
		i.await(ctx)
	}

	return nil
}

// expire gives up what has broken or lasted too long.
func (i *Identity) expire(now time.Duration) {
	if i.link.broken() {
		i.link.drop(now)
	}
}

// act starts whatever is due now.
func (i *Identity) act(ctx context.Context) {
	now := i.config.Clock.Now()

	i.expire(now)
	i.link.dial(ctx, i.config, i.origin, i.bundle, now)
}

// await takes the next thing that happens.
func (i *Identity) await(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-i.config.Clock.After(i.pause()):
	case got := <-i.link.dialing:
		i.arrived(got)
	case <-i.link.lost:
	}
}

// pause is how long nothing is due, a second at most: a look at the clock after each such wait also sees the time that
// the computer slept.
func (i *Identity) pause() time.Duration {
	now, pause := i.config.Clock.Now(), askEvery

	for _, at := range []time.Duration{i.link.at} {
		if at > now {
			pause = min(pause, at-now)
		}
	}

	return pause
}

func (i *Identity) arrived(got dialed) {
	_, err := i.link.arrived(got, i.origin, i.bundle, i.config.Clock.Now())
	if err != nil {
		logLine(i.config.Log, "connect to the server:", err)
	}
}

func sameAuthorities(a, b spiffe.Bundle) bool {
	return slices.EqualFunc(a.Authorities(), b.Authorities(), (*x509.Certificate).Equal)
}
