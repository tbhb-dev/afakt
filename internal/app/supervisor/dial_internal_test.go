// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/network"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/app/supervisor:supervisor_test --test_arg=-rapid.seed=SEED

var errBusy = errors.New("too many connections")

// answer is a Dialer that connects unless it returns an error.
type answer func(name string, port uint16) error

// Dial returns a plain connection, or nil with the answer's error.
//
//nolint:ireturn // It has to be a Dialer for the tests.
func (a answer) Dial(_ context.Context, name string, port uint16) (Conn, error) {
	err := a(name, port)
	if err != nil {
		return nil, err
	}

	return new(net.TCPConn), nil
}

func always(err error) answer { return func(string, uint16) error { return err } }

// logged returns a logger, and what it writes.
func logged() (*slog.Logger, *bytes.Buffer) {
	logs := new(bytes.Buffer)

	return slog.New(slog.NewJSONHandler(logs, nil)), logs
}

// names draws the model's name, other spellings of it, and places on the host's
// side that a guest could want to reach.
func names() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.Just(network.ModelName),
		rapid.SampledFrom([]string{
			network.AgyOAuthHost, "oauth2.googleapis.com.",
			"OAUTH2.GOOGLEAPIS.COM", "OAUTH2.GOOGLEAPIS.COM.",
		}),
		rapid.SampledFrom([]string{
			"", "llm.afakt.internal.", "LLM.AFAKT.INTERNAL", ".llm.afakt.internal",
			"llm.afakt.internal:443", "llm.afakt.internal\x00", " llm.afakt.internal",
			"llm.afakt.internal.evil.example", "afakt.internal", "api.afakt.internal",
			"localhost", "router", "nas.local", "127.0.0.1", "0x7f.1", "2130706433", "10.0.0.1",
			"169.254.169.254", "::1", "::ffff:127.0.0.1", "64:ff9b::a00:1",
		}),
		rapid.Custom(func(run *rapid.T) string { // One letter differs, in its case or more.
			name := []byte(network.ModelName)
			place := rapid.IntRange(0, len(name)-1).Draw(run, "place")
			name[place] ^= rapid.SampledFrom([]byte{0x20, 0x01, 0x80}).Draw(run, "change")

			return string(name)
		}),
		rapid.StringMatching(`[A-Za-z0-9._-]{1,30}`),
	)
}

// Only the model's name and port reach the proxy. The caller hears the same for
// every other target and for a proxy that refuses, and gets a plain nil.
func TestDialTargets(t *testing.T) {
	t.Parallel()

	rapid.Check(t, checkDialTarget)
}

func checkDialTarget(run *rapid.T) {
	name := names().Draw(run, "name")
	port := rapid.OneOf(rapid.Just(uint16(443)), rapid.Uint16()).Draw(run, "port")
	agy, public := rapid.Bool().Draw(run, "agy"), rapid.Bool().Draw(run, "public")
	busy := rapid.SampledFrom([]error{nil, errBusy}).Draw(run, "busy")
	model, outside, reason := wantDialTarget(name, port, agy, public, busy)

	reached, delegated := false, false
	proxy := answer(func(string, uint16) error {
		reached = true

		return reason
	})

	var (
		other      Dialer
		tokenHosts []string
	)

	if public {
		other = answer(func(string, uint16) error {
			delegated = true

			return net.ErrClosed
		})
	}

	if agy {
		tokenHosts = []string{network.AgyOAuthHost}
	}

	log, logs := logged()

	conn, err := NewModelDialer(log, proxy, other, tokenHosts...).Dial(run.Context(), name, port)
	if reached != model || delegated != outside ||
		(conn == nil) != (reason != nil) || (err == nil) != (reason == nil) {
		run.Fatalf("got %v, %v, proxy=%t, outside=%t", conn, err, reached, delegated)
	}

	// The same text each time, so the caller learns nothing from it.
	if reason != nil && (err.Error() != errRefused.Error() ||
		!strings.Contains(logs.String(), reason.Error())) {
		run.Fatalf("got %v and the log %s, want %v", err, logs, reason)
	}
}

func wantDialTarget(name string, port uint16, agy, public bool, busy error) (bool, bool, error) {
	model := (name == network.ModelName || agy && name == network.AgyOAuthHost) && port == 443
	reserved := agy && strings.EqualFold(strings.TrimSuffix(name, "."), network.AgyOAuthHost)

	switch {
	case model:
		return true, false, busy
	case reserved || !public:
		return false, false, errNoRoute
	default:
		return false, true, net.ErrClosed
	}
}

// onePeer is a Dialer that connects to one target only. Its errors come with a nil of
// the connection's own type.
type onePeer struct {
	name string
	port uint16
	peer *net.TCPConn
}

//nolint:ireturn // It has to be a Dialer for the tests.
func (o onePeer) Dial(_ context.Context, name string, port uint16) (Conn, error) {
	if name == o.name && port == o.port {
		return o.peer, nil
	}

	return (*net.TCPConn)(nil), net.ErrClosed
}

// With and without a model, the dialer passes on the very connection to a public
// target, and a plain nil with each error.
func TestDialPublic(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		log, _ := logged()
		outside := onePeer{
			name: "public.example", port: rapid.Uint16Range(1, 65535).Draw(run, "port"),
			peer: new(net.TCPConn),
		}
		refusal := net.ErrClosed

		var dialer Dialer = NewPublicDialer(log, outside)

		if rapid.Bool().Draw(run, "profile") {
			dialer, refusal = NewModelDialer(log, always(nil), dialer), errRefused
		}

		wantConn := map[string]Conn{outside.name: outside.peer}
		wantErr := map[string]error{"missing.example": refusal}

		for _, name := range rapid.Permutation([]string{outside.name, "missing.example"}).
			Draw(run, "dial order") {
			conn, err := dialer.Dial(t.Context(), name, outside.port)
			if conn != wantConn[name] || !errors.Is(err, wantErr[name]) {
				run.Fatalf("dial %s: %v, %v", name, conn, err)
			}
		}
	})
}

// checkLog wants a line with this text, or an empty log for an empty text.
func checkLog(t *testing.T, log *bytes.Buffer, want string) {
	t.Helper()

	if got := log.String(); (got == "") != (want == "") || !strings.Contains(got, want) {
		t.Errorf("got the log %q, want %q", got, want)
	}
}

// A connection that fails outside has a line in both logs. A target that a rule
// refuses has one in the supervisor's log only, and without public connections
// the model's log says why it leads nowhere.
func TestInternalNameLogMatrix(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		reason        error // of the public dialer, or nil without one
		public, model string
	}{
		"refused":    {deniedAs("private address"), "private address", ""},
		"internal":   {fmt.Errorf("%w: an internal name", network.ErrDenied), internalRule, ""},
		"failed":     {net.ErrClosed, net.ErrClosed.Error(), net.ErrClosed.Error()},
		"model only": {nil, "", errNoRoute.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			publicLog, public := logged()
			modelLog, model := logged()

			var outside Dialer
			if test.reason != nil {
				outside = NewPublicDialer(publicLog, always(test.reason))
			}

			conn, err := NewModelDialer(modelLog, always(nil), outside).
				Dial(t.Context(), "api.afakt.internal", 443)
			if conn != nil || !errors.Is(err, errRefused) {
				t.Errorf("got %v, %v", conn, err)
			}

			checkLog(t, public, test.public)
			checkLog(t, model, test.model)
		})
	}
}

// fits says whether fewer than limit of the times are in the period before now.
func fits(times []time.Time, limit int, period time.Duration) bool {
	return len(times) < limit || time.Since(times[len(times)-limit]) >= period
}

// burst is a number of dials to one name at once, and the time before them.
type burst struct {
	Wait  time.Duration
	Name  string
	Dials int
}

func bursts() *rapid.Generator[[]burst] {
	return rapid.SliceOfN(rapid.Custom(func(run *rapid.T) burst {
		return burst{
			Wait: rapid.SampledFrom([]time.Duration{
				0, time.Second - 1, time.Second, 10*time.Minute - 1, 10 * time.Minute,
			}).Draw(run, "wait"),
			Name: rapid.SampledFrom([]string{network.ModelName, "other.example"}).
				Draw(run, "name"),
			Dials: rapid.IntRange(1, 150).Draw(run, "dials"),
		}
	}), 1, 12)
}

// Whatever a guest dials, at most 64 dials a second reach the proxy, and at most
// 100 lines of each kind the log in 10 minutes. Below that, each dial to the
// model gets through, however many others the host refuses. Each dial has a line
// or counts in the next one.
func TestDialLimits(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		plan, failure := bursts().Draw(run, "plan"), ""

		// The bubble's own test can't fail, or rapid wouldn't find a shorter plan.
		synctest.Test(t, func(t *testing.T) { failure = play(t.Context(), plan) })

		if failure != "" {
			run.Fatal(failure)
		}
	})
}

// kept is what the log has to have for the dials to one name.
type kept struct {
	lines  []time.Time
	missed int
}

// next reports whether got is right for one more dial: a line with the number of
// dials that have none, or nothing at the limit.
func (k *kept) next(got string) bool {
	if !fits(k.lines, 100, 10*time.Minute) {
		k.missed++

		return got == ""
	}

	line := fmt.Sprintf("\"unlogged\":%d}\n", k.missed)
	k.lines, k.missed = append(k.lines, time.Now()), 0

	return strings.HasSuffix(got, line)
}

// play dials as planned, and returns the first result that's wrong.
func play(ctx context.Context, plan []burst) string {
	var (
		started            []time.Time
		modelLog, otherLog kept
	)

	log, logs := logged()
	dialer := NewModelDialer(log, always(nil), always(net.ErrClosed))

	for _, next := range plan {
		time.Sleep(next.Wait)

		lines := &otherLog
		if next.Name == network.ModelName {
			lines = &modelLog
		}

		for range next.Dials {
			through := next.Name == network.ModelName && fits(started, 64, time.Second)
			if through {
				started = append(started, time.Now())
			}

			logs.Reset()

			_, err := dialer.Dial(ctx, next.Name, 443)
			if !lines.next(logs.String()) || (err == nil) != through {
				return fmt.Sprintf("%s, %d dials to the model before: %v, and the log %q",
					next.Name, len(started), err, logs)
			}
		}
	}

	return ""
}
