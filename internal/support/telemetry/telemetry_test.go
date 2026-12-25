// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry_test

import (
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"

	metrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	collect "go.opentelemetry.io/proto/otlp/collector/trace/v1"

	"go.tbhb.dev/afakt/internal/support/faults"
	"go.tbhb.dev/afakt/internal/support/telemetry"
)

const (
	child = "TELEMETRY_TEST_CHILD" // The address of the collector for TestMain.

	// OpenTelemetry's own code reads the headers. It would log the second one, which has no name.
	headers = "OTEL_EXPORTER_OTLP_HEADERS"
	tokens  = "authorization=made-up-token,made-up-token"
)

// collector takes telemetry over gRPC. It counts connections, and keeps what arrives, the spans as text.
type collector struct {
	collect.UnimplementedTraceServiceServer
	net.Listener

	connections atomic.Int32
	got         chan string
	durations   durations
}

// durations is the part of a collector that takes metrics.
type durations struct {
	metrics.UnimplementedMetricsServiceServer

	got chan *metrics.ExportMetricsServiceRequest
}

func (d durations) Export(
	_ context.Context, sent *metrics.ExportMetricsServiceRequest,
) (*metrics.ExportMetricsServiceResponse, error) {
	d.got <- sent

	return new(metrics.ExportMetricsServiceResponse), nil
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

func (c *collector) url() string { return "http://person:made-up-password@" + c.Addr().String() }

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
	silent.durations.got = make(chan *metrics.ExportMetricsServiceRequest, 1)

	return silent
}

// serve returns a collector that answers. Without the service, it refuses everything.
func serve(t *testing.T, service bool) *collector {
	t.Helper()

	server, started := grpc.NewServer(), listen(t)
	if service {
		collect.RegisterTraceServiceServer(server, started)
		metrics.RegisterMetricsServiceServer(server, started.durations)
	}

	go func() { _ = server.Serve(started) }()

	t.Cleanup(server.Stop)

	return started
}

// send makes calls that fail, as a command with this address does. It returns how long the end took.
func send(address string, calls int, limit time.Duration) (time.Duration, error) {
	ctx := context.Background()
	opts := faults.Options{Operation: "test.call", Subject: "ghcr.io", Limit: time.Minute, Tries: 1}
	lookup := func(name string) (string, bool) {
		return address, address != "" && name == "OTEL_EXPORTER_OTLP_ENDPOINT"
	}

	providers, err := telemetry.New(ctx, "afakt", "v1.2.3", lookup)
	if providers != nil {
		opts.Telemetry, err = faults.NewTelemetry(providers.Tracers, providers.Meters)
	}

	for range calls {
		_ = faults.Call(ctx, opts, func(context.Context) error { return os.ErrPermission })
	}

	start := time.Now()

	if providers != nil {
		providers.Stop(limit)
	}

	return time.Since(start), err
}

// labels returns the name and the labels of each point of a histogram.
func labels(sent *metrics.ExportMetricsServiceRequest) []string {
	var found []string

	for _, source := range sent.GetResourceMetrics() {
		for _, scope := range source.GetScopeMetrics() {
			for _, metric := range scope.GetMetrics() {
				for _, point := range metric.GetHistogram().GetDataPoints() {
					all := map[string]string{}
					for _, label := range point.GetAttributes() {
						all[label.GetKey()] = label.GetValue().GetStringValue()
					}

					found = append(found, fmt.Sprint(metric.GetName(), point.GetCount(), all))
				}
			}
		}
	}

	return found
}

// Nothing connects to a collector without its address in the one variable, or before there's something to send. No
// error has the password from a broken address.
func TestNoConnection(t *testing.T) {
	target := serve(t, true)
	// OpenTelemetry's own code reads these.
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", target.url())
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", target.url())

	for _, item := range []struct {
		address string
		calls   int
		fails   bool
	}{
		{"", 1, false},
		{target.url(), 0, false},
		{target.Addr().String(), 1, true},
		{"collector", 1, true},
		{target.url() + "port", 1, true}, // The parser's error repeats it.
	} {
		_, err := send(item.address, item.calls, time.Minute)
		if (err != nil) != item.fails || target.connections.Load() != 0 ||
			strings.Contains(fmt.Sprint(err), "made-up") {
			t.Errorf("%+v: %v, and %d connections", item, err, target.connections.Load())
		}
	}
}

// With a call, a collector gets one span and one duration. Neither has a password, a token, or the text of an error.
func TestSend(t *testing.T) {
	t.Setenv(headers, tokens)

	target := serve(t, true)

	_, err := send(target.url(), 1, time.Minute)
	if err != nil || len(target.got) != 1 || len(target.durations.got) != 1 {
		t.Fatalf("got %d spans, %d histograms, and %v, want one each",
			len(target.got), len(target.durations.got), err)
	}

	span, durations := <-target.got, <-target.durations.got
	check(t, span, []string{`"ghcr.io"`}, nil)
	check(t, durations.String(), nil, []string{"ghcr.io"})

	want := "afakt.call.duration1 " +
		"map[afakt.call.operation:test.call afakt.call.outcome:failed error.type:failure]"
	if got := labels(durations); !slices.Equal(got, []string{want}) {
		t.Errorf("got %q, want only %q", got, want)
	}
}

// check looks for texts that a message has to have, or must not have, beside those that apply to each one.
func check(t *testing.T, sent string, wants, bans []string) {
	t.Helper()

	for _, want := range append(wants,
		"service.name", `"afakt"`, "service.version", `"v1.2.3"`, `"test.call"`) {
		if !strings.Contains(sent, want) {
			t.Errorf("want %s: %s", want, sent)
		}
	}

	for _, ban := range append(bans, "made-up", os.ErrPermission.Error()) {
		if strings.Contains(sent, ban) {
			t.Errorf("don't want %s: %s", ban, sent)
		}
	}
}

// Spans that a collector never confirms don't hold up the durations, and both share one limit.
func TestStopTogether(t *testing.T) {
	t.Parallel()

	target := serve(t, true)
	target.got <- "" // It's full, so the collector can't take the span.

	const limit = time.Second

	took, err := send(target.url(), 1, limit)
	if err != nil || len(target.durations.got) != 1 || took < limit || took >= 2*limit {
		t.Errorf("got %d histograms after %s: %v", len(target.durations.got), took, err)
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

		cmd.Env = append(os.Environ(), child+"="+target.url(), headers+"="+tokens)

		output, err := cmd.CombinedOutput()
		if err != nil || len(output) != 0 {
			t.Errorf("%s: %v, %s", name, err, output)
		}
	}
}
