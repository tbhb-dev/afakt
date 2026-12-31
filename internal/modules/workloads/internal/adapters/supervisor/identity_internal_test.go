// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// How the supervisor's identity keeps its token and its proxy's tokens fresh. identitynever_internal_test.go has what
// must never happen to it.

import (
	"errors"
	"net"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
)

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
	grant := world.grant()

	var config IdentityConfig

	config.Dial, config.Connect = new(net.Dialer).DialContext, serverlink.StartHTTP2

	conn, err := config.open(t.Context(), grant.Origin, grant.Bundle, make(chan struct{}, 1))
	if err != nil || conn == nil {
		t.Fatal(err)

		return
	}

	t.Cleanup(conn.close)

	got := requestToken(t.Context(), doer{conn.client}, grant, "llm")
	if got.err != nil || got.token.Left != proxyLifetime ||
		world.server.token(got.token.Value.Reveal()).audience != "llm" {
		t.Fatalf("got %+v", got)
	}

	for _, made := range world.server.requests() {
		if known := world.server.token(made.token); known.audience != "workload-api" {
			t.Errorf("a request showed a token for %s", known.audience)
		}
	}

	conn.close()

	if late := requestToken(
		t.Context(),
		doer{conn.client},
		grant,
		"llm",
	); !errors.Is(
		late.err,
		errNoAnswer,
	) {
		t.Errorf("a request on a closed connection got %+v", late)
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
