// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// Sequences that rapid draws, of what happens around the supervisor's identity.

import (
	"context"
	"crypto/sha256"
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
)

// The events that more than one property draws.
const (
	newWorker = "new worker"
	someTime  = "time"
)

// serverRestart is one restart of the server: when it goes away, and for how long.
type serverRestart struct{ at, away time.Duration }

// proxySide is what the proxy's link does with the identity: it asks at the start and when its set has less than
// 90 seconds left, asks again a second after a failure, and takes each set that comes by itself.
type proxySide struct {
	world   *identityWorld
	draw    *rapid.T
	pending <-chan got
	retry   time.Duration
	// end is when the token of the set that it has runs out, and last the number of that token.
	end  time.Duration
	last int
}

func (p *proxySide) take(set serverlink.Access) {
	number := p.world.serialOf(set)
	if number < p.last {
		p.draw.Fatalf("set %d replaced the newer set %d", number, p.last)
	}

	p.last, p.end = number, p.world.server.token(set.LLM.Value.Reveal()).end
}

// look does what's due for the proxy, without waiting for an answer that isn't there.
func (p *proxySide) look() {
	select {
	case set := <-p.world.identity.Newer():
		p.take(set)
	default:
	}

	now := p.world.clock.Now()
	if p.pending == nil && now >= p.retry && p.end-now < renewBefore {
		asked := p.world.access(context.Background())
		p.world.until(
			"the call is in",
			func(seen glance) bool { return seen.waiting > 0 || len(asked) > 0 },
		)
		p.pending = asked
	}

	if p.pending == nil {
		return
	}

	// The proxy is the only caller, so once the identity has nobody waiting, the answer is on its way.
	if seen, _ := p.world.clock.latest(); seen.waiting > 0 {
		return
	}

	made := p.world.await(p.pending)
	p.pending = nil

	if made.err != nil {
		p.retry = now + askEvery
	} else {
		p.take(made.access)
	}
}

// draws is what rapid draws one day from, for the day with this number.
func draws(number byte) []byte {
	const size = 16 << 10

	all := make([]byte, 0, size)
	for block := sha256.Sum256([]byte{number}); len(all) < size; block = sha256.Sum256(block[:]) {
		all = append(all, block[:]...)
	}

	return all
}

// Never an agent that stops for no reason: over a day, with 20 restarts of the server of up to 2 minutes each, the
// proxy has a set whose token works whenever the server is up. A simulated day takes a second or so, which is why a
// test run has a few days of them, and go test -fuzz draws more.
func FuzzIdentityAlwaysHasASetForTheProxy(f *testing.F) {
	for number := range byte(8) {
		f.Add(draws(number))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		rapid.MakeFuzz(func(draw *rapid.T) { aDayWithRestarts(t, draw) })(t, data)
	})
}

const (
	aDay = 25 * time.Hour // Long enough for the worker to have vouched more than a day ago.
	// back is how long the proxy may take to get a new set once the server is back.
	back = 12 * time.Second
)

// drawRestarts draws 20 restarts of a day, in their order.
func drawRestarts(draw *rapid.T) []serverRestart {
	restarts := rapid.SliceOfN(rapid.Custom(func(draw *rapid.T) serverRestart {
		// rapid likes small numbers, and the moments have to spread over the day.
		const spread, moments = 2654435761, int(aDay/time.Second) - 660

		drawn := rapid.IntRange(0, moments).Draw(draw, "moment")

		return serverRestart{
			at:   time.Duration(60+drawn*spread%moments) * time.Second,
			away: time.Duration(rapid.IntRange(0, 120).Draw(draw, "away")) * time.Second,
		}
	}), 20, 20).Draw(draw, "restarts")
	slices.SortFunc(restarts, func(a, b serverRestart) int { return int(a.at - b.at) })

	return restarts
}

// outages is where a day is with its restarts. Its times are since the start of the day.
type outages struct {
	restarts          []serverRestart
	away              bool
	awayUntil, backAt time.Duration
}

// move takes the server away, or brings it back, as is due.
func (o *outages) move(world *identityWorld, elapsed time.Duration) {
	if len(o.restarts) > 0 && elapsed >= o.restarts[0].at {
		if !o.away {
			world.wire.cut()
			world.until("the connection is gone", func(seen glance) bool { return !seen.connected })
		}

		o.away, o.awayUntil = true, max(o.awayUntil, elapsed+o.restarts[0].away)
		o.restarts = o.restarts[1:]
	}

	if o.away && elapsed >= o.awayUntil {
		world.wire.mend()

		o.away, o.backAt = false, elapsed
	}
}

// step is how far the day goes next: a second just after the server is back, and longer while nothing is due.
func (o *outages) step(proxy *proxySide, elapsed time.Duration) time.Duration {
	step := time.Second

	switch {
	case o.away:
		step = min(maxDial, o.awayUntil-elapsed)
	case elapsed-o.backAt > back && proxy.pending == nil:
		step = min(time.Minute, proxy.end-renewBefore-proxy.world.clock.Now())
		if len(o.restarts) > 0 {
			step = min(step, o.restarts[0].at-elapsed)
		}
	}

	return max(time.Second, step)
}

func aDayWithRestarts(t *testing.T, draw *rapid.T) {
	t.Helper()

	server := &outages{restarts: drawRestarts(draw), away: false, awayUntil: 0, backAt: 0}

	world := newIdentityWorld(t, draw, identityOptions{})
	defer world.close()

	proxy := &proxySide{world: world, draw: draw, pending: nil, retry: 0, end: 0, last: 0}
	start := world.clock.Now()

	for elapsed := time.Duration(0); elapsed < aDay; elapsed = world.clock.Now() - start {
		server.move(world, elapsed)
		proxy.look()

		if !server.away && elapsed-server.backAt > back && proxy.end <= world.clock.Now() {
			draw.Fatalf(
				"after %s, %s after the server was back, the proxy has no token that works:\n%s",
				elapsed,
				elapsed-server.backAt,
				world.log.String(),
			)
		}

		world.pass(server.step(proxy, elapsed))
	}

	if len(world.worker.questions()) == 0 {
		draw.Fatalf("a day after the worker vouched, nobody asked it again")
	}
}

// Never a storm, whatever happens: each thing that starts the waits over allows one more run of them.
func TestIdentityNeverStorms(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		world := newIdentityWorld(t, draw, identityOptions{})
		defer world.close()

		world.server.how.Store(rapid.SampledFrom([]int32{refuses, breaks}).Draw(draw, "server"))
		world.worker.how.Store(
			rapid.SampledFrom([]int32{refuses, answers, holds}).Draw(draw, "worker"),
		)

		ctx, stop := context.WithCancel(context.Background())
		defer stop()

		start := world.clock.Now()
		over := 1 // The start itself, and each new worker.

		for range rapid.IntRange(1, 25).Draw(draw, "events") {
			switch rapid.SampledFrom([]string{"callers", someTime, newWorker, "lost connection"}).
				Draw(draw, "event") {
			case "callers":
				for range 100 {
					world.access(ctx)
				}
			case newWorker:
				world.worker.connected <- struct{}{}

				over++
			case "lost connection":
				// The connection goes, and is back before the next dial, so the server wasn't away.
				world.wire.cut()
				world.until(
					"the connection is gone",
					func(seen glance) bool { return !seen.connected },
				)
				world.wire.mend()

				over++
			default:
				world.elapse(
					time.Duration(rapid.IntRange(1, 90).Draw(draw, "seconds"))*time.Second,
					time.Second,
				)
			}
		}

		span := world.clock.Now() - start
		sends, asks := world.clock.tries()
		// In a run of the waits, 8 tries come before the minute's waits, and then one every half minute at most.
		most := 8*over + int(span/(maxRetry/2))

		if len(sends) > most || len(asks) > most+over {
			draw.Fatalf(
				"%d requests and %d questions in %s, with %d starts of the waits",
				len(sends),
				len(asks),
				span,
				over,
			)
		}
	})
}

// Never an old answer that wins: the answers of workers and of the server in any order.
func TestIdentityNeverGoesBackToAnOlderToken(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		world := newIdentityWorld(t, draw, identityOptions{})
		defer world.close()

		world.worker.how.Store(holds)

		proxy := &proxySide{world: world, draw: draw, pending: nil, retry: 0, end: 0, last: 0}
		newest := 0
		check := func() {
			seen, _ := world.clock.latest()

			number := world.server.token(seen.token.Reveal()).serial
			if number < newest {
				draw.Fatalf("the identity went from token %d back to token %d", newest, number)
			}

			newest = number
		}

		for range rapid.IntRange(1, 40).Draw(draw, "events") {
			switch rapid.SampledFrom([]string{
				someTime, "a lot of time", newWorker, "answer", "server refuses", "server answers",
			}).Draw(draw, "event") {
			case someTime:
				world.elapse(
					time.Duration(rapid.IntRange(1, 60).Draw(draw, "seconds"))*time.Second,
					time.Second,
				)
			case "a lot of time":
				world.pass(
					time.Duration(rapid.IntRange(300, 1200).Draw(draw, "seconds")) * time.Second,
				)
			case newWorker:
				world.worker.connected <- struct{}{}
			case "answer":
				// Any call, also an old one or one that has its answer, with the grant of its time.
				if held := world.worker.hanging(); len(held) > 0 {
					index := rapid.IntRange(0, len(held)-1).Draw(draw, "call")
					world.deliver(index, told{grant: held[index].grant, err: nil})
				}
			case "server refuses":
				world.server.how.Store(refuses)
			default:
				world.server.how.Store(answers)
			}

			proxy.look()
			check()
		}
	})
}
