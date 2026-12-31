// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// What must never happen to the supervisor's identity, and how it keeps its token and its proxy's tokens fresh.

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// The identity is what the proxy's link renews with.
var _ Renewal = (*Identity)(nil)

const (
	apiLife       = 15 * time.Minute
	proxyLifetime = 5 * time.Minute
	day           = 24 * time.Hour
)

// atLeast is the shortest that the wait after the failure with this number can be, from 0 up.
func atLeast(number int) time.Duration {
	return min(firstRetry<<min(number, 20), maxRetry) / 2
}

// spaced fails if two tries are closer than the waits allow, from the first failure on.
func spaced(t *testing.T, what string, tries []time.Duration) {
	t.Helper()

	for index := 1; index < len(tries); index++ {
		if gap := tries[index] - tries[index-1]; gap < atLeast(index-1) {
			t.Errorf("%s: try %d came %s after the one before, and the waits allow %s at least: %v",
				what, index+1, gap, atLeast(index-1), tries)

			return
		}
	}
}

func TestIdentityRenewsAtARandomMomentOfTheMiddleFifth(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})
	moments := make(map[time.Duration]bool)

	for range 20 {
		seen, _ := world.clock.latest()
		issued := seen.until - apiLife
		after := seen.renewAt - issued
		moments[after] = true

		if after < apiLife*2/5 || after > apiLife*3/5 {
			t.Fatalf("a renewal is due after %s of %s", after, apiLife)
		}

		before := len(world.server.requests())
		world.elapse(seen.renewAt-world.clock.Now()-time.Second, time.Minute)

		if now := len(world.server.requests()); now != before {
			t.Fatal("it renewed before the moment that it drew")
		}

		world.eventually("a renewal", time.Second, func() bool {
			now, _ := world.clock.latest()

			return now.token.Reveal() != seen.token.Reveal()
		})
	}

	if len(moments) < 15 {
		t.Errorf("20 renewals had only %d different moments", len(moments))
	}
}

func TestIdentityGivesTheProxyOneTokenForModels(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{})
	got := world.fresh()

	if got.err != nil || got.access.Check() != nil || got.access.API != nil ||
		got.access.Origin != world.origin || got.access.LLM.Left != proxyLifetime {
		t.Fatalf("got %+v, %v", got.access, got.err)
	}

	world.serialOf(got.access)

	for _, made := range world.server.requests() {
		if known := world.server.token(made.token); known.audience != "workload-api" {
			t.Errorf("a request showed a token for %s", known.audience)
		}
	}
}

func TestIdentityWithoutAModelAccountAsksForNoToken(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})
	got := world.fresh()

	if got.err != nil || got.access.LLM != nil || got.access.API != nil ||
		len(world.server.requests()) != 0 {
		t.Fatalf(
			"got %+v, %v, after %d requests",
			got.access,
			got.err,
			len(world.server.requests()),
		)
	}
}

// What the worker changed reaches the proxy: with its next set, or at once while its token still works.
func TestIdentityPushesWhatTheWorkerChanged(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{})
	moved := strings.Replace(world.origin, "127.0.0.1", "localhost", 1)

	moveAfterTheTokenRanOut(t, world, moved)
	moveBackWhileTheProxysTokenWorks(t, world)
}

func moveAfterTheTokenRanOut(t *testing.T, world *identityWorld, moved string) {
	t.Helper()

	first := world.fresh()

	world.worker.how.Store(holds)
	world.server.how.Store(refuses)
	world.clock.Advance(apiLife)
	world.eventually(
		"a question",
		time.Second,
		func() bool { return len(world.worker.questions()) == 1 },
	)
	world.server.how.Store(answers)

	grant := world.grant()
	grant.Origin = moved
	world.worker.answer(0, told{grant: grant, err: nil})
	world.until("the identity has the answer", func(seen glance) bool { return !seen.needs })

	select {
	case pushed := <-world.identity.Newer():
		t.Fatalf("it pushed a set with a token that has run out: %+v", pushed)
	default:
	}

	if got := world.fresh(); got.err != nil || got.access.Origin != moved ||
		world.serialOf(got.access) <= world.serialOf(first.access) {
		t.Fatalf("got %+v, %v", got.access, got.err)
	}
}

// The change goes to the proxy without its asking.
func moveBackWhileTheProxysTokenWorks(t *testing.T, world *identityWorld) {
	t.Helper()

	seen, _ := world.clock.latest()
	world.elapse(seen.renewAt-world.clock.Now()-proxyLifetime+time.Minute, time.Minute)

	if got := world.fresh(); got.err != nil {
		t.Fatal(got.err)
	}

	back := world.grant()
	world.server.how.Store(refuses)
	seen, _ = world.clock.latest()
	world.clock.Advance(max(seen.renewAt-world.clock.Now(), time.Second))
	world.eventually("a refusal of the renewal and a question", time.Second, func() bool {
		return len(world.worker.questions()) == 2
	})
	world.server.how.Store(answers)
	world.worker.answer(1, told{grant: back, err: nil})

	select {
	case pushed := <-world.identity.Newer():
		if pushed.Origin != world.origin || pushed.LLM == nil || pushed.LLM.Left <= 0 {
			t.Errorf("pushed %+v", pushed)
		}
	case <-time.After(patience):
		t.Fatal("the proxy got no set with the new address")
	}
}

func TestIdentityTriesAgainWithLongerWaits(t *testing.T) {
	t.Parallel()

	for name, set := range map[string]func(*identityWorld){
		"a server that answers 503":    func(w *identityWorld) { w.server.how.Store(breaks) },
		"a server that doesn't answer": func(w *identityWorld) { w.server.how.Store(holds) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := startIdentity(t, identityOptions{noModels: true})
			set(world)
			// The token lasts 15 minutes, so the tries of the next 4 minutes after the first are all of the renewal.
			world.clock.Advance(9 * time.Minute)
			world.elapse(4*time.Minute, time.Second)

			sends, _ := world.clock.tries()
			spaced(t, name, sends)

			// At most 1+2+4+8+16+32 seconds, then a minute each, and 10 seconds for each try without an answer.
			if len(sends) < 5 {
				t.Errorf("%d tries in 4 minutes: %v", len(sends), sends)
			}

			// A minute at most, and 10 seconds for a try without an answer, and then a new connection.
			for index := 1; index < len(sends); index++ {
				if gap := sends[index] - sends[index-1]; gap > maxRetry+requestLimit+maxDial {
					t.Errorf("a wait of %s", gap)
				}
			}
		})
	}
}

func TestIdentityDoublesItsWaitsUpToAMinute(t *testing.T) {
	t.Parallel()

	var tries waits

	differ := make(map[time.Duration]bool)

	for range 100 {
		tries.startOver()

		for number, most := range []time.Duration{
			time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second,
			time.Minute, time.Minute,
		} {
			tries.failed(time.Hour)

			wait := tries.until - time.Hour
			differ[wait] = true

			if wait > most || wait < most/2 {
				t.Fatalf(
					"the wait after failure %d is %s, and it should be up to %s",
					number+1,
					wait,
					most,
				)
			}
		}
	}

	if len(differ) < 100 {
		t.Errorf("800 waits had only %d lengths", len(differ))
	}
}

// Three things start the waits over.
func TestIdentityStartsItsWaitsOver(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct{ before, happen func(*identityWorld) }{
		"a new connection to the server": {
			// The server was away for a while.
			func(w *identityWorld) {
				w.wire.cut()
				w.until("the connection is gone", func(seen glance) bool { return !seen.connected })
				w.elapse(30*time.Second, time.Second)
				w.server.how.Store(answers)
			},
			func(w *identityWorld) { w.wire.mend() },
		},
		"a new connection of the worker": {
			func(w *identityWorld) { w.server.how.Store(answers) },
			func(w *identityWorld) { w.worker.connected <- struct{}{} },
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := startIdentity(t, identityOptions{noModels: true})
			world.server.how.Store(breaks)
			world.clock.Advance(9 * time.Minute)
			world.elapse(3*time.Minute, time.Second)

			// The next try is up to a minute away.
			world.eventually("a try", time.Second, func() bool {
				calls := world.server.requests()

				return calls[len(calls)-1].at == world.clock.Now()
			})
			world.pass(time.Second)

			test.before(world)

			before, start := len(world.server.requests()), world.clock.Now()
			test.happen(world)
			world.eventually("a try at once", time.Second, func() bool {
				return len(world.server.requests()) > before
			})

			if waited := world.server.requests()[before].at - start; waited > maxDial+time.Second {
				t.Errorf("it waited %s\n%s", waited, world.log.String())
			}
		})
	}
}

// The first 401 after a success is heard by the worker at once, however long the waits were. The next ones keep to
// them.
func TestIdentityStartsItsWaitsOverAtTheFirstRefusalOnly(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})
	world.server.how.Store(breaks)
	world.clock.Advance(9 * time.Minute)
	world.elapse(3*time.Minute, time.Second)
	world.server.how.Store(refuses)

	world.eventually(
		"a question",
		time.Second,
		func() bool { return len(world.worker.questions()) > 0 },
	)

	sends, asks := world.clock.tries()
	if after := asks[0] - sends[len(sends)-1]; after > time.Second {
		t.Errorf("the worker heard of the refusal %s after it", after)
	}

	refused := len(sends) - 1

	world.elapse(4*time.Minute, time.Second)
	sends, asks = world.clock.tries()
	spaced(t, "requests after a refusal", sends[refused+1:])
	spaced(t, "questions after a refusal", asks[1:])
}

// Never a storm.
func TestIdentityNeverAsksMoreThanTheWaitsAllow(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		server, worker int32
		check          func(*testing.T, []time.Duration, []time.Duration)
	}{
		"401 to everything, a worker that never answers":  {refuses, holds, oneTryOfEach},
		"401 to everything, a worker that always answers": {refuses, answers, keptToTheWaits},
		"401 to everything, a worker that's away":         {refuses, refuses, keptToTheWaits},
		"500 to everything":                               {breaks, answers, keptToTheWaits},
		"a server that answers":                           {answers, answers, oneRequestASecond},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := startIdentity(t, identityOptions{})
			world.server.how.Store(test.server)
			world.worker.how.Store(test.worker)
			hammer(t, world)

			sends, asks := world.clock.tries()
			test.check(t, sends, asks)
		})
	}
}

const stormSpan = 3 * time.Minute

// hammer has 100 callers ask for a set again and again, while the storm's time passes.
func hammer(t *testing.T, world *identityWorld) {
	t.Helper()

	const callers = 100

	ctx, stop := context.WithCancel(context.Background())

	var group sync.WaitGroup

	for range callers {
		group.Go(func() {
			for ctx.Err() == nil {
				_, _ = world.identity.Access(ctx)
			}
		})
	}

	world.until("the first try", func(glance) bool { return len(world.server.requests()) > 0 })

	for range int(stormSpan / time.Second) {
		world.pass(time.Second)
		time.Sleep(time.Millisecond) // So that the callers get to run.
	}

	stop()

	select {
	case <-allDone(&group):
	case <-time.After(patience):
		t.Fatal("a caller didn't return")
	}
}

func oneTryOfEach(t *testing.T, sends, asks []time.Duration) {
	t.Helper()

	if len(sends) != 1 || len(asks) != 1 {
		t.Errorf("%d requests and %d questions", len(sends), len(asks))
	}
}

func oneRequestASecond(t *testing.T, sends, _ []time.Duration) {
	t.Helper()

	for index := 1; index < len(sends); index++ {
		if sends[index]-sends[index-1] < askEvery {
			t.Fatalf("two requests in a second: %v", sends)
		}
	}
}

func keptToTheWaits(t *testing.T, sends, asks []time.Duration) {
	t.Helper()

	spaced(t, "requests", sends[min(1, len(sends)):])
	spaced(t, "questions", asks[min(1, len(asks)):])

	// The waits for the first try and the next ones leave room for this many at most.
	if most := int(stormSpan/(maxRetry/2)) + 8; len(sends) > most || len(asks) > most {
		t.Errorf("%d requests and %d questions in %s", len(sends), len(asks), stormSpan)
	}
}

// A worker whose tokens have run out as they arrive is asked once a second at most.
func TestIdentityNeverAsksItsWorkerTwiceInASecond(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})
	world.worker.left.Store(1)
	world.server.how.Store(refuses)
	world.clock.Advance(9 * time.Minute)
	world.eventually(
		"a question",
		time.Second,
		func() bool { return len(world.worker.questions()) > 0 },
	)

	start, before := world.clock.Now(), len(world.worker.questions())
	world.clock.creeps.Store(true)
	world.clock.Advance(time.Second)
	time.Sleep(100 * time.Millisecond)

	// The clock has crept on by far less than a second since.
	if asked := len(world.worker.questions()) - before; asked > 2 {
		t.Errorf("%d questions in %s", asked, world.clock.Now()-start)
	}
}

// A connection that doesn't last starts nothing over.
func TestIdentityKeepsItsWaitsWhenConnectionsDoNotLast(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})
	world.server.how.Store(breaks)
	world.clock.Advance(9 * time.Minute)

	start := world.clock.Now()
	for world.clock.Now()-start < 3*time.Minute {
		world.pass(time.Second)

		if (world.clock.Now()-start)%(3*time.Second) == 0 {
			world.wire.cut()
			world.until("the connection is gone", func(seen glance) bool { return !seen.connected })
			world.wire.mend()
		}
	}

	// The first cut ends a connection that lasted 9 minutes.
	sends, _ := world.clock.tries()
	spaced(t, "requests", sends[1:])
}

// Never a token after the end.
func TestIdentityGivesNothingAfterTheEnd(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*identityWorld){
		"the server says it to a renewal": func(world *identityWorld) {
			world.server.how.Store(hasEnded)
			world.clock.Advance(9 * time.Minute)
		},
		"the server says it to a request for the proxy": func(world *identityWorld) {
			world.server.how.Store(hasEnded)
			world.clock.Advance(2 * time.Second)
			world.access(context.Background())
		},
		"the worker says it": func(world *identityWorld) {
			world.worker.how.Store(hasEnded)
			world.server.how.Store(refuses)
			world.clock.Advance(9 * time.Minute)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := startIdentity(t, identityOptions{})
			// The proxy has a set whose token still works.
			if got := world.fresh(); got.err != nil {
				t.Fatal(got.err)
			}

			end(world)
			reportsTheEnd(t, world)
			staysEnded(t, world)
		})
	}
}

func reportsTheEnd(t *testing.T, world *identityWorld) {
	t.Helper()

	var failed error

	world.eventually("the end", time.Second, func() bool {
		select {
		case failed = <-world.ran:
			return true
		default:
			return false
		}
	})

	if !errors.Is(failed, ErrInstanceEnded) {
		t.Fatal(failed)
	}
}

func staysEnded(t *testing.T, world *identityWorld) {
	t.Helper()

	requests, asked, dials := len(
		world.server.requests(),
	), len(
		world.worker.questions(),
	), len(
		world.wire.dials,
	)

	for range 100 {
		if got := world.await(
			world.access(context.Background()),
		); !errors.Is(
			got.err,
			ErrInstanceEnded,
		) ||
			got.access.LLM != nil {
			t.Fatalf("after the end, Access returned %+v, %v", got.access, got.err)
		}
	}

	world.clock.Advance(day)
	time.Sleep(20 * time.Millisecond)

	select {
	case set := <-world.identity.Newer():
		t.Errorf("after the end, the identity pushed %+v", set)
	default:
	}

	if len(world.server.requests()) != requests || len(world.worker.questions()) != asked ||
		len(world.wire.dials) != dials {
		t.Error("something left after the end")
	}

	if count := strings.Count(world.log.String(), ErrInstanceEnded.Error()); count != 1 {
		t.Errorf("the end is %d times in the log:\n%s", count, world.log.String())
	}
}

// Each refusal that means that the instance is over.
func TestIdentityReadsEachWayToSayThatTheInstanceEnded(t *testing.T) {
	t.Parallel()

	var nothing Grant

	for code, ended := range map[string]bool{
		"InstanceEnded": true, "InstanceSuperseded": true, "InstanceNotCurrent": true,
		"AudienceNotAllowed": false, "Forbidden": false,
	} {
		got := readAnswer(403, fmt.Appendf(nil, `{"code":%q}`, code), nothing, "llm")
		if errors.Is(got.err, ErrInstanceEnded) != ended {
			t.Errorf("403 %s: %v", code, got.err)
		}
	}

	if got := readAnswer(
		500,
		[]byte(`{"code":"InstanceEnded"}`),
		nothing,
		"llm",
	); errors.Is(
		got.err,
		ErrInstanceEnded,
	) {
		t.Error("a 500 ended the instance")
	}
}

// Never a token for longer than the server wants.
func TestIdentityGoesToItsWorkerAfterADay(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{})
	world.worker.how.Store(refuses)
	world.server.vouchAge.Store(int64(day + time.Minute))
	world.clock.Advance(9 * time.Minute)

	world.eventually("a question to the worker", time.Second, func() bool {
		return len(world.worker.questions()) > 0
	})
	world.elapse(5*time.Minute, time.Second)

	if calls := world.server.requests(); len(calls) != 1 {
		t.Fatalf(
			"it asked the server %d times after its worker vouched more than a day ago",
			len(calls),
		)
	}

	world.server.vouchAge.Store(0)
	world.worker.how.Store(answers)

	world.worker.connected <- struct{}{}

	if got := world.fresh(); got.err != nil || world.serialOf(got.access) == 0 {
		t.Fatal(got.err)
	}

	if questions := world.worker.questions(); questions[0] != questions[len(questions)-1] {
		t.Error("the question got a new name")
	}
}

// Each new worker gets the open question, and only the first answer counts.
func TestIdentityAsksEachNewWorkerTheSameQuestion(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})
	world.worker.how.Store(holds)
	world.server.how.Store(refuses)
	world.clock.Advance(9 * time.Minute)
	world.eventually(
		"a question",
		time.Second,
		func() bool { return len(world.worker.questions()) == 1 },
	)

	for number := 2; number <= 3; number++ {
		world.worker.connected <- struct{}{}

		world.until(
			"the new worker has the question",
			func(seen glance) bool { return seen.open == number },
		)
		world.eventually(
			"the call",
			time.Second,
			func() bool { return len(world.worker.questions()) == number },
		)
	}

	questions := world.worker.questions()
	if len(questions) != 3 || questions[0] == "" ||
		len(slices.Compact(slices.Clone(questions))) != 1 {
		t.Fatalf("the workers got %q", questions)
	}

	// One worker can't answer, which leaves the question to the others.
	var none Grant

	world.worker.answer(0, told{grant: none, err: errWorkerAway})
	world.until("a call is over", func(seen glance) bool { return seen.open == 2 })

	older, newer := world.grant(), world.grant()
	world.server.how.Store(answers)
	world.worker.answer(1, told{grant: newer, err: nil})
	world.until("the answer counts", func(seen glance) bool { return !seen.needs })
	world.deliver(2, told{grant: older, err: nil})

	if seen, _ := world.clock.latest(); seen.token.Reveal() != newer.Token.Value.Reveal() {
		t.Error("a second answer replaced the first one")
	}
}

// Never an old answer that wins: a request that the identity has given up can't change anything.
func TestIdentityDropsARequestAfterItsLimit(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})
	seen, _ := world.clock.latest()
	world.server.how.Store(holds)
	world.clock.Advance(9 * time.Minute)
	world.until("a request", func(now glance) bool { return now.flight })
	world.clock.Advance(requestLimit)
	world.until("the request is over", func(now glance) bool { return !now.flight })
	world.server.how.Store(breaks)
	close(world.server.release)
	world.elapse(time.Minute, time.Second)

	if now, _ := world.clock.latest(); now.token.Reveal() != seen.token.Reveal() {
		t.Error("the answer to a request that was over counted")
	}
}

// An answer that waited through a sleep has a lifetime that nobody knows, also if it's there before the identity has
// looked at its clock.
func TestIdentityCountsNoAnswerThatWaitedThroughASleep(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})
	grant := world.grant()

	made, err := NewIdentity(IdentityConfig{
		Start: grant, Models: false, Worker: world.worker, Dial: world.wire.dial, Connect: nil,
		Log: &world.log, Clock: world.clock.Clock,
	})
	if err != nil || made == nil {
		t.Fatal(err)

		return
	}

	// The test takes the place of Run, so that the answer comes first.
	sent := world.clock.Now()
	made.flight = &flight{sent: sent, cancel: func() {}, got: nil}

	world.clock.Advance(3 * time.Hour)
	made.answered(answer{
		audience: "workload-api",
		token:    serverlink.Token{Value: spiffe.NewSecret("late"), Left: apiLife},
		bundle:   grant.Bundle, err: nil,
	})

	if made.token.Reveal() != grant.Token.Value.Reveal() || !made.needsWorker(world.clock.Now()) {
		t.Error("an answer to a request from before a sleep counted")
	}
}

// Never a clock that lies.
func TestIdentityCountsATokensTimeFromItsArrival(t *testing.T) {
	t.Parallel()

	for _, skew := range []time.Duration{-3 * time.Hour, 3 * time.Hour} {
		t.Run(skew.String(), func(t *testing.T) {
			t.Parallel()

			// The server's tokens claim times that a computer whose time jumped reads as hours off.
			world := startIdentity(t, identityOptions{noModels: true})
			world.server.skew.Store(int64(skew))

			before, _ := world.clock.latest()
			world.eventually("a renewal", time.Minute, func() bool {
				now, _ := world.clock.latest()

				return now.token.Reveal() != before.token.Reveal()
			})

			now, _ := world.clock.latest()
			if end := world.server.token(now.token.Reveal()).end; now.until != end {
				t.Errorf(
					"the token ends at %s for the identity, and at %s by its arrival",
					now.until,
					end,
				)
			}
		})
	}
}

func TestIdentityCountsOnTheClockThatSleepsWithTheComputer(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})

	made, err := NewIdentity(IdentityConfig{
		Start:   world.grant(),
		Models:  false,
		Worker:  world.worker,
		Dial:    world.wire.dial,
		Connect: nil,
		Log:     &world.log,
	})
	if err != nil || made == nil {
		t.Fatal(err)

		return
	}

	if _, system := made.config.Clock.(serverlink.SystemClock); !system {
		t.Errorf(
			"the clock is a %T, and only the system's counts the computer's sleep",
			made.config.Clock,
		)
	}
}

// The host sleeps for 3 hours, and the first call after it doesn't use a token that has run out.
func TestIdentityDoesNotUseATokenThatRanOutInASleep(t *testing.T) {
	t.Parallel()

	for range 10 {
		world := startIdentity(t, identityOptions{})
		before := world.fresh()
		asked := len(world.server.requests())
		old, _ := world.clock.latest()

		world.clock.Advance(3 * time.Hour)
		got := world.fresh()

		if got.err != nil || got.access.LLM.Left <= 0 ||
			world.serialOf(got.access) <= world.serialOf(before.access) {
			t.Fatalf("got %+v, %v", got.access, got.err)
		}

		for _, made := range world.server.requests()[asked:] {
			if made.token == old.token.Reveal() {
				t.Fatal("it showed the token that ran out in the sleep")
			}
		}

		if len(world.worker.questions()) != 1 {
			t.Fatalf("it asked its worker %d times", len(world.worker.questions()))
		}

		world.close()
	}
}

// Never a token that somebody can find.
func TestIdentityKeepsEachTokenOutOfSight(t *testing.T) {
	folder := t.TempDir()
	t.Setenv("HOME", folder)
	t.Setenv("TMPDIR", folder)
	t.Chdir(folder)

	world := startIdentity(t, identityOptions{})
	seen := append([]any{world.grant()}, eachWayToFail(world)...)

	// Once Run has ended, nothing writes to the identity anymore, and printing all of it is safe.
	<-world.identity.stopped
	seen = append(seen, world.identity, *world.identity, world.identity.config)

	printed := printedAs(seen)

	world.noTokenIn("what prints", printed)
	world.noTokenIn("the log", world.log.String())
	world.noTokenIn("the environment", strings.Join(os.Environ(), "\n"))
	world.noTokenIn("the arguments", strings.Join(os.Args, "\n"))

	if text := printed + world.log.String(); strings.Contains(text, startText) {
		t.Errorf("what the other side said is in an error or the log:\n%s", text)
	}

	noFileIn(t, folder)
}

// eachWayToFail takes the identity through a set, a refusal, a broken server, a worker that can't and whose error
// quotes every token, and the end. It returns each set and error that came out.
func eachWayToFail(world *identityWorld) []any {
	first := world.fresh()
	seen := []any{first.access, first.access.LLM}

	for _, step := range []struct{ server, worker int32 }{
		{refuses, refuses},
		{breaks, refuses},
		{answers, answers},
		{breaks, answers},
		{hasEnded, hasEnded},
	} {
		world.server.how.Store(step.server)
		world.worker.how.Store(step.worker)
		world.clock.Advance(apiLife)

		got := world.fresh()
		if got.err != nil {
			seen = append(seen, got.err)
		}

		seen = append(seen, got.access)
	}

	return seen
}

// printedAs is what fmt and slog show of each value.
func printedAs(values []any) string {
	var printed strings.Builder

	for _, value := range values {
		fmt.Fprintf(&printed, "%v %+v %#v %s\n", value, value, value, value)

		slog.New(slog.NewJSONHandler(&printed, nil)).Info("a value", "value", value)
		slog.New(slog.NewTextHandler(&printed, nil)).Info("a value", "value", value)
	}

	return printed.String()
}

func noFileIn(t *testing.T, folder string) {
	t.Helper()

	err := fs.WalkDir(os.DirFS(folder), ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			t.Errorf("there's a file: %s", filepath.Join(folder, path))
		}

		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// No error quotes an answer, however the answer is wrong.
func TestIdentityNeverQuotesAnAnswer(t *testing.T) {
	t.Parallel()

	const marker = "made-up-value-that-nobody-may-see"

	asked := Grant{
		Token:  serverlink.Token{Value: spiffe.Secret{}, Left: 0},
		Bundle: spiffe.Bundle{},
		Origin: "https://127.0.0.1:1",
	}

	for _, status := range []int{200, 401, 403, 500} {
		for _, body := range []string{
			marker,
			`{"code":"` + marker + `","detail":"` + marker + `"}`,
			`{"tokens":[{"audience":"llm","token":"` + marker + `","expiresInSeconds":"` + marker + `"}]}`,
			`{"tokens":[{"audience":"llm","token":"` + marker + `","expiresInSeconds":300}],"trustBundle":{"` +
				marker + `":1}}`,
			`{"tokens":[{"audience":"llm","token":"` + marker,
		} {
			got := readAnswer(status, []byte(body), asked, "llm")
			if got.err == nil || strings.Contains(got.err.Error(), marker) ||
				got.token.Value.Reveal() != "" {
				t.Errorf("%d %s: %+v", status, body, got.err)
			}
		}
	}
}

// Never a stop that waits.
func TestIdentityStopsAtOnce(t *testing.T) {
	t.Parallel()

	for name, set := range stuckInEachWay() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := startIdentity(t, identityOptions{})
			set(world)
			stopsAtOnce(t, world)
		})
	}
}

func stopsAtOnce(t *testing.T, world *identityWorld) {
	t.Helper()

	waiting := world.access(context.Background())
	start := time.Now()

	world.stop()

	select {
	case err := <-world.ran:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(patience):
		t.Fatal("Run didn't return")
	}

	if got := world.await(waiting); got.err == nil {
		t.Error("a call that waited got a set")
	}

	if got := world.await(world.access(context.Background())); got.err == nil {
		t.Error("a call after the stop got a set")
	}

	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("the stop took %s", took)
	}
}

// stuckInEachWay brings an identity to each thing that it can wait for.
func stuckInEachWay() map[string]func(*identityWorld) {
	stuck := func(context.Context, *tls.Conn) (*http.ClientConn, error) { select {} }
	gone := func(seen glance) bool { return !seen.connected }
	dialing := func(seen glance) bool { return seen.dialing }

	return map[string]func(*identityWorld){
		"a request without an answer": func(world *identityWorld) {
			world.server.how.Store(holds)
			world.clock.Advance(9 * time.Minute)
			world.until("a request", func(seen glance) bool { return seen.flight })
		},
		"a worker that doesn't watch its context": func(world *identityWorld) {
			world.worker.how.Store(deaf)
			world.server.how.Store(refuses)
			world.clock.Advance(9 * time.Minute)
			world.eventually(
				"a question",
				time.Second,
				func() bool { return len(world.worker.questions()) == 1 },
			)
		},
		"a dial that doesn't watch its context": func(world *identityWorld) {
			world.wire.mu.Lock()
			world.wire.hangs = true
			world.wire.mu.Unlock()
			world.wire.cut()
			world.until("the connection is gone", gone)
			world.clock.Advance(time.Second)
			world.until("a dial", dialing)
		},
		"a connection that never starts": func(world *identityWorld) {
			world.identity.config.Connect = stuck
			world.wire.cut()
			world.until("the connection is gone", gone)
			world.wire.mend()
			world.clock.Advance(time.Second)
			world.until("a dial", dialing)
		},
		"a wait for the next try": func(world *identityWorld) {
			world.server.how.Store(breaks)
			world.clock.Advance(9 * time.Minute)
			world.eventually(
				"a try",
				time.Second,
				func() bool { return len(world.server.requests()) == 3 },
			)
		},
	}
}

// The identity's connection has pings, so one that broke without a word doesn't last.
func TestIdentityNoticesAConnectionThatDiedWithoutAWord(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})
	relay := newNetwork(t, world.wire.address)

	world.wire.mu.Lock()
	world.wire.address = relay.listener.Addr().String()
	world.wire.mu.Unlock()

	world.wire.cut()
	world.until("the connection is gone", func(seen glance) bool { return !seen.connected })
	world.wire.mend()
	world.eventually("a connection through the relay", time.Second, func() bool {
		seen, _ := world.clock.latest()

		return seen.connected
	})

	world.wire.mu.Lock()
	dials := len(world.wire.dials)
	world.wire.mu.Unlock()
	relay.cut()
	relay.mend()

	// The pings go by the computer's clock: after 5 seconds without data, with an answer due within 5.
	for late := time.Now().Add(12 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		world.clock.Advance(time.Second)
		world.wire.mu.Lock()
		now := len(world.wire.dials)
		world.wire.mu.Unlock()

		if now > dials {
			return
		}

		if time.Now().After(late) {
			t.Fatal("nobody noticed that the connection was dead")
		}
	}
}

func TestIdentityRefusesAGrantThatIsNotOne(t *testing.T) {
	t.Parallel()

	world := startIdentity(t, identityOptions{noModels: true})

	for name, spoil := range map[string]func(*Grant){
		"no token":   func(g *Grant) { g.Token.Value = spiffe.Secret{} },
		"no time":    func(g *Grant) { g.Token.Left = 0 },
		"no bundle":  func(g *Grant) { g.Bundle = spiffe.Bundle{} },
		"no address": func(g *Grant) { g.Origin = "" },
	} {
		grant := world.grant()
		spoil(&grant)

		_, err := NewIdentity(IdentityConfig{
			Start:   grant,
			Models:  true,
			Worker:  world.worker,
			Dial:    func(context.Context, string, string) (net.Conn, error) { return nil, errDown },
			Connect: nil,
			Log:     nil,
		})
		if !errors.Is(err, errGrant) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
