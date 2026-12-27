// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/llmprofile"
	"go.tbhb.dev/afakt/internal/domain/network"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/bootstrap/workload:workload_test --test_arg=-rapid.seed=SEED

// recorded returns a dialer whose proxy is connect, and its log.
func recorded(connect func(name string, port uint16) error) (*modelDialer, *bytes.Buffer) {
	logs := new(bytes.Buffer)
	dialer := newModelDialer(slog.New(slog.NewJSONHandler(logs, nil)), new(llmproxy.Proxy))
	dialer.connect = func(_ context.Context, name string, port uint16) (*llmproxy.Tunnel, error) {
		err := connect(name, port)
		if err != nil {
			return nil, err
		}

		return new(llmproxy.Tunnel), nil
	}

	return dialer, logs
}

// names draws the model's name, other spellings of it, and places on the host's
// side that a guest could want to reach.
func names() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.Just(llmproxy.Name),
		rapid.SampledFrom([]string{
			llmproxy.AgyTokenHost, "oauth2.googleapis.com.",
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
			name := []byte(llmproxy.Name)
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
	agy, busy := rapid.Bool().Draw(run, "agy"), rapid.Bool().Draw(run, "busy")
	model, outside, reason := wantDialTarget(name, port, agy, busy)

	reached, delegated := false, false

	dialer, logs := recorded(func(string, uint16) error {
		reached = true

		return reason
	})

	if agy {
		dialer.localTokenHosts = []string{llmproxy.AgyTokenHost}
	}

	dialer.outside = func(context.Context, string, uint16) (guestconn.Conn, error) {
		delegated = true

		return nil, net.ErrClosed
	}

	conn, err := dialer.Dial(run.Context(), name, port)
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

func wantDialTarget(name string, port uint16, agy, busy bool) (bool, bool, error) {
	model := (name == llmproxy.Name || agy && name == llmproxy.AgyTokenHost) && port == 443
	reserved := agy && strings.EqualFold(strings.TrimSuffix(name, "."), llmproxy.AgyTokenHost)

	switch {
	case model && busy:
		return true, false, llmproxy.ErrBusy
	case model:
		return true, false, nil
	case reserved:
		return false, false, llmproxy.ErrTarget
	default:
		return false, true, net.ErrClosed
	}
}

func TestLocalEgress(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var config supervisor.Config

		ConnectPublic(&config)

		denied := rapid.SampledFrom([]string{"::ffff:10.0.0.1", "100.127.0.1"}).Draw(run, "denied")
		conn, err := config.Dial(t.Context(), denied, 443)

		if conn != nil || !errors.Is(err, network.ErrDenied) {
			run.Fatalf("%s: got %v, %v", denied, conn, err)
		}

		const public = "public.example"

		peer := new(net.TCPConn)
		port := rapid.Uint16Range(1, 65535).Draw(run, "port")
		dial := publicDial(func(_ context.Context, name string, got uint16) (egress.Conn, error) {
			if name == public && got == port {
				return peer, nil
			}

			return (*net.TCPConn)(nil), net.ErrClosed
		})
		refusal := net.ErrClosed

		if rapid.Bool().Draw(run, "profile") {
			model, _ := recorded(func(string, uint16) error { return nil })
			model.outside = dial
			dial, refusal = model.Dial, errRefused
		}

		wantConn := map[string]guestconn.Conn{public: peer}
		wantErr := map[string]error{"missing.example": refusal}

		for _, name := range rapid.Permutation([]string{public, "missing.example"}).Draw(run, "dial order") {
			conn, err := dial(t.Context(), name, port)
			if conn != wantConn[name] || !errors.Is(err, wantErr[name]) {
				run.Fatalf("dial %s: %v, %v", name, conn, err)
			}
		}
	})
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
			Name:  rapid.SampledFrom([]string{llmproxy.Name, "other.example"}).Draw(run, "name"),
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

	dialer, logs := recorded(func(string, uint16) error { return nil })
	dialer.outside = func(context.Context, string, uint16) (guestconn.Conn, error) {
		return nil, net.ErrClosed
	}

	for _, next := range plan {
		time.Sleep(next.Wait)

		log := &otherLog
		if next.Name == llmproxy.Name {
			log = &modelLog
		}

		for range next.Dials {
			through := next.Name == llmproxy.Name && fits(started, 64, time.Second)
			if through {
				started = append(started, time.Now())
			}

			logs.Reset()

			_, err := dialer.Dial(ctx, next.Name, 443)
			if !log.next(logs.String()) || (err == nil) != through {
				return fmt.Sprintf("%s, %d dials to the model before: %v, and the log %q",
					next.Name, len(started), err, logs)
			}
		}
	}

	return ""
}

// A flood of refused dials leaves all 16 places of the proxy to the model, and a
// closed connection gives its place back.
func TestDialPlaces(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		log := slog.New(slog.DiscardHandler)
		proxy, _, err := newModelProxy(log, "workload-1", "claude-code:try", "/none/link.sock")
		requireOK(t, err)

		go proxy.Run(t.Context())

		dialer := newModelDialer(log, proxy)
		dialer.outside = func(context.Context, string, uint16) (guestconn.Conn, error) {
			return nil, net.ErrClosed
		}

		for range 1000 {
			go func() { _, _ = dialer.Dial(t.Context(), "other.example", 443) }()
		}

		var last interface{ Close() error }

		for range 16 {
			last, err = dialer.Dial(t.Context(), llmproxy.Name, 443)
			requireOK(t, err)
		}

		conn, err := dialer.Dial(t.Context(), llmproxy.Name, 443)
		if conn != nil || !errors.Is(err, errRefused) {
			t.Errorf("the 17th: %v, %v", conn, err)
		}

		requireOK(t, last.Close())
		synctest.Wait()

		_, err = dialer.Dial(t.Context(), llmproxy.Name, 443)
		requireOK(t, err)
	})
}

// The container gets the one name, the certificate, and exactly these variables in
// front of the workload's own. No other one may change how the harness runs.
func TestAllowModel(t *testing.T) {
	t.Parallel()

	const (
		wantClaude = "ANTHROPIC_BASE_URL=https://llm.afakt.internal " +
			"CLAUDE_CODE_OAUTH_TOKEN=placeholder NODE_EXTRA_CA_CERTS=/.afakt/ca/afakt.pem"
		wantCodex = "CODEX_CA_CERTIFICATE=/.afakt/ca/afakt.pem"
		wantAgy   = "CLOUD_CODE_URL=https://llm.afakt.internal " +
			"USER_INFO_OVERRIDE_URL=https://llm.afakt.internal/oauth2/v2/userinfo " +
			"AGY_CA_CERT=/.afakt/ca/afakt.pem"
	)

	// The API providers have no program in a workload, so they get no variables.
	wants := map[llmprofile.Provider]string{
		llmprofile.ClaudeCode:   wantClaude,
		llmprofile.Codex:        wantCodex,
		llmprofile.Agy:          wantAgy,
		llmprofile.AnthropicAPI: "",
		llmprofile.GeminiAPI:    "",
		llmprofile.OpenAIAPI:    "",
	}

	for _, provider := range llmprofile.Providers() {
		want := strings.Fields(wants[provider])

		var params guestv1.ContainerCreateParams

		allowModel(&params, provider, []byte("certificate"))

		if !slices.Equal(*params.Env, want) || *params.CaCertificate != "certificate" ||
			!slices.Equal(*params.Names, []string{"llm.afakt.internal"}) {
			t.Errorf("%s: got %q, %q and %q",
				provider, *params.Env, *params.CaCertificate, *params.Names)
		}

		params.Env = &[]string{"A=b"}

		allowModel(&params, provider, nil)

		if !slices.Equal(*params.Env, append(want, "A=b")) {
			t.Errorf("%s: got %q", provider, *params.Env)
		}
	}
}
