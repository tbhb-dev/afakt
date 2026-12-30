// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package faults_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"pgregory.net/rapid"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"go.tbhb.dev/afakt/internal/platform/faults"
)

// collected is what a Telemetry recorded.
type collected struct {
	telemetry *faults.Telemetry
	spans     *tracetest.SpanRecorder
	reader    *metric.ManualReader
}

func collect(t *testing.T) collected {
	t.Helper()

	spans, reader := tracetest.NewSpanRecorder(), metric.NewManualReader()

	telemetry, err := faults.NewTelemetry(
		sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
		metric.NewMeterProvider(metric.WithReader(reader)),
	)
	if err != nil {
		t.Fatal(err)
	}

	return collected{telemetry: telemetry, spans: spans, reader: reader}
}

// only returns the one span that ended, and the one measurement.
func (c collected) only(
	ctx context.Context,
) (tracetest.SpanStub, metricdata.HistogramDataPoint[float64], error) {
	var (
		all    metricdata.ResourceMetrics
		points []metricdata.HistogramDataPoint[float64]
		none   metricdata.HistogramDataPoint[float64]
		span   tracetest.SpanStub
	)

	err := c.reader.Collect(ctx, &all)
	if err != nil {
		return span, none, fmt.Errorf("collect: %w", err)
	}

	for _, scope := range all.ScopeMetrics {
		for _, item := range scope.Metrics {
			if data, ok := item.Data.(metricdata.Histogram[float64]); ok &&
				item.Name == "afakt.call.duration" {
				points = append(points, data.DataPoints...)
			}
		}
	}

	spans := c.spans.Ended()
	if len(c.spans.Started()) != 1 || len(spans) != 1 || len(points) != 1 || points[0].Count != 1 {
		return span, none, fmt.Errorf(
			"%w: %d spans and the measurements %v",
			errCount,
			len(spans),
			points,
		)
	}

	return tracetest.SpanStubFromReadOnlySpan(spans[0]), points[0], nil
}

var errCount = errors.New("want one span and one measurement")

func encoded(set attribute.Set) string { return set.Encoded(attribute.DefaultEncoder()) }

// recording is what a call has to leave behind.
type recording struct {
	limit   time.Duration
	results []error // The last one repeats, errCancel cancels, and errPanic panics.
	outcome string
	tries   int
	kind    string // Only a failure has one.
}

// facts are the attributes, sorted by name.
func (r recording) facts(subject string) string {
	text := "afakt.call.operation=vmimage.resolve,afakt.call.outcome=" + r.outcome + subject
	if r.kind != "" {
		text += ",error.type=" + r.kind
	}

	return text
}

// check compares the whole text of the span and its labels. That shows that neither has the text of an error, and that
// no label has the subject.
func (r recording) check(
	t *testing.T,
	span tracetest.SpanStub,
	point metricdata.HistogramDataPoint[float64],
) {
	t.Helper()

	want := r.facts(fmt.Sprintf(",afakt.call.subject=ghcr.io,afakt.call.tries=%d", r.tries))
	if got := encoded(attribute.NewSet(span.Attributes...)); got != want {
		t.Errorf("the span has %s, want %s", got, want)
	}

	if got := encoded(point.Attributes); got != r.facts("") {
		t.Errorf("the labels are %s, want %s", got, r.facts(""))
	}

	if span.Status.Description != r.kind || (span.Status.Code == codes.Error) != (r.kind != "") {
		t.Errorf("the status is %+v", span.Status)
	}

	if span.Name != operation || span.SpanKind != trace.SpanKindClient || len(span.Events) != 0 {
		t.Errorf("got the %s span %s with %v", span.SpanKind, span.Name, span.Events)
	}

	took := span.EndTime.Sub(span.StartTime)
	if point.Sum != took.Seconds() || took < time.Duration(r.tries)*time.Second {
		t.Errorf("measured %v seconds, and the span took %s", point.Sum, took)
	}
}

func TestTelemetry(t *testing.T) {
	t.Parallel()

	const unnamed = "failure"

	for name, item := range map[string]recording{
		"works at once":      {limit, []error{nil}, "ok", 1, ""},
		"recovers":           {limit, []error{errUnreachable, nil}, "recovered", 2, ""},
		"gives up":           {limit, []error{errUnreachable}, outcomeFailed, 3, faults.ImageRegistryUnreachable.String()},
		"unnamed error":      {limit, []error{errDiskFull}, outcomeFailed, 1, unnamed},
		"no time":            {0, []error{nil}, outcomeFailed, 0, unnamed},
		"the caller cancels": {limit, []error{errUnreachable, errCancel}, "canceled", 2, ""},
		// Something inside the try canceled, and the caller still waits.
		"a try cancels itself": {limit, []error{context.Canceled}, outcomeFailed, 1, unnamed},
		"a try panics":         {limit, []error{errUnreachable, errPanic}, outcomeFailed, 2, unnamed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				seen, tries := collect(t), 0
				seen.retry(t, item.limit, replay(item.results, &tries))

				span, point, err := seen.only(t.Context())
				if err != nil {
					t.Fatal(err)
				}

				item.check(t, span, point)
			})
		})
	}
}

const outcomeFailed = "failed"

var (
	errCancel = errors.New("cancel the call")
	errPanic  = errors.New("panic in the try")
)

// retry makes a call whose tries take a second each, and checks that they run inside its span.
func (c collected) retry(t *testing.T, limit time.Duration, try func(context.Context) error) {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	panics := false

	defer func() {
		if (recover() != nil) != panics {
			t.Error("the call changed whether there's a panic")
		}
	}()

	opts := options(nil, 3, limit)
	opts.Telemetry = c.telemetry

	_ = faults.Retry(ctx, opts, func(ctx context.Context) error {
		time.Sleep(time.Second)

		if started := c.spans.Started(); !trace.SpanContextFromContext(ctx).
			Equal(started[0].SpanContext()) {
			t.Error("a try ran outside the span")
		}

		err := try(ctx)
		if errors.Is(err, errCancel) {
			cancel()
		}

		if errors.Is(err, errPanic) {
			panics = true

			panic(err)
		}

		return err
	})
}

// Whatever happens, a call has one span and one measurement by the time that it returns. They agree with each other and
// with the result, and only a call that failed without a cancel has the status of an error.
func TestTelemetryAgreesWithResult(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		called, seen := plans(rapid.Bool()).Draw(run, "call"), collect(t)
		called.telemetry = seen.telemetry
		done := play(t, run, called)

		span, point, err := seen.only(t.Context())
		if err != nil {
			run.Fatal(err)
		}

		want := "ok"

		switch {
		case errors.Is(done.err, context.Canceled):
			want = "canceled"
		case done.err != nil:
			want = outcomeFailed
		case len(done.tries) > 1:
			want = "recovered"
		}

		recorded := attribute.NewSet(span.Attributes...)
		outcome, _ := recorded.Value("afakt.call.outcome")
		tries, _ := recorded.Value("afakt.call.tries")
		label, _ := point.Attributes.Value("afakt.call.outcome")

		if outcome.AsString() != want || label != outcome ||
			tries.AsInt64() != int64(len(done.tries)) ||
			(span.Status.Code == codes.Error) != (want == outcomeFailed) {
			run.Fatalf("got the span %s with %+v, and the labels %s, want %s",
				encoded(recorded), span.Status, encoded(point.Attributes), want)
		}
	})
}

func TestNoTelemetry(t *testing.T) {
	t.Parallel()

	// Without providers, it works and records nothing.
	silent, err := faults.NewTelemetry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, telemetry := range []*faults.Telemetry{nil, silent} {
		opts := options(nil, 1, limit)
		opts.Telemetry = telemetry

		err = faults.Call(t.Context(), opts, refuse)
		if !errors.Is(err, errUnreachable) {
			t.Errorf("got %v, want the error of the try", err)
		}
	}
}

// A refused call inside another one never runs, so it has no span.
func TestNestedHasNoSpan(t *testing.T) {
	t.Parallel()

	seen := collect(t)
	opts := options(nil, 1, limit)
	opts.Telemetry = seen.telemetry

	_ = faults.Call(
		t.Context(),
		opts,
		func(ctx context.Context) error { return faults.Call(ctx, opts, refuse) },
	)

	_, _, err := seen.only(t.Context())
	if err != nil {
		t.Error(err)
	}
}
