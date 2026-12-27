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

	"go.tbhb.dev/afakt/internal/adapter/outbound/vmprovider"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	"go.tbhb.dev/afakt/internal/domain/network"
)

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
			{"api.afakt.internal", 443, "internal name"},
		} {
			buf.Reset()

			var (
				dialErr error
				elapsed time.Duration
			)

			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				conn, err := config.Dial.Dial(t.Context(), target.name, target.port)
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

	want := fmt.Sprintf(
		"msg=\"refused a connection of the guest\" name=%s port=%d protocol=tcp rule=%q",
		name,
		port,
		rule,
	)
	if !strings.Contains(line, want) {
		t.Errorf("profile=%t: got the log %q, want %q", withProfile, line, want)
	}
}

func checkProfileRefusal(t *testing.T, name string, port uint16, dialErr error, modelPath string) {
	t.Helper()

	if dialErr == nil || dialErr.Error() != refusedDial ||
		errors.Is(dialErr, network.ErrDenied) {
		t.Errorf("profile=true %s:%d got %v, want the fixed refusal", name, port, dialErr)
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

			_, err := test.cfg.Dial.Dial(ctx, test.target.Addr().String(), test.target.Port())
			if errors.Is(err, network.ErrDenied) != test.denied {
				t.Errorf("%s: got %v, want denied=%t", test.name, err, test.denied)
			}
		})
	}
}
