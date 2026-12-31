// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build unix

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

	world := newLinked(t, linkedOptions{})

	var failures []string

	if got := world.get(nil); got.err != nil {
		t.Fatal(got.err)
	}

	world.server.Answer(serverlinktest.Refuse)
	failures = append(failures, fmt.Sprint(world.get(nil).err))
	world.server.Answer(nil)

	// A set with a wrong address, and one with a token of a form that no request can have.
	wrong := world.set(90, time.Minute)
	wrong.Origin = "http://" + world.address()
	world.renewal.newer <- wrong

	wrong = world.set(91, time.Minute)
	wrong.LLM = &serverlink.Token{Value: spiffe.NewSecret(tokenOf(91) + " and more"), Left: time.Minute}
	world.renewal.newer <- wrong

	world.renewal.fails.Store(true)
	world.server.Stop()
	failures = append(failures, fmt.Sprint(world.get(nil).err))

	eventually(t, 0, func() bool {
		return strings.Contains(world.supervisorLog.String(), "connect to the server") ||
			strings.Contains(world.supervisorLog.String(), "no tokens")
	})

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

// Point 1, for the programs: the built proxy gets its tokens, and they're in no argument, variable, or file.
func TestTheProgramsKeepNoToken(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	authority := spiffetest.NewAuthority(t, serverDomain)
	server := serverlinktest.NewServer(t, authority.Server(t))
	renewal := &testRenewal{
		mu: sync.Mutex{}, clock: serverlink.SystemClock{}, calls: nil, made: 0, newer: nil,
		set: func(number int) serverlink.Access {
			return serverlink.Access{
				Origin: "https://" + server.Address, Bundle: authority.Bundle(t),
				LLM: &serverlink.Token{Value: spiffe.NewSecret(tokenOf(number)), Left: time.Minute}, API: nil,
			}
		},
	}
	fixture.supervisor.Server = &Server{Renewal: renewal, Dial: new(net.Dialer).DialContext, Clock: nil}
	fixture.supervisor.OutputDir = fixture.dir

	got, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
	if err != nil || got == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(got.Close)

	// The token has less than 90 seconds left, so more sets follow, and the proxy checks the server with them.
	eventually(t, 0, func() bool { return server.Connected() > 0 && len(renewal.asked()) > 1 })

	state, ok := got.(*session)
	if !ok {
		t.Fatal("unexpected session type")

		return
	}

	fixture.noSecretInProcess(state.proxy.process.Pid)
	fixture.noSecretInFiles()
}

// Point 2: the proxy sends nothing to a server that isn't this deployment's, also when a supervisor connects its next
// socket to somebody else.
func TestNoRequestReachesAnotherServer(t *testing.T) {
	t.Parallel()

	for name, certificate := range map[string]func(*testing.T, *spiffetest.Authority) *tls.Certificate{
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
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			clock := serverlinktest.NewClock()
			world := newLinked(t, linkedOptions{proxyClock: clock})

			if got := world.get(nil); got.err != nil {
				t.Fatal(got.err)
			}

			other := serverlinktest.NewServer(t, certificate(t, world.authority))
			world.network.lead(other.Address)
			world.server.Stop()

			// The proxy gets a socket to the other server, and is done with its handshake.
			eventually(t, 0, func() bool {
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
		})
	}
}

// Point 3: a guest's request chooses no server, service, or token, and its own Authorization header never arrives.
func TestAGuestsRequestChoosesNothing(t *testing.T) {
	t.Parallel()

	world := newLinked(t, linkedOptions{})
	both := func(number int) serverlink.Access {
		set := world.set(number, time.Minute*5)
		set.API = &serverlink.Token{Value: spiffe.NewSecret("the-token-of-the-api"), Left: time.Minute * 5}

		return set
	}
	world.renewal.use(both)
	world.renewal.newer <- both(1)

	elsewhere := echoSite(t)
	header := http.Header{
		"Authorization":    {"Bearer the-guest's"},
		"authorization":    {"Bearer also-the-guest's"},
		"Host":             {elsewhere},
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

// refusedCount is how often the proxy has told its supervisor of a refusal, and asked for a socket.
func (l *linked) messages(kind string) int {
	return strings.Count(l.said.String(), `{"type":"`+kind+`"}`)
}

// atMostOneASecond fails the test if two of the times are under a second apart.
func atMostOneASecond(t interface{ Errorf(string, ...any) }, what string, times []time.Duration) {
	for at := 1; at < len(times); at++ {
		if apart := times[at] - times[at-1]; apart < time.Second {
			t.Errorf("%s: two within %s, at %v", what, apart, times)
		}
	}
}

// Point 4: a server that refuses everything, with 1,000 requests at once, gets one message and one request for tokens
// in a second at most.
func TestRefusalsAreNoStorm(t *testing.T) {
	t.Parallel()

	supervisorClock, proxyClock := serverlinktest.NewClock(), serverlinktest.NewClock()
	world := newLinked(t, linkedOptions{supervisorClock: supervisorClock, proxyClock: proxyClock})
	world.server.Answer(serverlinktest.Refuse)

	start := supervisorClock.Now()

	var requests sync.WaitGroup

	for range 1000 {
		requests.Go(func() { _ = world.get(nil) })
	}

	finished := make(chan struct{})

	go func() {
		requests.Wait()
		close(finished)
	}()

	// 10 seconds pass, in steps of a tenth.
	eventually(t, 100*time.Millisecond, func() bool {
		select {
		case <-finished:
			return supervisorClock.Now()-start >= 10*time.Second
		default:
			return false
		}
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

// Point 4: a proxy that asks again and again causes one dial at a time, after 100 ms at first and then after up to 5 s.
func TestDialsStayWithinTheirWaits(t *testing.T) {
	t.Parallel()

	for name, lead := range map[string]func(*testing.T, *linked){
		"no server": func(*testing.T, *linked) {},
		"a server that fails the check": func(t *testing.T, world *linked) {
			t.Helper()

			other := serverlinktest.NewServer(t, spiffetest.NewAuthority(t, serverDomain).Server(t))
			world.network.lead(other.Address)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			supervisorClock, proxyClock := serverlinktest.NewClock(), serverlinktest.NewClock()
			dial := new(net.Dialer).DialContext

			if name == "no server" {
				dial = func(context.Context, string, string) (net.Conn, error) { return nil, errNoModelSocket }
			}

			// The first set arrives when the test says so, so that the network leads there before.
			gate := make(chan struct{})
			world := newLinked(t, linkedOptions{
				supervisorClock: supervisorClock, proxyClock: proxyClock,
				dial: func(ctx context.Context, network, address string) (net.Conn, error) {
					<-gate

					return dial(ctx, network, address)
				},
			})
			lead(t, world)
			close(gate)

			const step = 50 * time.Millisecond

			// Requests ask for the connection over and over.
			for range 100 {
				go func() { _ = world.get(nil) }()
			}

			eventually(t, step, func() bool { return len(world.dialTimes()) >= 10 }, supervisorClock, proxyClock)

			times := world.dialTimes()
			want := 200 * time.Millisecond

			for at := 1; at < len(times); at++ {
				apart := times[at] - times[at-1]
				if apart < want || apart > want+10*step {
					t.Errorf("dial %d came %s after the one before, want %s: %v", at+1, apart, want, times)
				}

				want = min(2*want, 5*time.Second)
			}

			if most := world.most.Load(); most != 1 {
				t.Errorf("%d dials at once", most)
			}
		})
	}
}

// Point 4: in any order of requests, refusals, new sets, restarts, and time, the limits hold.
func TestNoOrderOfEventsMakesAStorm(t *testing.T) {
	t.Parallel()

	supervisorClock, proxyClock := serverlinktest.NewClock(), serverlinktest.NewClock()
	world := newLinked(t, linkedOptions{supervisorClock: supervisorClock, proxyClock: proxyClock})

	var refusing atomic.Bool

	world.server.Answer(func(writer http.ResponseWriter, request *http.Request) {
		if refusing.Load() {
			serverlinktest.Refuse(writer, request)

			return
		}

		writer.Header().Set("Got-Authorization", request.Header.Get("Authorization"))
	})

	var (
		requests sync.WaitGroup
		newer    int
		ends     atomic.Int64
	)

	defer func() {
		done := make(chan struct{})

		go func() {
			requests.Wait()
			close(done)
		}()

		eventually(t, time.Second, func() bool {
			select {
			case <-done:
				return true
			default:
				return false
			}
		}, proxyClock)
	}()

	rapid.Check(t, func(rt *rapid.T) {
		for range rapid.IntRange(1, 12).Draw(rt, "steps") {
			switch rapid.IntRange(0, 4).Draw(rt, "event") {
			case 0:
				for range rapid.IntRange(1, 30).Draw(rt, "requests") {
					requests.Go(func() {
						_ = world.get(nil)

						ends.Add(1)
					})
				}
			case 1:
				refusing.Store(rapid.Bool().Draw(rt, "refusing"))
			case 2:
				newer++
				select {
				case world.renewal.newer <- world.set(1000+newer, 5*time.Minute):
				case <-time.After(10 * time.Millisecond): // It's busy with another set.
					newer--
				}
			case 3:
				world.server.Stop()
				world.server.Start()
			default:
				by := time.Duration(rapid.IntRange(1, 30).Draw(rt, "tenths")) * 100 * time.Millisecond
				for range by / (100 * time.Millisecond) {
					advance(100*time.Millisecond, supervisorClock, proxyClock)
					time.Sleep(time.Millisecond)
				}
			}
		}

		asked := world.renewal.asked()
		atMostOneASecond(rt, "requests for tokens", asked)

		if refused := world.messages("refused"); refused > len(asked)+newer {
			rt.Errorf("%d refusals for %d sets", refused, len(asked)+newer)
		}

		dials := world.dialTimes()
		for at := 1; at < len(dials); at++ {
			if apart := dials[at] - dials[at-1]; apart < 100*time.Millisecond {
				rt.Errorf("dials %s apart", apart)
			}
		}

		if most := world.most.Load(); most > 1 {
			rt.Errorf("%d dials at once", most)
		}
	})
}

// Point 5: after the server has started again, with tokens that it refuses, the next requests work within 10 s.
func TestRequestsWorkAgainAfterTheServerStartsAgain(t *testing.T) {
	t.Parallel()

	world := newLinked(t, linkedOptions{})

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

	if got := world.get(nil); got.err == nil {
		t.Fatalf("got %+v while the server was away", got)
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

// Point 5: a network that breaks without a word gets noticed, and the guest's other connections go on meanwhile.
func TestRequestsWorkAgainAfterASilentBreak(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	ctx, stop := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	t.Cleanup(stop)

	world := newLinkedTo(t, fixture, linkedOptions{guests: signedInGuest(ctx, t, fixture), outside: echoSite(t)})

	// A program of the guest talks to a site.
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

	talk := func() {
		t.Helper()

		err := program.SetDeadline(time.Now().Add(patience))
		if err == nil {
			_, err = io.WriteString(program, "still here")
		}

		answer := make([]byte, len("still here"))
		if err == nil {
			_, err = io.ReadFull(program, answer)
		}

		if err != nil || string(answer) != "still here" {
			t.Fatal("the guest's connection to the site is gone: ", err)
		}
	}
	talk()

	if got := world.get(nil); got.err != nil {
		t.Fatal(got.err)
	}

	world.network.cut()

	start := time.Now()

	talk()

	time.AfterFunc(3*time.Second, world.network.mend)

	for range 4 {
		time.Sleep(500 * time.Millisecond)
		talk()
	}

	untilItWorks(t, world)
	talk()

	// The 10 seconds of the requirement, and one for a busy computer.
	if took := time.Since(start); took > 11*time.Second {
		t.Errorf("requests worked again %s after the break", took)
	} else {
		t.Logf("requests worked again %s after the break", took)
	}
}

// Point 6: no request that starts after a new set has arrived uses anything of an older one, with requests and new
// sets at the same time.
func TestNoRequestUsesAnOldSetAfterANewOne(t *testing.T) {
	t.Parallel()

	world := newLinked(t, linkedOptions{unserved: true})
	second := spiffetest.NewAuthority(t, serverDomain)
	servers := []*serverlinktest.Server{world.server, serverlinktest.NewServer(t, second.Server(t))}
	authorities := []*spiffetest.Authority{world.authority, second}
	serving := world.manual

	var (
		applied atomic.Int64 // The number of the newest set that the proxy has.
		number  int
		lock    sync.Mutex
		chosen  = map[int]int{} // The server of each set.
		stop    atomic.Bool
		senders sync.WaitGroup
		worked  atomic.Int64
	)

	for range 8 {
		senders.Go(func() {
			for !stop.Load() {
				floor := applied.Load()

				got := world.get(nil)
				if got.err != nil {
					continue // The connection of the old set ended under it.
				}

				worked.Add(1)

				if int64(got.number) < floor {
					t.Errorf("a request used set %d after set %d had arrived", got.number, floor)
				}
			}
		})
	}

	t.Cleanup(func() {
		stop.Store(true)
		senders.Wait()
	})

	rapid.Check(t, func(rt *rapid.T) {
		for range rapid.IntRange(1, 10).Draw(rt, "sets") {
			which := rapid.IntRange(0, 1).Draw(rt, "server")
			number++

			lock.Lock()
			chosen[number] = which
			lock.Unlock()

			set := serverlink.Access{
				Origin: "https://" + servers[which].Address, Bundle: authorities[which].Bundle(t),
				LLM: &serverlink.Token{Value: spiffe.NewSecret(tokenOf(number)), Left: time.Hour}, API: nil,
			}

			_, err := serving.give(world.ctx, set, 0)
			if err != nil {
				rt.Fatalf("give set %d: %v", number, err)
			}

			applied.Store(int64(number))
			time.Sleep(time.Duration(rapid.IntRange(0, 3).Draw(rt, "pause")) * time.Millisecond)
		}
	})

	// The requests go on with the newest set.
	eventually(t, 0, func() bool {
		got := world.get(nil)

		return got.err == nil && got.number == number
	})

	for which, server := range servers {
		for _, request := range server.Requests() {
			sent := numberOf(request.Header.Get("Authorization"))

			lock.Lock()
			named := chosen[sent]
			lock.Unlock()

			if named != which {
				t.Errorf("server %d got the token of set %d, which named server %d", which, sent, named)
			}
		}
	}

	if worked.Load() == 0 {
		t.Error("no request worked")
	}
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

			clock := serverlinktest.NewClock()
			world := newLinked(t, linkedOptions{supervisorClock: clock})

			eventually(t, 0, func() bool { return len(world.renewal.asked()) == 1 })

			// Nothing happens while the first token has 90 seconds or more.
			for range 30 {
				advance(time.Second, clock)
				time.Sleep(2 * time.Millisecond)
			}

			if got := len(world.renewal.asked()); got != 1 {
				t.Fatalf("%d sets after 30 s", got)
			}

			advance(run.sleep-30*time.Second, clock)

			if run.awake != 0 {
				time.Sleep(20 * time.Millisecond)

				if got := len(world.renewal.asked()); got != 1 {
					t.Fatalf("%d sets with more than 90 s left", got)
				}
			}

			eventually(t, 500*time.Millisecond, func() bool { return len(world.renewal.asked()) == 2 }, clock)
		})
	}
}

// Point 7: the end of the supervisor ends the proxy at once, whatever dial, handshake, or renewal runs.
func TestAStopDoesNotWait(t *testing.T) {
	t.Parallel()

	for name, prepare := range map[string]func(*linked){
		"a handshake": func(l *linked) { l.network.cut() },
		"a dial":      func(*linked) {},
		"a renewal":   func(l *linked) { l.renewal.hangs.Store(true) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var options linkedOptions

			if name == "a dial" {
				options.dial = func(context.Context, string, string) (net.Conn, error) {
					select {} // It doesn't even watch its context.
				}
			}

			// The first set comes after the test has prepared.
			gate := make(chan struct{})
			dial := options.dial
			options.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
				<-gate

				if dial != nil {
					return dial(ctx, network, address)
				}

				return new(net.Dialer).DialContext(ctx, network, address)
			}

			world := newLinked(t, options)
			prepare(world)
			close(gate)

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

			if name != "a renewal" {
				select {
				case got := <-answered:
					if got.err == nil {
						t.Errorf("got %+v", got)
					}
				case <-time.After(patience):
					t.Error("a request still waits")
				}
			}
		})
	}
}

// Point 7: a stop of the workload ends the built proxy at once, while a dial and a renewal hang.
func TestAStopOfTheWorkloadEndsTheProxyAtOnce(t *testing.T) {
	t.Parallel()

	ctx, fixture := newWorld(t, realProxy)
	authority := spiffetest.NewAuthority(t, serverDomain)
	renewal := &testRenewal{
		mu: sync.Mutex{}, clock: serverlink.SystemClock{}, calls: nil, made: 0, newer: nil,
		set: func(number int) serverlink.Access {
			// With less than 90 s left, the next request for tokens follows at once, and hangs.
			return serverlink.Access{
				Origin: "https://127.0.0.1:1", Bundle: authority.Bundle(t),
				LLM: &serverlink.Token{Value: spiffe.NewSecret(tokenOf(number)), Left: time.Minute}, API: nil,
			}
		},
	}

	var dialing atomic.Bool

	fixture.supervisor.Server = &Server{Renewal: renewal, Clock: nil, Dial: func(
		context.Context, string, string,
	) (net.Conn, error) {
		renewal.hangs.Store(true)
		dialing.Store(true)

		select {}
	}}

	got, err := fixture.supervisor.Supervise(ctx, fixture.instance(ctx, http.StatusOK))
	if err != nil || got == nil {
		t.Fatal(err)

		return
	}

	eventually(t, 0, func() bool { return dialing.Load() && len(renewal.asked()) > 1 })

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
