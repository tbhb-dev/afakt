// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// What must never happen to the supervisor's identity.

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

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
			Dial:    func(context.Context, string, string) (net.Conn, error) { return nil, errDown },
			Connect: nil,
			Log:     nil,
		})
		if !errors.Is(err, errGrant) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
