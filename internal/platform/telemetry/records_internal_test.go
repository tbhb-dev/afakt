// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strings"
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

// kept is a value that only standard error gets as it is.
type kept string

func (k kept) MarshalText() ([]byte, error) { return []byte(k), nil }
func (kept) Exported() string               { return "[present]" }

// Both formats of standard error have the value of an exporter, and the collector doesn't.
func TestExportedValues(t *testing.T) {
	t.Parallel()

	const chosen = "made-up"

	var lines strings.Builder

	sent := new(memory)
	provider := sdklog.NewLoggerProvider(sdklog.WithProcessor(sdklog.NewSimpleProcessor(sent)))
	log := slog.New(slog.NewMultiHandler(slog.NewJSONHandler(&lines, nil),
		slog.NewTextHandler(&lines, nil), bridged(provider, slog.LevelInfo)))

	log.With("with", kept(chosen)).InfoContext(t.Context(), "a line",
		slog.Group("group", "value", kept(chosen)))

	for _, want := range []string{
		`"with":"made-up"`, `"value":"made-up"`, "with=made-up", "group.value=made-up",
	} {
		if !strings.Contains(lines.String(), want) {
			t.Errorf("standard error has no %s: %s", want, lines.String())
		}
	}

	var got string

	sent.records[0].WalkAttributes(func(attr attribute.KeyValue) bool {
		got += string(attr.Key) + "=" + attr.Value.String() + " "

		return true
	})

	if want := `with=[present] group={"value":"[present]"} `; got != want {
		t.Errorf("the collector gets %s, want %s", got, want)
	}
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
