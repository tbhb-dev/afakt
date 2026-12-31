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
