// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	"go.tbhb.dev/afakt/internal/adapter/inbound/llmproxy"
	"go.tbhb.dev/afakt/internal/adapter/outbound/llmlink"
	"go.tbhb.dev/afakt/internal/adapter/supervisor"
	app "go.tbhb.dev/afakt/internal/app/supervisor"
	"go.tbhb.dev/afakt/internal/domain/network"
)

// refusedDial is all that a guest's connection hears about a refusal.
const refusedDial = "the host refuses this connection"

func TestLocalEgress(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		var config supervisor.Config

		ConnectPublic(&config)

		denied := rapid.SampledFrom([]string{"::ffff:10.0.0.1", "100.127.0.1"}).Draw(run, "denied")
		conn, err := config.Dial.Dial(t.Context(), denied, 443)

		if conn != nil || !errors.Is(err, network.ErrDenied) {
			run.Fatalf("%s: got %v, %v", denied, conn, err)
		}
	})
}

// The guest connection finds the proxy's own write limit on the connection, and a
// plain nil when the proxy refuses.
func TestTunnelWriteLimitSurvivesConversion(t *testing.T) {
	t.Parallel()

	var config supervisor.Config

	attachTestModel(t, true, &config)

	conn, err := config.Dial.Dial(t.Context(), network.ModelName, 443)
	requireOK(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	limit, ok := conn.(guestconn.WriteTimeout)
	if !ok || limit.WriteTimeout() != 5*time.Minute {
		t.Errorf("a %T has no limit of 5 minutes", conn)
	}

	refused, err := config.Dial.Dial(t.Context(), network.ModelName, 80)
	if refused != nil || err == nil {
		t.Errorf("port 80: got %v, %v", refused, err)
	}
}

// A flood of refused dials leaves all 16 places of the proxy to the model, and a
// closed connection gives its place back.
func TestDialPlaces(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		log := slog.New(slog.DiscardHandler)
		proxy, _, err := llmproxy.Open(
			llmlink.NewLocal(log, "/none/link.sock", "workload-1", "claude-code:try"),
		)
		requireOK(t, err)

		go proxy.Run(t.Context())

		dialer := app.NewModelDialer(log, proxy, nil)

		for range 1000 {
			go func() { _, _ = dialer.Dial(t.Context(), "other.example", 443) }()
		}

		var last interface{ Close() error }

		for range 16 {
			last, err = dialer.Dial(t.Context(), network.ModelName, 443)
			requireOK(t, err)
		}

		conn, err := dialer.Dial(t.Context(), network.ModelName, 443)
		if conn != nil || err == nil || err.Error() != refusedDial {
			t.Errorf("the 17th: %v, %v", conn, err)
		}

		requireOK(t, last.Close())
		synctest.Wait()

		_, err = dialer.Dial(t.Context(), network.ModelName, 443)
		requireOK(t, err)
	})
}
