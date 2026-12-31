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
	"io"
	"log/slog"
	"net"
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
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	identityWorkload = "01kd2y8m3zf5s9q7v4x6n0t1ab"
	// startText is in the worker's and the server's own errors, which mustn't reach anybody.
	startText = "what-only-the-other-side-says"
)

var (
	errWorkerAway = errors.New("the worker is away")
	errDown       = errors.New("nothing listens")
	errStandIn    = errors.New("the stand-in is broken")
)

// How the server and the worker of a test behave.
const (
	answers  = iota // As they should.
	refuses         // 401, or no worker.
	breaks          // 503.
	holds           // Nothing until the test says so.
	hasEnded        // The instance is over.
	deaf            // Nothing, not even at the end of the call.
)

// issuedToken is what the server knows about a token that it signed.
type issuedToken struct {
	serial   int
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

	how atomic.Int32 //exhaustruct:optional
	// skew moves the times that a token claims, as a host's time that jumped would see them.
	skew atomic.Int64 //exhaustruct:optional
	// vouchAge, if set, is how long ago the server takes each vouching to be.
	vouchAge atomic.Int64 //exhaustruct:optional
	// epoch is the server's time when the test's clock stood at nothing, so that its 24 hours pass with that clock.
	epoch   time.Time
	release chan struct{} // Lets one held request go.

	mu     sync.Mutex //exhaustruct:optional
	issued map[string]issuedToken
	calls  []call //exhaustruct:optional
}

// Token is as [workloadapi.Proofs] says, with the end of a token by the test's clock.
func (s *identityServer) Token(
	ctx context.Context, authorization secrets.Bytes, audience identity.Audience,
) (workloadapi.Proof, error) {
	var none workloadapi.Proof

	value := strings.TrimPrefix(string(authorization.Reveal()), "Bearer ")

	s.mu.Lock()
	s.calls = append(s.calls, call{at: s.clock.Now(), token: value})
	known, found := s.issued[value]
	s.mu.Unlock()

	err := s.misbehave(ctx, value)
	if err != nil {
		return none, err
	}

	if !found || known.audience != audience || s.clock.Now() >= known.end {
		return none, workloadapi.ErrProofRefused
	}

	err = s.checkForm(value, audience)
	if err != nil {
		return none, err
	}

	vouched := known.vouched
	if age := time.Duration(s.vouchAge.Load()); age != 0 {
		vouched = s.wall().Add(-age)
	}

	return workloadapi.Proof{WorkloadID: identityWorkload, Instance: 1, VouchedAt: vouched}, nil
}

// Current is as [workloadapi.Instances] says.
func (s *identityServer) Current(
	context.Context, string, int64,
) (workloads.CurrentInstance, error) {
	if s.how.Load() == hasEnded {
		return workloads.CurrentInstance{}, workloads.ErrInstanceNotCurrent
	}

	return workloads.CurrentInstance{
		ID:         "instance_1",
		ProjectID:  "project_1",
		LLMProfile: "claude-code:x", Stopped: false, Credentials: nil,
	}, nil
}

// Credentials is as [workloadapi.Instances] says.
func (*identityServer) Credentials(
	context.Context, string, int64,
) ([]workloads.Credential, error) {
	return nil, nil
}

// RecordWorkspace is as [workloadapi.Instances] says.
func (*identityServer) RecordWorkspace(
	context.Context, string, int64, workloads.WorkspaceStatus,
) error {
	return nil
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
	issued := time.Now().Add(time.Duration(s.skew.Load()))
	claims["iat"], claims["exp"] = issued.Unix(), issued.Add(lifetime).Unix()

	if audience == identity.AudienceWorkloadAPI {
		claims[spiffe.ClaimVouchedAt] = vouched.Unix()
	}

	value := s.authority.SignToken(s.tb, s.authority.TokenHeader(), claims).Reveal()

	s.mu.Lock()
	defer s.mu.Unlock()

	s.issued[value] = issuedToken{
		serial: len(
			s.issued,
		) + 1,
		audience: audience,
		end:      s.clock.Now() + lifetime,
		vouched:  vouched,
	}

	return value, lifetime
}

// misbehave does what the test has told the server to do with a request. Its errors quote the token, which mustn't
// reach the caller.
func (s *identityServer) misbehave(ctx context.Context, value string) error {
	switch s.how.Load() {
	case refuses:
		return fmt.Errorf("%w: %s %s", workloadapi.ErrProofRefused, startText, value)
	case breaks:
		return fmt.Errorf("%w: %s %s", errStandIn, startText, value)
	case holds:
		select {
		case <-s.release:
		case <-ctx.Done():
			return fmt.Errorf("a held request: %w", context.Cause(ctx))
		}
	}

	return nil
}

// checkForm runs the server's own checks of a token, unless the test moved the times that the token claims.
func (s *identityServer) checkForm(value string, audience identity.Audience) error {
	if s.skew.Load() != 0 {
		return nil
	}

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

// every returns each token that the server signed.
func (s *identityServer) every() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	all := make([]string, 0, len(s.issued))
	for value := range s.issued {
		all = append(all, value)
	}

	return all
}

// wire is what the identity dials through. A cut one has no connection, as with a server that restarts.
type wire struct {
	clock   serverlink.Clock
	address string

	mu   sync.Mutex //exhaustruct:optional
	down bool       //exhaustruct:optional
	// hangs is for each dial, whatever its context says.
	hangs bool            //exhaustruct:optional
	open  []net.Conn      //exhaustruct:optional
	dials []time.Duration //exhaustruct:optional
}

func (w *wire) dial(ctx context.Context, network, _ string) (net.Conn, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.dials = append(w.dials, w.clock.Now())

	if w.hangs {
		w.mu.Unlock()

		select {} // It doesn't even watch its context.
	}

	if w.down {
		return nil, errDown
	}

	conn, err := new(net.Dialer).DialContext(ctx, network, w.address)
	if err != nil {
		return nil, fmt.Errorf("dial the server: %w", err)
	}

	w.open = append(w.open, conn)

	return conn, nil
}

func (w *wire) cut() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.down = true

	for _, conn := range w.open {
		_ = conn.Close()
	}

	w.open = nil
}

func (w *wire) mend() {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.down = false
}

// testWorker is the supervisor's worker.
type testWorker struct {
	world     *identityWorld
	connected chan struct{}
	how       atomic.Int32 //exhaustruct:optional
	// returned counts the calls that hung and have their answer, and left is how long its tokens say that they work,
	// if that isn't their lifetime.
	returned atomic.Int32 //exhaustruct:optional
	left     atomic.Int64 //exhaustruct:optional

	mu    sync.Mutex //exhaustruct:optional
	asked []string   //exhaustruct:optional
	held  []heldCall //exhaustruct:optional
}

// heldCall is a call to the worker that hangs, with the grant that the worker had when the call came.
type heldCall struct {
	answer chan told
	grant  Grant
}

// Reissue is as [Worker] says.
func (w *testWorker) Reissue(ctx context.Context, question string) (Grant, error) {
	var none Grant

	answer, how := make(chan told, 1), w.how.Load()
	w.note(question, answer, how)

	switch how {
	case refuses:
		return none, fmt.Errorf(
			"%w: %s %s",
			errWorkerAway,
			startText,
			strings.Join(w.world.server.every(), " "),
		)
	case hasEnded:
		return none, ErrInstanceEnded
	case deaf:
		select {}
	case holds:
		return w.wait(ctx, answer)
	default:
		return w.give(), nil
	}
}

// Connected is as [Worker] says.
func (w *testWorker) Connected() <-chan struct{} { return w.connected }

// note records a call, and keeps one that hangs, with the grant that the worker has now.
func (w *testWorker) note(question string, answer chan told, how int32) {
	var made Grant
	if how == holds {
		made = w.world.grant()
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	w.asked = append(w.asked, question)

	if how == holds {
		w.held = append(w.held, heldCall{answer: answer, grant: made})
	}
}

func (w *testWorker) wait(ctx context.Context, answer <-chan told) (Grant, error) {
	var none Grant

	select {
	case got := <-answer:
		defer w.returned.Add(1)

		return got.grant, got.err
	case <-ctx.Done():
		return none, fmt.Errorf("a call that hangs: %w", context.Cause(ctx))
	}
}

func (w *testWorker) give() Grant {
	made := w.world.grant()
	if left := w.left.Load(); left != 0 {
		made.Token.Left = time.Duration(left)
	}

	return made
}

func (w *testWorker) questions() []string {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.asked)
}

// answer gives the call with this index, among those that hang, its answer.
func (w *testWorker) answer(index int, got told) {
	w.mu.Lock()
	defer w.mu.Unlock()

	w.held[index].answer <- got
}

// deliver gives a call that hangs its answer, and waits until the identity has had the chance to take it. A call that
// has its answer, or whose question is over, gets nothing.
func (w *identityWorld) deliver(index int, answer told) {
	before := w.worker.returned.Load()

	select {
	case w.worker.hanging()[index].answer <- answer:
	default:
		return
	}

	// A call whose question is over doesn't return an answer.
	for range 20 {
		if w.worker.returned.Load() > before {
			break
		}

		time.Sleep(time.Millisecond)
	}

	time.Sleep(2 * time.Millisecond)
	w.pass(time.Second)
}

// hanging returns the calls so far that hang or have been answered.
func (w *testWorker) hanging() []heldCall {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.held)
}

// glance is what an identity has, as seen between two of its steps.
type glance struct {
	now                               time.Duration //exhaustruct:optional
	flight, dialing, connected, needs bool          //exhaustruct:optional
	open, waiting                     int           //exhaustruct:optional
	until, renewAt, sent              time.Duration //exhaustruct:optional
	token                             spiffe.Secret //exhaustruct:optional
}

// watched is a clock that also looks at the identity each time it waits, which its own goroutine does between two
// steps.
type watched struct {
	*serverlinktest.Clock

	subject atomic.Pointer[Identity]
	// creeps makes the clock move on at each look, as a computer's does.
	creeps atomic.Bool

	mu      sync.Mutex
	seen    glance
	changed chan struct{}
	// sends is when each request left the identity, and asks when each call to the worker did.
	sends, asks []time.Duration
}

// Now is as [serverlink.Clock] says.
func (w *watched) Now() time.Duration {
	if w.creeps.Load() {
		w.Advance(time.Microsecond)
	}

	return w.Clock.Now()
}

// After is as [serverlink.Clock] says. The timer comes before the look, so that a test that has seen the look can't
// move the clock between the two.
func (w *watched) After(wait time.Duration) <-chan time.Time {
	fires := w.Clock.After(wait)

	if subject := w.subject.Load(); subject != nil {
		w.look(subject)
	}

	return fires
}

func (w *watched) look(subject *Identity) {
	seen := glance{
		now: w.Now(), flight: subject.flight != nil, dialing: subject.link.dialing != nil,
		connected: subject.link.conn != nil, needs: subject.needsWorker(w.Now()), open: 0,
		waiting: len(subject.waiting), until: subject.until, renewAt: subject.renewAt, sent: 0,
		token: subject.token,
	}
	if subject.question != nil {
		seen.open = subject.question.open
	}

	if subject.flight != nil {
		seen.sent = subject.flight.sent
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if seen.flight && (len(w.sends) == 0 || w.sends[len(w.sends)-1] != seen.sent) {
		w.sends = append(w.sends, seen.sent)
	}

	for range seen.open - w.seen.open {
		w.asks = append(w.asks, seen.now)
	}

	w.seen = seen
	close(w.changed)
	w.changed = make(chan struct{})
}

// tries is when each request and each question left the identity.
func (w *watched) tries() ([]time.Duration, []time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return slices.Clone(w.sends), slices.Clone(w.asks)
}

func (w *watched) latest() (glance, <-chan struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.seen, w.changed
}

// failer is what a test and a run of rapid have.
type failer interface {
	Fatalf(format string, args ...any)
	Errorf(format string, args ...any)
}

type identityWorld struct {
	tb        testing.TB
	fail      failer
	clock     *watched
	authority *spiffetest.Authority
	server    *identityServer
	wire      *wire
	worker    *testWorker
	log       record //exhaustruct:optional
	origin    string
	identity  *Identity
	ran       chan error
	stop      context.CancelFunc
	close     func()
}

type identityOptions struct {
	// noModels is for an instance without a model account.
	noModels bool //exhaustruct:optional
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
		Log: logger,
		API: &workloadapi.API{
			Proofs: w.server, Instances: w.server, Requests: noGateway{},
			Models: noGateway{}, Authority: w.server, VouchClock: w.server.wall,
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

// newIdentityWorld starts a server and an identity that has its first token from the worker.
func newIdentityWorld(tb testing.TB, fail failer, options identityOptions) *identityWorld {
	tb.Helper()

	clock := &watched{
		Clock:   serverlinktest.NewClock(),
		subject: atomic.Pointer[Identity]{},
		creeps:  atomic.Bool{},
		mu:      sync.Mutex{},
		seen:    glance{},
		changed: make(chan struct{}),
		sends:   nil,
		asks:    nil,
	}
	made := &identityWorld{
		tb: tb, fail: fail, clock: clock, authority: spiffetest.NewAuthority(tb, serverDomain),
		server: nil, wire: nil, worker: nil, origin: "", identity: nil, ran: make(chan error, 1),
		stop: nil, close: nil,
	}
	made.server = &identityServer{
		tb: tb, clock: clock, authority: made.authority, release: make(chan struct{}),
		issued: map[string]issuedToken{}, epoch: time.Now().Add(-clock.Now()),
	}
	made.worker = &testWorker{world: made, connected: make(chan struct{})}

	serving, stopServing := context.WithCancel(context.Background())
	address, served := made.serveWorkloadAPI(serving)
	made.origin = "https://" + address
	made.wire = &wire{clock: clock, address: address}

	subject, err := NewIdentity(IdentityConfig{
		Start: made.grant(), Models: !options.noModels, Worker: made.worker, Dial: made.wire.dial,
		Connect: serverlink.StartHTTP2, Log: &made.log, Clock: clock,
	})
	if err != nil {
		tb.Fatal(err)
	}

	ctx, stop := context.WithCancel(context.Background())
	made.identity, made.stop = subject, stop
	clock.subject.Store(subject)

	go func() { made.ran <- subject.Run(ctx) }()

	made.close = sync.OnceFunc(func() {
		stop()
		made.wire.cut() // So that the server doesn't wait for a connection.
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

	made.until("the identity has its connection", func(seen glance) bool { return seen.connected })

	return made
}

func startIdentity(t *testing.T, options identityOptions) *identityWorld {
	t.Helper()

	made := newIdentityWorld(t, t, options)
	t.Cleanup(made.close)

	return made
}

// until waits for a look at the identity that says so, without moving the clock. An identity that has stopped isn't
// waited for.
func (w *identityWorld) until(what string, done func(glance) bool) {
	late := time.After(patience)

	for {
		seen, changed := w.clock.latest()
		if done(seen) {
			return
		}

		select {
		case <-changed:
		case <-w.identity.stopped:
			return
		case <-time.After(time.Millisecond): // What the server has can change without a new look.
		case <-late:
			w.fail.Fatalf(
				"it didn't happen: %s; the identity is %+v and logged:\n%s",
				what,
				seen,
				w.log.String(),
			)

			return
		}
	}
}

// idle says that the identity has done all that's due, apart from waiting for a server or a worker that hangs.
func (w *identityWorld) idle(seen glance) bool {
	switch {
	case seen.now != w.clock.Now() || seen.dialing:
		return false
	case seen.open > 0 && w.worker.how.Load() != holds && w.worker.how.Load() != deaf:
		return false
	case !seen.flight:
		return true
	case w.server.how.Load() != holds:
		return false
	}

	calls := w.server.requests()

	return len(calls) > 0 && calls[len(calls)-1].at >= seen.sent // It has reached the server.
}

// pass moves the clock on by at least a second, and waits until the identity has done what was due.
func (w *identityWorld) pass(by time.Duration) {
	w.clock.Advance(by)
	w.until("the identity is idle", w.idle)
}

// elapse passes this much time in steps.
func (w *identityWorld) elapse(all, step time.Duration) {
	for gone := time.Duration(0); all-gone >= time.Second; gone += step {
		w.pass(min(step, all-gone))
	}
}

// eventually moves the clock on in steps of a second or more until done says so.
func (w *identityWorld) eventually(what string, step time.Duration, done func() bool) {
	late := time.Now().Add(patience)

	for !done() {
		if time.Now().After(late) {
			w.fail.Fatalf("it didn't happen: %s; the identity logged:\n%s", what, w.log.String())

			return
		}

		w.pass(step)
		time.Sleep(time.Millisecond) // What the identity has started gets to run.
	}
}

// got is what one [Identity.Access] came to.
type got struct {
	access serverlink.Access //exhaustruct:optional
	err    error             //exhaustruct:optional
}

// access asks for the proxy's set, and returns where the answer comes.
func (w *identityWorld) access(ctx context.Context) <-chan got {
	answer := make(chan got, 1)

	go func() {
		access, err := w.identity.Access(ctx)
		answer <- got{access: access, err: err}
	}()

	return answer
}

// await takes the answer of an Access.
func (w *identityWorld) await(answer <-chan got) got {
	select {
	case made := <-answer:
		return made
	case <-time.After(patience):
		w.fail.Fatalf("Access didn't return; the identity logged:\n%s", w.log.String())

		return got{}
	}
}

// fresh is the proxy's set now, moving the clock on only while the answer takes its time.
func (w *identityWorld) fresh() got {
	answer := w.access(context.Background())

	for late := time.Now().Add(patience); time.Now().Before(late); w.pass(time.Second) {
		select {
		case made := <-answer:
			return made
		case <-time.After(20 * time.Millisecond):
		}
	}

	w.fail.Fatalf("no set for the proxy; the identity logged:\n%s", w.log.String())

	return got{}
}

// serialOf is the number of the proxy's token in a set, in the order that the server signed them, and checks that
// the server still takes it.
func (w *identityWorld) serialOf(access serverlink.Access) int {
	if access.LLM == nil {
		w.fail.Fatalf("the set has no token for models")

		return 0
	}

	known := w.server.token(access.LLM.Value.Reveal())
	if known.audience != identity.AudienceModels {
		w.fail.Fatalf("the set's token isn't one for models")
	}

	return known.serial
}

// noTokenIn fails if a text has a token that the server signed.
func (w *identityWorld) noTokenIn(where, text string) {
	for _, value := range w.server.every() {
		if strings.Contains(text, value) {
			w.fail.Errorf(
				"a token is in %s: %s",
				where,
				strings.ReplaceAll(text, value, "THE-TOKEN"),
			)

			return
		}
	}
}

var _ io.Writer = (*record)(nil)
