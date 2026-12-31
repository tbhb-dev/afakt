// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// The supervisor's identity for one instance (RFC 0023): what its worker gives it, and the waits between tries.

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"math/big"
	"net"
	"net/http"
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
	// Dial connects to the server, and Connect starts HTTP/2 on the connection, with its pings.
	Dial    func(ctx context.Context, network, address string) (net.Conn, error)
	Connect func(ctx context.Context, conn *tls.Conn) (*http.ClientConn, error)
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
