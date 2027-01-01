// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/trace"

	sdklog "go.opentelemetry.io/otel/sdk/log"
)

var errMadeUp = errors.New("made up")

// memory is an exporter that keeps the records.
type memory struct {
	sync.Mutex

	records []sdklog.Record
}

func (m *memory) Export(_ context.Context, records []sdklog.Record) error {
	m.Lock()
	defer m.Unlock()

	for _, record := range records {
		m.records = append(m.records, record.Clone())
	}

	return nil
}

func (*memory) Shutdown(context.Context) error   { return nil }
func (*memory) ForceFlush(context.Context) error { return nil }

// hidden has a field that no JSON line shows.
type hidden struct {
	Name  string `json:"name"`
	token string
}

// A record has the trace of the span that's active, and of a value only what a line on standard error has. A value
// whose Error panics gives a record with a fixed text and no crash.
func TestRecords(t *testing.T) {
	t.Parallel()

	kept := new(memory)
	provider := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewSimpleProcessor(kept)))
	log := slog.New(bridged(provider, slog.LevelInfo))

	ctx, span := trace.NewTracerProvider().Tracer("test").Start(t.Context(), "work")
	defer span.End()

	log.DebugContext(ctx, "too low")
	log.With("with", hidden{"a", "made-up"}).WithGroup("group").InfoContext(ctx, "a line",
		"value", &hidden{"b", "made-up"}, "error", errMadeUp,
		"panicked", (*os.PathError)(nil), slog.Group("more", "error", errMadeUp))

	if len(kept.records) != 1 {
		t.Fatalf("got %d records, want one", len(kept.records))
	}

	record := &kept.records[0]
	if !record.TraceID().IsValid() || record.TraceID() != span.SpanContext().TraceID() ||
		record.SpanID() != span.SpanContext().SpanID() {
		t.Errorf("the record has trace %s and span %s", record.TraceID(), record.SpanID())
	}

	var got string

	record.WalkAttributes(func(attr attribute.KeyValue) bool {
		got += string(attr.Key) + "=" + attr.Value.String() + " "

		return true
	})

	want := `with={"name":"a"} group={"error":"made up","more":{"error":"made up"},` +
		`"panicked":"!ERROR: value panicked","value":"{\"name\":\"b\"}"} `
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
