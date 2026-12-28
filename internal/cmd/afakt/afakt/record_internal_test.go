// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afakt

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/support/faults"
)

// A collector that never answers changes neither the output nor the status, and holds up the end for half a second.
func TestSilentCollector(t *testing.T) {
	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	silent := "http://" + listener.Addr().String()

	t.Cleanup(func() { _ = listener.Close() })

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", silent)

	var stdout, stderr strings.Builder

	build := BuildInfo{Version: "v1.2.3"}

	code := Main(t.Context(), build, []string{"version"}, &stdout, &stderr)
	if code != 0 || stdout.String() != "v1.2.3\n" || stderr.Len() != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q", code, &stdout, &stderr)
	}

	// No command makes a call on every system, so this one stands in for it.
	for _, address := range []string{"", "broken", silent} {
		lookup := func(string) (string, bool) { return address, true }
		calls, stop := record(t.Context(), "dev", lookup)
		opts := faults.Options{
			Operation: "test.call", Subject: "", Limit: time.Minute, Tries: 1, Telemetry: calls,
		}

		err = faults.Call(t.Context(), opts, func(context.Context) error { return nil })
		start := time.Now()

		stop()

		took := time.Since(start) // Only something to send holds up the end.
		if err != nil || (took >= flushLimit) != (address == silent) || took > 2*flushLimit {
			t.Errorf("%q: %v, and the end took %s", address, err, took)
		}
	}
}
