// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// What must never happen on the way to the server, by the points of the change that brought it.

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/serverlink/serverlinktest"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

// Point 1: nobody can find a token in a log, an error, a message of the proxy, or a printed value.
func TestNoTokenCanBeFoundInALogAnErrorOrAMessage(t *testing.T) {
	t.Parallel()

	var options linkedOptions

	world := newLinked(t, options)
	failures := append(make([]string, 0, 8), troubles(t, world)...)

	set := world.set(92, time.Minute)
	set.API = set.LLM
	failures = append(failures,
		fmt.Sprintf("%v %+v %#v %v %s", set, set, set, set.LLM, set.LLM.Value))

	for name, text := range map[string]string{
		"the supervisor's log": world.supervisorLog.String(),
		"the proxy's log":      world.proxyLog.String(),
		"the proxy's messages": world.said.String(),
		"the errors and texts": strings.Join(failures, "\n"),
	} {
		if text == "" || leaks([]byte(text)) {
			t.Errorf("a token shows in %s, or it's empty: %q", name, text)
		}
	}
}

// troubles has one of each failure happen, and returns the errors that requests got.
func troubles(t *testing.T, world *linked) []string {
	t.Helper()

	got := world.get(nil)
	if got.err != nil {
		t.Fatal(got.err)
	}

	world.server.Answer(serverlinktest.Refuse)

	failures := make([]string, 0, 2)
	failures = append(failures, fmt.Sprint(world.get(nil).err))

	world.server.Answer(nil)

	// A set with a wrong address, and one with a token of a form that no request can have.
	wrong := world.set(90, time.Minute)

	wrong.Origin = "http://" + world.address()
	world.renewal.newer <- wrong

	wrong = world.set(91, time.Minute)

	wrong.LLM = &serverlink.Token{
		Value: spiffe.NewSecret(tokenOf(91) + " and more"),
		Left:  time.Minute,
	}
	world.renewal.newer <- wrong

	world.renewal.fails.Store(true)
	world.server.Stop()

	failures = append(failures, fmt.Sprint(world.get(nil).err))

	eventually(t, 0, func() bool {
		return strings.Contains(world.supervisorLog.String(), "connect to the server") ||
			strings.Contains(world.supervisorLog.String(), "no tokens")
	})

	return failures
}

// Point 1, for the programs: the built proxy gets its tokens, and they're in no argument, variable, or file.
func TestTheProgramsKeepNoToken(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	authority := spiffetest.NewAuthority(t, serverDomain)
	server := serverlinktest.NewServer(t, authority.Server(t))
	renewal := newRenewal(serverlink.SystemClock{}, func(number int) serverlink.Access {
		return serverlink.Access{
			Origin: "https://" + server.Address,
			Bundle: authority.Bundle(t),
			LLM: &serverlink.Token{
				Value: spiffe.NewSecret(tokenOf(number)),
				Left:  time.Minute,
			},
			API: nil,
		}
	})
	fixture.supervisor.Server = &Server{
		Renewal: renewal,
		Dial:    new(net.Dialer).DialContext,
		Clock:   nil,
	}
	fixture.supervisor.OutputDir = fixture.dir

	var log record

	fixture.supervisor.Stderr = &log

	got, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
	if err != nil || got == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(got.Close)

	// The token has less than 90 seconds left, so more sets follow, each once the proxy has the one before.
	eventually(t, 0, func() bool { return len(renewal.asked()) > 1 })

	if connected := server.Connected(); strings.Contains(log.String(), noSet) || connected != 0 {
		t.Errorf("%d connections without a request, and the log %q", connected, log.String())
	}

	state, ok := got.(*session)
	if !ok {
		t.Fatal("unexpected session type")

		return
	}

	fixture.noSecretInProcess(state.proxy.process.Pid)
	fixture.noSecretInFiles()
}

// impostors are certificates of servers that aren't this deployment's.
func impostors() map[string]func(*testing.T, *spiffetest.Authority) *tls.Certificate {
	return map[string]func(*testing.T, *spiffetest.Authority) *tls.Certificate{
		"of another authority": func(t *testing.T, _ *spiffetest.Authority) *tls.Certificate {
			t.Helper()

			return spiffetest.NewAuthority(t, serverDomain).Server(t)
		},
		"with another ID": func(t *testing.T, authority *spiffetest.Authority) *tls.Certificate {
			t.Helper()

			return authority.Workload(t, "01kd2y8m3zf5s9q7v4x6n0t1ab")
		},
		"that has run out": func(t *testing.T, authority *spiffetest.Authority) *tls.Certificate {
			t.Helper()

			return authority.Issue(t, []string{spiffe.ServerID(authority.Domain).String()},
				spiffetest.Ends(time.Now().Add(-time.Minute)))
		},
	}
}

// Point 2: the proxy sends nothing to a server that isn't this deployment's, also when a supervisor connects its next
// socket to somebody else.
func TestNoRequestReachesAnotherServer(t *testing.T) {
	t.Parallel()

	for name, certificate := range impostors() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			verifyNothingReaches(t, certificate)
		})
	}
}

func verifyNothingReaches(
	t *testing.T, certificate func(*testing.T, *spiffetest.Authority) *tls.Certificate,
) {
	t.Helper()

	clock := serverlinktest.NewClock()

	var options linkedOptions

	options.proxyClock = clock
	world := newLinked(t, options)

	first := world.get(nil)
	if first.err != nil {
		t.Fatal(first.err)
	}

	other := serverlinktest.NewServer(t, certificate(t, world.authority))
	world.network.lead(other.Address)
	world.server.Stop()

	// The proxy gets a socket to the other server, and is done with its handshake. Requests ask for it, and one may
	// still go out on the old connection, and fail.
	eventually(t, 0, func() bool {
		go world.get(nil)

		return other.Connected() > 0 ||
			strings.Contains(world.proxyLog.String(), "check the server")
	})

	answered := make(chan outcome, 1)

	go func() { answered <- world.get(nil) }()

	var got outcome

	eventually(t, time.Second, func() bool {
		select {
		case got = <-answered:
			return true
		default:
			return false
		}
	}, clock)

	if !errors.Is(got.err, serverlink.ErrUnavailable) || len(other.Requests()) != 0 {
		t.Errorf("got %+v, and the other server %d requests", got, len(other.Requests()))
	}
}

// Point 3: a guest's request chooses no server, service, or token, and its own Authorization header never arrives.
func TestAGuestsRequestChoosesNothing(t *testing.T) {
	t.Parallel()

	var options linkedOptions

	world := newLinked(t, options)
	both := func(number int) serverlink.Access {
		set := world.set(number, time.Minute*5)
		set.API = &serverlink.Token{
			Value: spiffe.NewSecret("the-token-of-the-api"),
			Left:  time.Minute * 5,
		}

		return set
	}
	world.renewal.use(both)

	world.renewal.newer <- both(1)

	header := http.Header{
		"Authorization":    {"Bearer the-guest's"},
		"authorization":    {"Bearer also-the-guest's"},
		"Host":             {echoSite(t)},
		"X-Forwarded-Host": {"llm.afakt.internal"},
	}

	got := world.get(header)
	if got.err != nil || got.number < 1 {
		t.Fatalf("got %+v", got)
	}

	requests := world.server.Requests()
	last := requests[len(requests)-1]

	if last.Host != world.address() || last.Path != "/v1/llm/requests" ||
		!slices.Equal(last.Header["Authorization"], []string{"Bearer " + tokenOf(got.number)}) {
		t.Errorf("the server got %+v", last)
	}
}

// atMostOneASecond fails the test if two of the times are under a second apart.
func atMostOneASecond(test interface {
	Errorf(format string, args ...any)
}, what string, times []time.Duration,
) {
	for at := 1; at < len(times); at++ {
		if apart := times[at] - times[at-1]; apart < time.Second {
			test.Errorf("%s: two within %s, at %v", what, apart, times)
		}
	}
}

// fakeClocks are the options of a test that sets both clocks.
func fakeClocks() (linkedOptions, *serverlinktest.Clock, *serverlinktest.Clock) {
	var options linkedOptions

	supervisor, proxy := serverlinktest.NewClock(), serverlinktest.NewClock()
	options.supervisorClock, options.proxyClock = supervisor, proxy

	return options, supervisor, proxy
}

// Point 4: a server that refuses everything, with 1,000 requests at once, gets one message and one request for tokens
// in a second at most.
func TestRefusalsAreNoStorm(t *testing.T) {
	t.Parallel()

	options, supervisorClock, proxyClock := fakeClocks()
	world := newLinked(t, options)
	world.server.Answer(serverlinktest.Refuse)

	start := supervisorClock.Now()

	var requests sync.WaitGroup

	for range 1000 {
		requests.Go(func() { _ = world.get(nil) })
	}

	finished := ended(allDone(&requests))

	// 10 seconds pass, in steps of a tenth.
	eventually(t, 100*time.Millisecond, func() bool {
		return finished() && supervisorClock.Now()-start >= 10*time.Second
	}, supervisorClock, proxyClock)

	passed := int((supervisorClock.Now() - start) / time.Second)
	asked := world.renewal.asked()
	atMostOneASecond(t, "requests for tokens", asked)

	refused := world.messages("refused")
	if refused < 1 || refused > passed+1 || refused > len(asked) {
		t.Errorf("%d refusals in %d s, with %d sets", refused, passed, len(asked))
	}

	if most := world.most.Load(); most > 1 {
		t.Errorf("%d dials at once", most)
	}
}

// Point 4: a proxy that asks again and again causes one dial at a time, after 100 ms at first and then after up to 2 s.
func TestDialsStayWithinTheirWaits(t *testing.T) {
	t.Parallel()

	for name, serverless := range map[string]bool{
		"no server": true, "a server that fails the check": false,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			verifyDialWaits(t, serverless)
		})
	}
}

func verifyDialWaits(t *testing.T, serverless bool) {
	t.Helper()

	options, supervisorClock, _ := fakeClocks()
	dial := new(net.Dialer).DialContext

	if serverless {
		dial = func(context.Context, string, string) (net.Conn, error) { return nil, errAway }
	}

	// The first dial waits until the network leads where the test wants it.
	gate := make(chan struct{})
	options.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		<-gate

		return dial(ctx, network, address)
	}

	world := newLinked(t, options)
	other := serverlinktest.NewServer(t, spiffetest.NewAuthority(t, serverDomain).Server(t))
	world.network.lead(other.Address)
	close(gate)

	// Requests ask for the connection over and over. The proxy's clock stands, so they all go on waiting.
	for range 100 {
		go func() { _ = world.get(nil) }()
	}

	const step = 50 * time.Millisecond

	eventually(
		t,
		step,
		func() bool { return len(world.dialTimes()) >= 10 },
		supervisorClock,
	)
	verifyBackoff(t, supervisorClock.Waits(), world.dialTimes())

	if most := world.most.Load(); most != 1 {
		t.Errorf("%d dials at once", most)
	}
}

// verifyBackoff checks that the supervisor waits twice as long before each dial, up to 2 s, and that no dial comes
// before its wait is over. A dial can come later, after a handshake that fails.
func verifyBackoff(t *testing.T, waits, times []time.Duration) {
	t.Helper()

	// The supervisor's other waits are for a second, from one look at its tokens to the next.
	waits = slices.DeleteFunc(waits, func(wait time.Duration) bool { return wait == time.Second })
	want := 100 * time.Millisecond

	for dial, dialed := range times {
		if dial >= len(waits) || waits[dial] != want {
			t.Fatalf("want a wait of %s before dial %d, got the waits %v", want, dial+1, waits)
		}

		if dial > 0 && dialed-times[dial-1] < want {
			t.Errorf(
				"dial %d came too soon: want %s after the one before, at %v",
				dial+1,
				want,
				times,
			)
		}

		want = min(2*want, 2*time.Second)
	}
}

// storm is a world in which anything happens to the way to the server, in any order.
type storm struct {
	world                       *linked
	supervisorClock, proxyClock serverlink.Clock
	refusing                    atomic.Bool
	requests                    sync.WaitGroup
	newer                       int
}

// answer is the server's: a refusal while the storm says so.
func (s *storm) answer(writer http.ResponseWriter, request *http.Request) {
	if s.refusing.Load() {
		serverlinktest.Refuse(writer, request)

		return
	}

	writer.Header().Set("Got-Authorization", request.Header.Get("Authorization"))
}

// happen has one event happen.
func (s *storm) happen(drawn *rapid.T) {
	switch rapid.IntRange(0, 4).Draw(drawn, "event") {
	case 0:
		for range rapid.IntRange(1, 30).Draw(drawn, "requests") {
			s.requests.Go(func() { _ = s.world.get(nil) })
		}
	case 1:
		s.refusing.Store(rapid.Bool().Draw(drawn, "refusing"))
	case 2:
		s.renew()
	case 3:
		s.world.server.Stop()
		s.world.server.Start()
	default:
		for range rapid.IntRange(1, 30).Draw(drawn, "tenths") {
			advance(100*time.Millisecond, s.supervisorClock, s.proxyClock)
			time.Sleep(time.Millisecond)
		}
	}
}

// renew has the renewal get a set by itself.
func (s *storm) renew() {
	select {
	case s.world.renewal.newer <- s.world.set(1000+s.newer, 5*time.Minute):
		s.newer++
	case <-time.After(10 * time.Millisecond): // It's busy with another set.
	}
}

// verify checks the limits, which hold whatever has happened.
func (s *storm) verify(drawn *rapid.T) {
	asked := s.world.renewal.asked()
	atMostOneASecond(drawn, "requests for tokens", asked)

	if refused := s.world.messages("refused"); refused > len(asked)+s.newer {
		drawn.Errorf("%d refusals for %d sets", refused, len(asked)+s.newer)
	}

	dials := s.world.dialTimes()
	for at := 1; at < len(dials); at++ {
		if apart := dials[at] - dials[at-1]; apart < 100*time.Millisecond {
			drawn.Errorf("dials %s apart", apart)
		}
	}

	if most := s.world.most.Load(); most > 1 {
		drawn.Errorf("%d dials at once", most)
	}
}

// Point 4: in any order of requests, refusals, new sets, restarts, and time, the limits hold.
func TestNoOrderOfEventsMakesAStorm(t *testing.T) {
	t.Parallel()

	options, supervisorClock, proxyClock := fakeClocks()
	events := new(storm)
	events.world, events.supervisorClock, events.proxyClock = newLinked(
		t,
		options,
	), supervisorClock, proxyClock
	events.world.server.Answer(events.answer)

	rapid.Check(t, func(drawn *rapid.T) {
		for range rapid.IntRange(1, 12).Draw(drawn, "steps") {
			events.happen(drawn)
		}

		events.verify(drawn)
	})

	eventually(t, time.Second, ended(allDone(&events.requests)), proxyClock)
}

// Point 5: after the server has started again, with tokens that it refuses, the next requests work within 10 s.
func TestRequestsWorkAgainAfterTheServerStartsAgain(t *testing.T) {
	t.Parallel()

	var options linkedOptions

	world := newLinked(t, options)

	var oldest atomic.Int64 // Of the sets whose tokens the server takes.

	world.server.Answer(func(writer http.ResponseWriter, request *http.Request) {
		if int64(numberOf(request.Header.Get("Authorization"))) < oldest.Load() {
			serverlinktest.Refuse(writer, request)

			return
		}

		writer.Header().Set("Got-Authorization", request.Header.Get("Authorization"))
	})

	first := world.get(nil)
	if first.err != nil {
		t.Fatal(first.err)
	}

	proxy := world.link

	world.server.Stop()
	oldest.Store(int64(first.number + 1))

	away := world.get(nil)
	if away.err == nil {
		t.Fatalf("got %+v while the server was away", away)
	}

	world.server.Start()

	took := untilItWorks(t, world)
	if took > 10*time.Second || proxy != world.link {
		t.Errorf("it took %s", took)
	}

	t.Logf("requests worked again after %s", took)
}

// untilItWorks sends requests until one gets an answer, and returns how long that took.
func untilItWorks(t *testing.T, world *linked) time.Duration {
	t.Helper()

	start := time.Now()

	for {
		got := world.get(nil)
		if got.err == nil && got.status == http.StatusOK {
			return time.Since(start)
		}

		if time.Since(start) > 2*patience {
			t.Fatalf("still %+v after %s", got, time.Since(start))
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// talkingProgram connects a program of the guest to a site, and returns what checks that the two still talk.
func talkingProgram(ctx context.Context, t *testing.T, fixture *world) func() {
	t.Helper()

	program, peer := net.Pipe()

	t.Cleanup(func() {
		_ = program.Close()
		_ = peer.Close()
	})

	select {
	case fixture.guest.connections <- &testConnection{host: echoHost, guest: peer}:
	case <-ctx.Done():
		t.Fatal("the proxy takes no connection of the guest")
	}

	return func() {
		t.Helper()

		const said = "still here"

		answer := make([]byte, len(said))

		err := program.SetDeadline(time.Now().Add(patience))
		if err == nil {
			_, err = io.WriteString(program, said)
		}

		if err == nil {
			_, err = io.ReadFull(program, answer)
		}

		if err != nil || string(answer) != said {
			t.Fatal("the guest's connection to the site is gone: ", err)
		}
	}
}

// Point 5: a network that breaks without a word gets noticed, and the guest's other connections go on meanwhile.
func TestRequestsWorkAgainAfterASilentBreak(t *testing.T) {
	t.Parallel()

	_, fixture := newWorld(t, realProxy)
	ctx, stop := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(stop)

	var options linkedOptions

	options.guests, options.outside = signedInGuest(ctx, t, fixture), echoSite(t)
	world := newLinkedTo(t, fixture, options)
	talk := talkingProgram(ctx, t, fixture)
	talk()

	first := world.get(nil)
	if first.err != nil {
		t.Fatal(first.err)
	}

	world.network.cut()

	start := time.Now()

	time.AfterFunc(3*time.Second, world.network.mend)

	for range 5 {
		talk()
		time.Sleep(500 * time.Millisecond)
	}

	untilItWorks(t, world)
	talk()

	// The 10 seconds of the requirement.
	took := time.Since(start)
	if took > 10*time.Second {
		t.Errorf("requests worked again %s after the break", took)
	}

	t.Logf("requests worked again %s after the break", took)
}

// swapping is a world whose sets name one of two servers, each with its own authority.
type swapping struct {
	world       *linked
	servers     []*serverlinktest.Server
	authorities []*spiffetest.Authority

	applied atomic.Int64 // The number of the newest set that the proxy has.
	worked  atomic.Int64
	stop    atomic.Bool
	number  int
	mu      sync.Mutex
	chosen  map[int]int // The server of each set.
}

// request sends requests until stop, each of which may use no set older than the newest one at its start.
func (s *swapping) request(t *testing.T) {
	t.Helper()

	for !s.stop.Load() {
		floor := s.applied.Load()

		got := s.world.get(nil)
		if got.err != nil {
			continue // The connection of the old set ended under it.
		}

		s.worked.Add(1)

		if int64(got.number) < floor {
			t.Errorf("a request used set %d after set %d had arrived", got.number, floor)
		}
	}
}

// give gives the proxy the next set, which names one of the servers.
func (s *swapping) give(t *testing.T, which int) error {
	t.Helper()

	s.number++

	s.mu.Lock()
	s.chosen[s.number] = which
	s.mu.Unlock()

	set := serverlink.Access{
		Origin: "https://" + s.servers[which].Address,
		Bundle: s.authorities[which].Bundle(t),
		LLM: &serverlink.Token{
			Value: spiffe.NewSecret(tokenOf(s.number)),
			Left:  time.Hour,
		},
		API: nil,
	}

	_, err := s.world.manual.give(context.Background(), set, 0)
	if err != nil {
		return err
	}

	s.applied.Store(int64(s.number))

	return nil
}

// verifyServers checks that each server got only the tokens of sets that named it.
func (s *swapping) verifyServers(t *testing.T) {
	t.Helper()

	s.mu.Lock()
	defer s.mu.Unlock()

	for which, server := range s.servers {
		for _, request := range server.Requests() {
			sent := numberOf(request.Header.Get("Authorization"))
			if named := s.chosen[sent]; named != which {
				t.Errorf(
					"server %d got the token of set %d, which named server %d",
					which,
					sent,
					named,
				)
			}
		}
	}
}

func newSwapping(t *testing.T) *swapping {
	t.Helper()

	var options linkedOptions

	options.unserved = true

	made := new(swapping)
	made.world, made.chosen = newLinked(t, options), map[int]int{}

	second := spiffetest.NewAuthority(t, serverDomain)
	made.servers = []*serverlinktest.Server{
		made.world.server,
		serverlinktest.NewServer(t, second.Server(t)),
	}
	made.authorities = []*spiffetest.Authority{made.world.authority, second}

	return made
}

// Point 6: no request that starts after a new set has arrived uses anything of an older one, with requests and new
// sets at the same time.
func TestNoRequestUsesAnOldSetAfterANewOne(t *testing.T) {
	t.Parallel()

	swapped := newSwapping(t)

	var senders sync.WaitGroup

	for range 8 {
		senders.Go(func() { swapped.request(t) })
	}

	t.Cleanup(func() {
		swapped.stop.Store(true)
		senders.Wait()
	})

	which := 0

	rapid.Check(t, func(drawn *rapid.T) {
		for range rapid.IntRange(1, 10).Draw(drawn, "sets") {
			// Most sets name the same server, so that requests go on over its connection while tokens change.
			if rapid.IntRange(0, 7).Draw(drawn, "move") == 0 {
				which = 1 - which
			}

			err := swapped.give(t, which)
			if err != nil {
				drawn.Fatalf("give a set: %v", err)
			}

			time.Sleep(time.Duration(rapid.IntRange(0, 3).Draw(drawn, "pause")) * time.Millisecond)
		}
	})

	// The requests go on with the newest set, also those that run beside the sets.
	eventually(t, 0, func() bool {
		got := swapped.world.get(nil)

		return got.err == nil && got.number == swapped.number && swapped.worked.Load() > 0
	})

	swapped.verifyServers(t)
}

// Point 6: the supervisor asks for new tokens with less than 90 s left, also after the computer has slept.
func TestTheSupervisorAsksForTokensBeforeTheyRunOut(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]struct{ sleep, awake time.Duration }{
		"while it runs":     {sleep: 3*time.Minute + 30*time.Second - 3*time.Second, awake: 3 * time.Second},
		"after three hours": {sleep: 3 * time.Hour, awake: 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			verifyRenewal(t, run.sleep, run.awake)
		})
	}
}

func verifyRenewal(t *testing.T, sleep, awake time.Duration) {
	t.Helper()

	clock := serverlinktest.NewClock()

	var options linkedOptions

	options.supervisorClock = clock
	world := newLinked(t, options)
	sets := func() int { return len(world.renewal.asked()) }

	eventually(t, 0, func() bool { return sets() == 1 })

	// Nothing happens while the first token has 90 seconds or more.
	for range 30 {
		advance(time.Second, clock)
		time.Sleep(2 * time.Millisecond)
	}

	if got := sets(); got != 1 {
		t.Fatalf("%d sets after 30 s", got)
	}

	advance(sleep-30*time.Second, clock)

	if awake != 0 {
		time.Sleep(20 * time.Millisecond)

		if got := sets(); got != 1 {
			t.Fatalf("%d sets with more than 90 s left", got)
		}
	}

	eventually(t, 500*time.Millisecond, func() bool { return sets() == 2 }, clock)
}

// getWhile makes a request, and moves the clocks on until it has its answer.
func getWhile(
	t *testing.T, world *linked, step time.Duration, clocks ...serverlink.Clock,
) outcome {
	t.Helper()

	answered := make(chan outcome, 1)

	go func() { answered <- world.get(nil) }()

	var got outcome

	eventually(t, step, func() bool {
		select {
		case got = <-answered:
			return true
		default:
			return false
		}
	}, clocks...)

	return got
}

// Point 6: after the computer has slept, which moves the clocks of both processes on, a request works again.
func TestARequestWorksAgainAfterASleep(t *testing.T) {
	t.Parallel()

	options, supervisorClock, proxyClock := fakeClocks()
	world := newLinked(t, options)

	// The proxy's clock stands, so that the request doesn't give up while the first socket is on its way.
	first := getWhile(t, world, 100*time.Millisecond, supervisorClock)
	if first.err != nil || first.number != 1 {
		t.Fatalf("got %+v", first)
	}

	// Both sleep for longer than the token lasts.
	advance(3*time.Hour, supervisorClock, proxyClock)

	got := getWhile(t, world, time.Second, supervisorClock)
	if got.err != nil || got.status != http.StatusOK || got.number <= first.number {
		t.Errorf("after the sleep, got %+v", got)
	}
}

// hang never returns, and doesn't watch its context.
func hang(context.Context, string, string) (net.Conn, error) { select {} }

// Point 7: the end of the supervisor ends the proxy at once, whatever dial, handshake, or renewal runs.
func TestAStopDoesNotWait(t *testing.T) {
	t.Parallel()

	for name, run := range map[string]struct {
		dial    func(context.Context, string, string) (net.Conn, error)
		prepare func(*linked)
		// request says whether a request is waiting too.
		request bool
	}{
		"a handshake": {new(net.Dialer).DialContext, func(l *linked) { l.network.cut() }, true},
		"a dial":      {hang, func(*linked) {}, true},
		"a renewal":   {new(net.Dialer).DialContext, func(l *linked) { l.renewal.hangs.Store(true) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			// The first set comes after the test has prepared.
			gate := make(chan struct{})

			var options linkedOptions

			options.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
				<-gate

				return run.dial(ctx, network, address)
			}
			world := newLinked(t, options)
			run.prepare(world)
			close(gate)
			verifyEndsAtOnce(t, world, run.request)
		})
	}
}

// verifyEndsAtOnce ends the supervisor of a world, and checks how long the proxy takes to end.
func verifyEndsAtOnce(t *testing.T, world *linked, waiting bool) {
	t.Helper()

	answered := make(chan outcome, 1)

	go func() { answered <- world.get(nil) }()

	time.Sleep(200 * time.Millisecond)

	start := time.Now()

	world.stop()
	world.orders.close()

	select {
	case err := <-world.ran:
		world.ran <- err
	case <-time.After(patience):
		t.Fatal("the proxy didn't end")
	}

	if took := time.Since(start); took > time.Second {
		t.Errorf("the proxy took %s to end", took)
	}

	if !waiting {
		return
	}

	select {
	case got := <-answered:
		if got.err == nil {
			t.Errorf("got %+v", got)
		}
	case <-time.After(patience):
		t.Error("a request still waits")
	}
}

// Point 7: a stop of the workload ends the proxy at once, while a dial and a renewal hang. The built proxy asks for no
// socket without a request, so one that says it does takes its place for the dial.
func TestAStopOfTheWorkloadEndsTheProxyAtOnce(t *testing.T) {
	t.Parallel()

	t.Run("the built proxy, while a renewal hangs", func(t *testing.T) {
		t.Parallel()

		ctx, fixture := newWorld(t, realProxy)
		stopsAtOnce(ctx, t, fixture, false)
	})

	t.Run("a proxy that asks, while a dial and a renewal hang", func(t *testing.T) {
		t.Parallel()

		ctx, fixture := newBrokenWorld(t, asks)
		stopsAtOnce(ctx, t, fixture, true)
	})
}

func stopsAtOnce(ctx context.Context, t *testing.T, fixture *world, dials bool) {
	t.Helper()

	authority := spiffetest.NewAuthority(t, serverDomain)

	var renewal *testRenewal

	renewal = newRenewal(serverlink.SystemClock{}, func(number int) serverlink.Access {
		// With less than 90 s left, the next request for tokens follows at once, and hangs.
		renewal.hangs.Store(!dials)

		return serverlink.Access{
			Origin: "https://127.0.0.1:1",
			Bundle: authority.Bundle(t),
			LLM: &serverlink.Token{
				Value: spiffe.NewSecret(tokenOf(number)),
				Left:  time.Minute,
			},
			API: nil,
		}
	})

	var dialing atomic.Bool

	fixture.supervisor.Server = &Server{Renewal: renewal, Clock: nil, Dial: func(
		ctx context.Context, network, address string,
	) (net.Conn, error) {
		renewal.hangs.Store(true)
		dialing.Store(true)

		return hang(ctx, network, address)
	}}

	got, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
	if err != nil || got == nil {
		t.Fatal(err)

		return
	}

	eventually(t, 0, func() bool { return dialing.Load() == dials && len(renewal.asked()) > 1 })

	state, ok := got.(*session)
	if !ok {
		t.Fatal("unexpected session type")

		return
	}

	start := time.Now()

	got.Close()
	receive(ctx, t, state.proxy.done)

	if took := time.Since(start); took > time.Second {
		t.Errorf("the proxy took %s to end", took)
	}
}

// An outage is one line in the supervisor's log, however many tries it takes to connect.
func TestOneLineForEachOutage(t *testing.T) {
	t.Parallel()

	var away atomic.Bool

	options, supervisorClock, _ := fakeClocks()
	options.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if away.Load() {
			return nil, errAway
		}

		return new(net.Dialer).DialContext(ctx, network, address)
	}
	world := newLinked(t, options)

	for outage := 1; outage <= 2; outage++ {
		away.Store(true)

		tried := len(world.dialTimes())

		// The proxy's clock stands, so each request waits, once the proxy knows that its connection is gone.
		eventually(t, 100*time.Millisecond, func() bool {
			go world.get(nil)

			return len(world.dialTimes()) >= tried+5
		}, supervisorClock)

		said := world.supervisorLog.String()
		if lines := strings.Count(said, "connect to the server:"); lines != outage {
			t.Fatalf("%d lines for %d outages: %s", lines, outage, said)
		}

		away.Store(false)

		if got := getWhile(t, world, 100*time.Millisecond, supervisorClock); got.err != nil {
			t.Fatal(got.err)
		}

		world.server.Stop()
		world.server.Start()
	}
}
