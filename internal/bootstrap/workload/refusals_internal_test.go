// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/egress"
	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/network"
)

var errOther = errors.New("not denied")

type refusalCase struct {
	rule string
	err  error
}

type ruleModel struct {
	seen map[refusedTarget]bool
	full bool
}

// TestRefusalsKeepTheRule checks that the first refusal of each target under a
// rule logs that rule, repeats stay silent, target 1,001 logs once that the
// rule's list is full, and a full rule never hides another rule's refusals.
func TestRefusalsKeepTheRule(t *testing.T) {
	t.Parallel()

	policy := egress.NewPolicy(nil)
	cases := []refusalCase{
		{"private address", policy.Check(netip.MustParseAddrPort("10.0.0.1:443"))},
		{"loopback address", policy.Check(netip.MustParseAddrPort("127.0.0.1:443"))},
		{
			internalRule,
			fmt.Errorf("%w: api.afakt.internal port 443 is an internal name", network.ErrDenied),
		},
	}

	rapid.Check(t, func(run *rapid.T) {
		var buf bytes.Buffer

		log := newRefusals(slog.New(slog.NewTextHandler(&buf, nil)))
		model := make(map[string]*ruleModel, len(cases))

		if log.record(t.Context(), "example.com", 443, errOther) || buf.Len() != 0 {
			run.Fatalf("non-denied error logged %q", buf.String())
		}

		for range rapid.IntRange(1, 3).Draw(run, "bursts") {
			pick := cases[rapid.IntRange(0, len(cases)-1).Draw(run, "rule")]
			playBurst(t, run, log, &buf, model, pick)
		}
	})
}

func playBurst(
	t *testing.T,
	run *rapid.T,
	log *refusals,
	buf *bytes.Buffer,
	model map[string]*ruleModel,
	pick refusalCase,
) {
	t.Helper()

	size := rapid.OneOf(
		rapid.IntRange(1, 15),
		rapid.IntRange(maxRefused-2, maxRefused+3),
		rapid.IntRange(1, 1500),
	).Draw(run, "size")
	repeat := rapid.Bool().Draw(run, "repeat")

	state := model[pick.rule]
	if state == nil {
		state = &ruleModel{seen: make(map[refusedTarget]bool), full: false}
		model[pick.rule] = state
	}

	for i := range size {
		name := fmt.Sprintf("h%d.example", i)
		port := uint16(443)

		if repeat && i > 0 {
			name = fmt.Sprintf("h%d.example", i/2)
		}

		buf.Reset()

		got := log.record(t.Context(), name, port, pick.err)
		checkRefusalLine(run, state, pick, name, port, got, buf.String())
	}
}

func checkRefusalLine(
	run *rapid.T,
	state *ruleModel,
	pick refusalCase,
	name string,
	port uint16,
	handled bool,
	line string,
) {
	run.Helper()

	if !handled {
		run.Fatalf("%s: expected handled=true", pick.rule)
	}

	target := refusedTarget{name: name, port: port}

	switch {
	case state.full || state.seen[target]:
		if line != "" {
			run.Fatalf("%s %s: unexpected line %q", pick.rule, name, line)
		}
	case len(state.seen) >= maxRefused:
		state.full = true
		wantRule := fmt.Sprintf("rule=%q", pick.rule)

		if !strings.Contains(line, fullMsg) || !strings.Contains(line, wantRule) {
			run.Fatalf("%s %s: got %q, want full line with %s", pick.rule, name, line, wantRule)
		}
	default:
		state.seen[target] = true

		if missing := missingRefusalAttr(line, pick.rule, name, port); missing != "" {
			run.Fatalf("%s:%d log %q missing %q", name, port, line, missing)
		}
	}
}

func missingRefusalAttr(line, rule, name string, port uint16) string {
	want := []string{
		refusedMsg,
		"name=" + name,
		fmt.Sprintf("port=%d", port),
		"protocol=tcp",
		fmt.Sprintf("rule=%q", rule),
		"reason=",
	}

	for _, part := range want {
		if !strings.Contains(line, part) {
			return part
		}
	}

	return ""
}

// TestRefusedAtOnce swaps slog.Default(), so it can't run in parallel with
// TestLocalEgress.
//
//nolint:paralleltest // Swaps slog.Default(), which TestLocalEgress logs to in parallel.
func TestRefusedAtOnce(t *testing.T) {
	var buf bytes.Buffer

	old := slog.Default()

	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	for _, withProfile := range []bool{false, true} {
		var config supervisor.Config

		ConnectPublic(&config)

		modelPath := attachTestModel(t, withProfile, &config)

		for _, target := range []struct {
			name string
			port uint16
			rule string
		}{
			{"10.0.0.1", 22, "private address"},
			{"api.afakt.internal", 443, internalRule},
		} {
			buf.Reset()

			var (
				dialErr error
				elapsed time.Duration
			)

			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				conn, err := config.Dial(t.Context(), target.name, target.port)
				elapsed = time.Since(start)
				dialErr = err

				if conn != nil {
					t.Errorf("profile=%t %s:%d connected", withProfile, target.name, target.port)
				}
			})

			checkDialRefusal(t, withProfile, target.name, target.port, target.rule,
				elapsed, dialErr, buf.String(), modelPath)
		}
	}
}

func attachTestModel(t *testing.T, withProfile bool, config *supervisor.Config) string {
	t.Helper()

	if !withProfile {
		return ""
	}

	dir := t.TempDir()
	modelPath := filepath.Join(dir, "model.log")
	model := vmprovider.Model{
		Profile: "claude-code:try",
		Socket:  filepath.Join(dir, "none.sock"),
		Log:     modelPath,
	}

	stop, err := ConnectModel("workload-1", model, config)
	requireOK(t, err)
	t.Cleanup(stop)

	return modelPath
}

func checkDialRefusal(
	t *testing.T,
	withProfile bool,
	name string,
	port uint16,
	rule string,
	elapsed time.Duration,
	dialErr error,
	line, modelPath string,
) {
	t.Helper()

	if elapsed != 0 {
		t.Errorf("profile=%t %s:%d waited %s", withProfile, name, port, elapsed)
	}

	if withProfile {
		checkProfileRefusal(t, name, port, dialErr, modelPath)
	} else if !errors.Is(dialErr, network.ErrDenied) {
		t.Errorf("profile=false %s:%d got %v, want ErrDenied", name, port, dialErr)
	}

	if missing := missingRefusalAttr(line, rule, name, port); missing != "" {
		t.Errorf("profile=%t %s:%d log %q missing %q", withProfile, name, port, line, missing)
	}
}

func checkProfileRefusal(t *testing.T, name string, port uint16, dialErr error, modelPath string) {
	t.Helper()

	if dialErr == nil || dialErr.Error() != errRefused.Error() ||
		errors.Is(dialErr, network.ErrDenied) {
		t.Errorf("profile=true %s:%d got %v, want errRefused", name, port, dialErr)
	}

	data, err := os.ReadFile(modelPath) //nolint:gosec // Test temp file.
	if err != nil || strings.Contains(string(data), name) {
		t.Errorf("model log for %s:%d: %q, %v", name, port, data, err)
	}
}

func TestTwoWorkloadsAllowed(t *testing.T) {
	t.Parallel()

	first := netip.MustParseAddrPort("10.254.254.1:5432")
	second := netip.MustParseAddrPort("10.254.254.2:6379")

	var cfgA, cfgB supervisor.Config

	ConnectPublic(&cfgA, first)
	ConnectPublic(&cfgB, second)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Each workload's own exception passes policy, and the other's is denied.
	// How an allowed connect ends depends on the system, so only ErrDenied counts.
	for _, test := range []struct {
		name   string
		cfg    supervisor.Config
		target netip.AddrPort
		denied bool
	}{
		{"A own", cfgA, first, false},
		{"A other", cfgA, second, true},
		{"B own", cfgB, second, false},
		{"B other", cfgB, first, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, err := test.cfg.Dial(ctx, test.target.Addr().String(), test.target.Port())
			if errors.Is(err, network.ErrDenied) != test.denied {
				t.Errorf("%s: got %v, want denied=%t", test.name, err, test.denied)
			}
		})
	}
}
