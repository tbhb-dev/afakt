// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// How the supervisor's identity keeps its token and its proxy's tokens fresh. identitynever_internal_test.go has what
// must never happen to it.

import (
	"fmt"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
	"go.tbhb.dev/afakt/internal/platform/spiffe/spiffetest"
)

const (
	proxyLifetime = 5 * time.Minute
)

func TestIdentityGivesTheProxyOneTokenForModels(t *testing.T) {
	t.Parallel()

	bundle := spiffetest.NewAuthority(t, serverDomain).Bundle(t)

	trusted, err := bundle.Marshal()
	if err != nil {
		t.Fatal(err)
	}

	body := fmt.Appendf(
		nil,
		`{"tokens":[{"audience":"workload-api","token":"a.b.c","expiresInSeconds":300}],"trustBundle":%s}`,
		trusted,
	)
	asked := Grant{
		Token:  serverlink.Token{Value: spiffe.Secret{}, Left: 0},
		Bundle: bundle,
		Origin: "https://workload-api.example.com:8443",
	}

	got := readAnswer(200, body, asked, "workload-api")
	if got.err != nil || got.token.Left != proxyLifetime || got.token.Value.Reveal() != "a.b.c" {
		t.Fatalf("got %+v", got)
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
