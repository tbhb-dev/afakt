// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

// What must never happen to the supervisor's identity.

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
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/serverlink"
	"go.tbhb.dev/afakt/internal/platform/spiffe"
)

// Never a token after the end.
func TestIdentityGivesNothingAfterTheEnd(t *testing.T) {
	t.Parallel()

	for name, end := range map[string]func(*identityWorld){
		"the server says it to a renewal": func(world *identityWorld) {
			world.server.how.Store(hasEnded)
			world.clock.Advance(9 * time.Minute)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			world := startIdentity(t, identityOptions{})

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

	requests, dials := len(world.server.requests()), len(world.wire.dials)

	world.clock.Advance(day)
	time.Sleep(20 * time.Millisecond)

	if len(world.server.requests()) != requests || len(world.wire.dials) != dials {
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

// eachWayToFail takes the identity through a broken server, a renewal, and the end. It returns the error that came
// out.
func eachWayToFail(world *identityWorld) []any {
	world.server.how.Store(breaks)
	world.pass(9 * time.Minute)
	world.server.how.Store(answers)
	world.pass(time.Minute)
	world.server.how.Store(hasEnded)
	world.pass(9 * time.Minute)

	return []any{<-world.ran}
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
