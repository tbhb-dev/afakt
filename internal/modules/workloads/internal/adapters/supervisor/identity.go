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
	"go.tbhb.dev/afakt/sdk/go/workload"
)

const (
	// The supervisor renews its token at a random moment from renewFrom to renewTo hundredths of its lifetime.
	renewFrom, renewTo, hundredths = 40, 60, 100
	// After a failure, the next try comes after firstRetry, and then twice as long each time, up to maxRetry. A random
	// part of up to half of each wait comes off.
	firstRetry = time.Second
	maxRetry   = time.Minute
	randomPart = 2
	// requestLimit ends a request for tokens that has no answer.
	requestLimit = 10 * time.Second
)

var (
	// ErrInstanceEnded means that the instance has ended, or that a newer one has its place.
	ErrInstanceEnded = errors.New("the instance has ended")

	errIdentityStopped = errors.New("the supervisor's identity has stopped")
	errGrant           = errors.New(
		"the token, the trust bundle, or the server's address isn't valid",
	)
	errWorker = errors.New("the worker can't give a new token")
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

// Worker is the supervisor's worker, which can get it a new token when the supervisor can't.
type Worker interface {
	// Reissue asks the worker that's connected now. question names what's asked: each new worker gets the same one until
	// there's an answer. It fails with [ErrInstanceEnded] if the server says that the instance has ended or has a newer
	// one, and with any other error if the worker can't answer now.
	Reissue(ctx context.Context, question string) (Grant, error)
	// Connected receives when a new worker has connected.
	Connected() <-chan struct{}
}

// IdentityConfig is what an [Identity] needs.
type IdentityConfig struct {
	Start Grant
	// Models says that the instance's spec has a model account.
	Models bool
	Worker Worker
	// Dial connects to the server, and Connect starts HTTP/2 on the connection, with its pings.
	Dial    func(ctx context.Context, network, address string) (net.Conn, error)
	Connect func(ctx context.Context, conn *tls.Conn) (*http.ClientConn, error)
	Log     io.Writer
	// Clock is the computer's, unless a test sets its own.
	//exhaustruct:optional
	Clock serverlink.Clock
}

// Identity is a supervisor's identity for one instance. It's the [Renewal] of its proxy's link.
type Identity struct {
	config IdentityConfig
	calls  chan chan issued // One for each [Identity.Access] that waits.
	newer  chan serverlink.Access
	// ended closes when the instance has ended, and stopped when [Identity.Run] returns.
	ended, stopped chan struct{}

	// Only Run touches what follows.
	token          spiffe.Secret // For the workload API.
	bundle         spiffe.Bundle
	origin         string
	until, renewAt time.Duration // The token's end, and its renewal.
	refused        bool          // The server answered 401 to the token.
	llm            serverlink.Token
	llmUntil       time.Duration

	waits waits
	// succeeded says that the server has answered with tokens since it last refused one. Only such a refusal starts the
	// waits over.
	succeeded bool
	proxyAt   time.Duration // The earliest time of the next request for the proxy's tokens.
	askAt     time.Duration // The earliest time of the next question to the worker that the identity starts.
	waiting   []chan issued
	link      linking
	flight    *flight
	question  *question
	over      bool
}

// issued is the answer to one [Identity.Access].
type issued struct {
	access serverlink.Access
	err    error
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
		config:    config,
		calls:     make(chan chan issued),
		newer:     make(chan serverlink.Access, 1),
		ended:     make(chan struct{}),
		stopped:   make(chan struct{}),
		token:     spiffe.Secret{},
		bundle:    start.Bundle,
		origin:    start.Origin,
		until:     0,
		renewAt:   0,
		refused:   false,
		llm:       serverlink.Token{Value: spiffe.Secret{}, Left: 0},
		llmUntil:  0,
		waits:     waits{next: 0, until: 0},
		succeeded: true,
		proxyAt:   0,
		askAt:     0,
		waiting:   nil,
		link:      newLinking(),
		flight:    nil,
		question:  nil,
		over:      false,
	}
	made.keep(config.Clock.Now(), start.Token)

	return made, nil
}

// Run renews the identity until ctx ends, and then returns nil at once. It returns [ErrInstanceEnded] once the instance
// has ended, and from then on nothing gives out a token or sends a request.
func (i *Identity) Run(ctx context.Context) error {
	defer close(i.stopped)

	ctx, cancel := context.WithCancel(ctx)
	defer cancel() // It ends each dial, request, and question.

	defer i.link.close()

	for ctx.Err() == nil {
		i.act(ctx)
		i.await(ctx)

		if i.over {
			return i.end()
		}
	}

	return nil
}

// Access gets a set with new tokens for the proxy. Calls at the same time share one request, and two requests are a
// second apart at least. It waits while the supervisor has no token of its own, and returns why a try failed.
func (i *Identity) Access(ctx context.Context) (serverlink.Access, error) {
	got := i.ask(ctx)

	select {
	case <-i.ended: // The end also takes back a set that was on its way.
		return serverlink.Access{
			Origin: "",
			Bundle: spiffe.Bundle{},
			LLM:    nil,
			API:    nil,
		}, ErrInstanceEnded
	default:
		return got.access, got.err
	}
}

// Newer receives each set that the identity gets by itself, with a new trust bundle or server's address.
func (i *Identity) Newer() <-chan serverlink.Access { return i.newer }

// ask hands Run a call, and waits for its answer.
func (i *Identity) ask(ctx context.Context) issued {
	none := issued{
		access: serverlink.Access{Origin: "", Bundle: spiffe.Bundle{}, LLM: nil, API: nil},
		err:    errIdentityStopped,
	}
	answer := make(chan issued, 1)

	select {
	case i.calls <- answer:
	case <-i.stopped:
		return none
	case <-ctx.Done():
		none.err = context.Cause(ctx)

		return none
	}

	select {
	case got := <-answer:
		return got
	case <-i.stopped:
	case <-ctx.Done():
		none.err = context.Cause(ctx)
	}

	return none
}

// expire gives up what has broken or lasted too long.
func (i *Identity) expire(now time.Duration) {
	if i.link.broken() {
		i.link.drop(now)
	}

	if i.flight != nil && now-i.flight.sent >= requestLimit {
		i.flight.cancel()
		i.flight, i.link.spoiled = nil, true
		i.failed(errNoAnswer)
	}
}

// act starts whatever is due now.
func (i *Identity) act(ctx context.Context) {
	now := i.config.Clock.Now()

	i.expire(now)
	i.link.dial(ctx, i.config, i.origin, i.bundle, now)

	// One try at a time, so that no answer can overtake a newer one.
	if i.flight != nil || now < i.waits.until {
		return
	}

	switch {
	case i.needsWorker(now):
		i.askWorker(ctx, now)
	case i.link.conn == nil:
	case now >= i.renewAt:
		i.flight = i.send(ctx, now, workload.Audience(spiffe.ServiceWorkloadAPI))
	case len(i.waiting) > 0 && now >= i.proxyAt:
		i.proxyAt = now + askEvery
		i.flight = i.send(ctx, now, workload.Audience(spiffe.ServiceLLM))
	}
}

// needsWorker says that only the worker can help: the server refused the token, or it has run out.
func (i *Identity) needsWorker(now time.Duration) bool { return i.refused || now >= i.until }

// await takes the next thing that happens.
func (i *Identity) await(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-i.config.Clock.After(i.pause()):
	case call := <-i.calls:
		i.called(call)
	case got := <-i.flight.answered():
		i.answered(got)
	case got := <-i.question.answered():
		i.told(got)
	case got := <-i.link.dialing:
		i.arrived(got)
	case <-i.link.lost:
	case <-i.config.Worker.Connected():
		i.connected()
	}
}

// called takes a call of [Identity.Access].
func (i *Identity) called(call chan issued) {
	i.waiting = append(i.waiting, call)

	if !i.config.Models {
		i.serve() // There's nothing to ask the server for.
	}
}

// connected takes a new connection of the worker.
func (i *Identity) connected() {
	i.waits.startOver()

	if i.question != nil && i.question.open > 0 {
		i.question.send() // The new worker gets the open question too.
	}
}

// pause is how long nothing is due, a second at most: a look at the clock after each such wait also sees the time that
// the computer slept.
func (i *Identity) pause() time.Duration {
	now, pause := i.config.Clock.Now(), askEvery

	for _, at := range []time.Duration{i.waits.until, i.link.at} {
		if at > now {
			pause = min(pause, at-now)
		}
	}

	return pause
}

func (i *Identity) arrived(got dialed) {
	over, err := i.link.arrived(got, i.origin, i.bundle, i.config.Clock.Now())
	if err != nil {
		logLine(i.config.Log, "connect to the server:", err)
	}

	if over {
		i.waits.startOver()
	}
}

func (i *Identity) answered(got answer) {
	sent := i.flight.sent
	i.flight.cancel()
	i.flight = nil

	// An answer that's late by the clock that counts the computer's sleep has a lifetime that nobody knows.
	now := i.config.Clock.Now()
	if now-sent >= requestLimit {
		got.err = errNoAnswer
	}

	i.link.spoiled = got.err != nil

	switch {
	case errors.Is(got.err, ErrInstanceEnded):
		i.over = true
	case errors.Is(got.err, errRefused):
		i.refuse(now)
	case got.err != nil:
		i.failed(got.err)
	default:
		i.succeed(now, got)
	}
}

func (i *Identity) succeed(now time.Duration, got answer) {
	i.waits.startOver()
	i.succeeded = true
	changed := i.trust(got.bundle, i.origin, now)

	if got.audience == workload.Audience(spiffe.ServiceWorkloadAPI) {
		i.keep(now, got.token)

		if changed {
			i.push(now)
		}

		return
	}

	i.llm, i.llmUntil = got.token, now+got.token.Left
	i.serve()
}

// keep takes a new token for the workload API, whose time counts from now.
func (i *Identity) keep(now time.Duration, token serverlink.Token) {
	part := token.Left / hundredths
	i.token, i.until = token.Value, now+token.Left
	i.renewAt = now + part*renewFrom + random(part*(renewTo-renewFrom))
}

// trust takes the trust bundle and the server's address, and says whether they differ from the ones before. A
// connection that was checked against those ends.
func (i *Identity) trust(bundle spiffe.Bundle, origin string, now time.Duration) bool {
	if sameAuthorities(i.bundle, bundle) && i.origin == origin {
		i.bundle = bundle

		return false
	}

	i.bundle, i.origin = bundle, origin
	i.link.drop(now)

	return true
}

func sameAuthorities(a, b spiffe.Bundle) bool {
	return slices.EqualFunc(a.Authorities(), b.Authorities(), (*x509.Certificate).Equal)
}

// refuse notes a 401. The first one after a success starts the waits over, so that the worker hears of it at once.
func (i *Identity) refuse(now time.Duration) {
	if i.succeeded {
		i.succeeded = false
		i.waits.startOver()
	} else {
		i.waits.failed(now)
	}

	i.refused = true
	logLine(
		i.config.Log,
		"renew the workload's identity:",
		errRefused.Error()+", so it asks the worker",
	)
}

// failed notes a try that came to nothing, and tells each caller that waits for it.
func (i *Identity) failed(why error) {
	i.waits.failed(i.config.Clock.Now())
	logLine(i.config.Log, "renew the workload's identity:", why)
	i.reply(
		issued{
			access: serverlink.Access{Origin: "", Bundle: spiffe.Bundle{}, LLM: nil, API: nil},
			err:    why,
		},
	)
}

// set is the proxy's set as it is now.
func (i *Identity) set(now time.Duration) serverlink.Access {
	made := serverlink.Access{Origin: i.origin, Bundle: i.bundle, LLM: nil, API: nil}
	if i.config.Models {
		made.LLM = &serverlink.Token{Value: i.llm.Value, Left: i.llmUntil - now}
	}

	return made
}

// serve gives each caller that waits the proxy's set.
func (i *Identity) serve() {
	i.unpush() // It's older than this set.
	i.reply(issued{access: i.set(i.config.Clock.Now()), err: nil})
}

func (i *Identity) reply(with issued) {
	for _, call := range i.waiting {
		call <- with // Each has room for one.
	}

	i.waiting = nil
}

// push leaves the proxy's set for [Identity.Newer], if it has a token that still works. Without one, the proxy asks.
func (i *Identity) push(now time.Duration) {
	i.unpush()

	if !i.config.Models || now < i.llmUntil {
		i.newer <- i.set(now)
	}
}

// unpush takes back a set that nobody has taken.
func (i *Identity) unpush() {
	select {
	case <-i.newer:
	default:
	}
}

// end reports, once, that the instance has ended.
func (i *Identity) end() error {
	close(i.ended)
	i.unpush()
	i.reply(issued{
		access: serverlink.Access{Origin: "", Bundle: spiffe.Bundle{}, LLM: nil, API: nil},
		err:    ErrInstanceEnded,
	})
	logLine(i.config.Log, "renew the workload's identity:", ErrInstanceEnded)

	return ErrInstanceEnded
}
