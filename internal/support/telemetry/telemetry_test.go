// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"

	collect "go.opentelemetry.io/proto/otlp/collector/trace/v1"

	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/telemetry"
)

const child = "TELEMETRY_TEST_CHILD" // The address of the collector for TestMain.

// collector takes spans over gRPC. It counts connections, and keeps what arrives as text.
type collector struct {
	collect.UnimplementedTraceServiceServer
	net.Listener

	connections atomic.Int32
	got         chan string
}

func (c *collector) Accept() (net.Conn, error) {
	conn, err := c.Listener.Accept()
	if err == nil {
		c.connections.Add(1)
	}

	return conn, err //nolint:wrapcheck // The server compares it.
}

func (c *collector) Export(
	_ context.Context, sent *collect.ExportTraceServiceRequest,
) (*collect.ExportTraceServiceResponse, error) {
	c.got <- sent.String()

	return new(collect.ExportTraceServiceResponse), nil
}

func (c *collector) url() string { return "http://" + c.Addr().String() }

// listen returns a collector that never answers.
func listen(t *testing.T) *collector {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = listener.Close() })

	silent := new(collector)
	silent.Listener, silent.got = listener, make(chan string, 1)

	return silent
}

// serve returns a collector that answers. Without the service, it refuses all spans.
func serve(t *testing.T, service bool) *collector {
	t.Helper()

	server, started := grpc.NewServer(), listen(t)
	if service {
		collect.RegisterTraceServiceServer(server, started)
	}

	go func() { _ = server.Serve(started) }()

	t.Cleanup(server.Stop)

	return started
}

// send makes calls, as a command with this address does. It returns how long the end took.
func send(address string, calls int, limit time.Duration) (time.Duration, error) {
	ctx := context.Background()
	opts := faults.Options{Operation: "test.call", Subject: "ghcr.io", Limit: time.Minute, Tries: 1}
	lookup := func(name string) (string, bool) {
		return address, address != "" && name == "OTEL_EXPORTER_OTLP_ENDPOINT"
	}

	providers, err := telemetry.New(ctx, "afakt", "v1.2.3", lookup)
	if providers != nil {
		opts.Telemetry, err = faults.NewTelemetry(providers.Tracers, nil)
	}

	for range calls {
		_ = faults.Call(ctx, opts, func(context.Context) error { return nil })
	}

	start := time.Now()

	if providers != nil {
		providers.Stop(limit)
	}

	return time.Since(start), err
}

// Nothing connects to a collector without its address in the one variable, or before there's something to send. With
// both, it gets one span.
func TestSend(t *testing.T) {
	target := serve(t, true)
	// OpenTelemetry's own code reads this one.
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", target.url())

	for _, item := range []struct {
		address string
		calls   int
		fails   bool
	}{
		{"", 1, false},
		{target.url(), 0, false},
		{target.Addr().String(), 1, true},
		{"collector", 1, true},
	} {
		_, err := send(item.address, item.calls, time.Minute)
		if (err != nil) != item.fails || target.connections.Load() != 0 {
			t.Errorf("%+v: %v, and %d connections", item, err, target.connections.Load())
		}
	}

	_, err := send(target.url(), 1, time.Minute)
	if err != nil || target.connections.Load() == 0 || len(target.got) != 1 {
		t.Fatalf("got %d messages and %v, want one", len(target.got), err)
	}

	got := <-target.got
	for _, want := range []string{
		"service.name", `"afakt"`, "service.version", `"v1.2.3"`, `"test.call"`, `"ghcr.io"`,
	} {
		if !strings.Contains(got, want) || strings.Count(got, "span_id:") != 1 {
			t.Errorf("want one span with %s: %s", want, got)
		}
	}
}

// TestMain is also the command that TestBrokenCollector starts.
func TestMain(m *testing.M) {
	address := os.Getenv(child)
	if address == "" {
		os.Exit(m.Run())
	}

	const limit = 500 * time.Millisecond

	took, err := send(address, 1, limit)
	if err != nil || took > 2*limit {
		_, _ = fmt.Fprintf(os.Stderr, "the end took %s: %v\n", took, err)
	}
}

// Without a working collector, a program ends in time and prints nothing.
func TestBrokenCollector(t *testing.T) {
	t.Parallel()

	gone := listen(t)
	_ = gone.Close()

	for name, target := range map[string]*collector{
		"never answers": listen(t), "gone": gone, "refuses": serve(t, false),
	} {
		//nolint:gosec // This test's own program.
		cmd := exec.CommandContext(t.Context(), os.Args[0])

		cmd.Env = append(os.Environ(), child+"="+target.url())

		output, err := cmd.CombinedOutput()
		if err != nil || len(output) != 0 {
			t.Errorf("%s: %v, %s", name, err, output)
		}
	}
}
