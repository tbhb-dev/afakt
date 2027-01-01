// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package telemetry

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
)

// exporter is a value of a line that the collector mustn't get as it is, such as text that somebody chose. Standard
// error gets the value, by its MarshalText, and the collector gets what Exported returns.
type exporter interface{ Exported() string }

// remote hands the collector the records of the level that standard error gets, with the values that a JSON line there
// has. The bridge by itself would print a struct with all its fields, also the ones that no line shows.
type remote struct {
	next  slog.Handler
	level slog.Level
}

func (r remote) Enabled(_ context.Context, level slog.Level) bool { return level >= r.level }

func (r remote) Handle(ctx context.Context, record slog.Record) error {
	copied := slog.NewRecord(record.Time, record.Level, record.Message, record.PC)

	record.Attrs(func(attr slog.Attr) bool {
		copied.AddAttrs(plain(attr))

		return true
	})

	err := r.next.Handle(ctx, copied)
	if err != nil {
		return fmt.Errorf("hand a record to the bridge: %w", err)
	}

	return nil
}

func (r remote) WithAttrs(attrs []slog.Attr) slog.Handler {
	return remote{next: r.next.WithAttrs(plainAll(attrs)), level: r.level}
}

func (r remote) WithGroup(name string) slog.Handler {
	return remote{next: r.next.WithGroup(name), level: r.level}
}

func plainAll(attrs []slog.Attr) []slog.Attr {
	made := make([]slog.Attr, len(attrs))
	for i, attr := range attrs {
		made[i] = plain(attr)
	}

	return made
}

// plain returns attr as [slog.JSONHandler] writes it: an error as its text, and any other value of a type of its own as
// its JSON. Of an exporter, it returns what that gives the collector.
func plain(attr slog.Attr) slog.Attr {
	attr.Value = attr.Value.Resolve()
	if attr.Value.Kind() == slog.KindGroup {
		attr.Value = slog.GroupValue(plainAll(attr.Value.Group())...)
	}

	if attr.Value.Kind() != slog.KindAny {
		return attr
	}

	value, got := attr.Value.Any(), "!ERROR: value panicked"
	if own, ok := value.(exporter); ok {
		return slog.String(attr.Key, own.Exported())
	}

	_, marshals := value.(json.Marshaler)

	func() {
		defer func() { _ = recover() }()

		if failed, ok := value.(error); ok && !marshals {
			got = failed.Error()

			return
		}

		text, err := json.Marshal(value)
		got = "!ERROR: no JSON for this value"

		if err == nil {
			got = string(text)
		}
	}()

	return slog.String(attr.Key, got)
}
