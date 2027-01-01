// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package telemetry makes a program's logger, and sends its log records, spans, and metrics to the collector that a
// person has chosen.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/go-logr/logr"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploggrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"

	sdklog "go.opentelemetry.io/otel/sdk/log"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	apitrace "go.opentelemetry.io/otel/trace"
)

const (
	endpoint    = "OTEL_EXPORTER_OTLP_ENDPOINT"
	traceParent = "traceparent"

	unsent = "can't send telemetry to the collector: check that " + endpoint + " has the URL of its gRPC port"
)

// Program is what [Start] needs to know about the program that calls it.
type Program struct {
	Service, Version string
	Lookup           func(string) (string, bool) // Reads the environment.
	Stderr           io.Writer
	Level            slog.Level // Of the logger, for standard error and the collector alike.
	Format           string     // Of the lines on standard error: text, or else JSON.
}

// Providers send what they record to one collector, in the background.
type Providers struct {
	Tracers *trace.TracerProvider
	Meters  *metric.MeterProvider

	logs   *sdklog.LoggerProvider
	local  *slog.Logger // Writes to standard error only.
	failed sync.Once
}

// Start returns the program's logger, which writes to standard error. With the URL of a collector's gRPC port in
// OTEL_EXPORTER_OTLP_ENDPOINT, the logger also sends each record there, and Start returns providers for spans and
// metrics. Without it, the providers are nil, and nothing starts. Nothing connects before there's something to send.
//
// A collector that fails gets one warning on standard error. Start silences the log and the errors of OpenTelemetry in
// this process.
func Start(ctx context.Context, program Program) (*slog.Logger, *Providers, error) {
	opts := &slog.HandlerOptions{AddSource: false, Level: program.Level, ReplaceAttr: nil}

	var stderr slog.Handler = slog.NewJSONHandler(program.Stderr, opts)
	if program.Format == "text" {
		stderr = slog.NewTextHandler(program.Stderr, opts)
	}

	address, _ := program.Lookup(endpoint)
	if address == "" {
		return slog.New(stderr), nil, nil
	}

	// The exporter would send to a default address instead of a broken one.
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, nil, fmt.Errorf("%s has no http or https URL: %w", endpoint, os.ErrInvalid)
	}

	// Both would write to standard error.
	otel.SetLogger(logr.Discard())
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(error) {}))

	made := &Providers{
		Tracers: nil,
		Meters:  nil,
		logs:    nil,
		local:   slog.New(stderr),
		failed:  sync.Once{},
	}

	err = made.connect(ctx, address, program)
	if err != nil {
		return nil, nil, fmt.Errorf("make the exporters: %w", err)
	}

	return slog.New(slog.NewMultiHandler(stderr, bridged(made.logs, program.Level))), made, nil
}

// bridged is the handler that sends records of level and above to the collector, through provider.
func bridged(provider log.LoggerProvider, level slog.Level) slog.Handler {
	return remote{
		next:  otelslog.NewHandler("go.tbhb.dev/afakt", otelslog.WithLoggerProvider(provider)),
		level: level,
	}
}

// Stop sends the rest and ends the providers. It returns after limit at the latest, and what's left then is lost.
// Without providers, it does nothing. The end of ctx doesn't cut it short.
func (p *Providers) Stop(ctx context.Context, limit time.Duration) {
	if p == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
	defer cancel()

	// All at once, so that a slow answer to one doesn't use up the time of the others.
	var all sync.WaitGroup

	for _, end := range []func(context.Context) error{p.Tracers.Shutdown, p.Meters.Shutdown, p.logs.Shutdown} {
		all.Go(func() { p.report(ctx, end(ctx)) })
	}

	all.Wait()
}

// connect makes the providers, each with an exporter to address that doesn't retry.
func (p *Providers) connect(ctx context.Context, address string, program Program) error {
	var never otlptracegrpc.RetryConfig

	watch := grpc.WithChainUnaryInterceptor(p.watch)
	spans, spansErr := otlptracegrpc.New(ctx, otlptracegrpc.WithEndpointURL(address),
		otlptracegrpc.WithRetry(never), otlptracegrpc.WithDialOption(watch))
	metrics, metricsErr := otlpmetricgrpc.New(
		ctx,
		otlpmetricgrpc.WithEndpointURL(address),
		otlpmetricgrpc.WithRetry(otlpmetricgrpc.RetryConfig(never)),
		otlpmetricgrpc.WithDialOption(watch),
	)
	logs, logsErr := otlploggrpc.New(ctx, otlploggrpc.WithEndpointURL(address),
		otlploggrpc.WithRetry(otlploggrpc.RetryConfig(never)), otlploggrpc.WithDialOption(watch))

	programSource := resource.NewSchemaless(
		semconv.ServiceName(program.Service), semconv.ServiceVersion(program.Version),
	)
	// A later resource wins: the person's environment over the default, and the program's name over both.
	source, envErr := resource.Merge(resource.Environment(), programSource)
	logSource, logEnvErr := resource.Merge(
		resource.NewSchemaless(semconv.DeploymentEnvironmentNameProduction), source,
	)

	err := errors.Join(spansErr, metricsErr, logsErr, envErr, logEnvErr)
	if err != nil {
		return err
	}

	p.Tracers = trace.NewTracerProvider(trace.WithBatcher(spans), trace.WithResource(source))
	p.Meters = metric.NewMeterProvider(
		metric.WithReader(metric.NewPeriodicReader(recorded{metrics})), metric.WithResource(source),
	)
	p.logs = sdklog.NewLoggerProvider(
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logs)), sdklog.WithResource(logSource),
	)

	return nil
}

// watch reports a request to the collector that fails.
func (p *Providers) watch(
	ctx context.Context, method string, request, reply any, conn *grpc.ClientConn,
	invoke grpc.UnaryInvoker, opts ...grpc.CallOption,
) error {
	err := invoke(ctx, method, request, reply, conn, opts...)
	p.report(ctx, err)

	return err
}

// report warns about the first failure. The line has only the gRPC code, because the text of the error can have the
// collector's address.
func (p *Providers) report(ctx context.Context, err error) {
	if err == nil {
		return
	}

	code := status.Code(err)
	if errors.Is(err, context.DeadlineExceeded) {
		code = status.FromContextError(context.DeadlineExceeded).Code()
	}

	p.failed.Do(func() {
		p.local.WarnContext(context.WithoutCancel(ctx), unsent, "error.type", code.String())
	})
}

// recorded sends metrics only if there are some, so that a program that records none never connects for them.
type recorded struct{ metric.Exporter }

// Export sends all, unless it's empty.
func (r recorded) Export(ctx context.Context, all *metricdata.ResourceMetrics) error {
	if len(all.ScopeMetrics) == 0 {
		return nil
	}

	err := r.Exporter.Export(ctx, all)
	if err != nil {
		return fmt.Errorf("export metrics: %w", err)
	}

	return nil
}

// TraceParent returns the W3C traceparent of the span of ctx, for [Resume]. It's empty without one.
func TraceParent(ctx context.Context) string {
	carrier := propagation.MapCarrier{}
	propagation.TraceContext{}.Inject(ctx, carrier)

	return carrier.Get(traceParent)
}

// Resume returns ctx in the trace of a saved traceparent, and of no span that ctx already has.
func Resume(ctx context.Context, saved string) context.Context {
	ctx = apitrace.ContextWithSpanContext(ctx, apitrace.SpanContext{})

	return propagation.TraceContext{}.Extract(ctx, propagation.MapCarrier{traceParent: saved})
}
