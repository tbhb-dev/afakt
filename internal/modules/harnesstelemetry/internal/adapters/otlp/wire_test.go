// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package otlp_test

import (
	"bytes"
	"errors"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/harnesstelemetry/internal/adapters/otlp"
)

func field(number protowire.Number, payload []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, number, protowire.BytesType), payload)
}

func exportWire(resource, records []byte) []byte {
	return field(1, append(resource, field(2, records)...))
}

func TestRejectBeforeParsing(t *testing.T) {
	t.Parallel()

	// This also contains invalid UTF-8. Decoding it before counting would fail
	// with ErrInvalid before seeing the empty records.
	records := append(field(2, field(3, []byte{0xff})), bytes.Repeat(field(2, nil), 10_000)...)

	export, err := otlp.ParseLogs(exportWire(nil, records), instance())
	if !errors.Is(err, otlp.ErrLimit) || export != nil {
		t.Fatalf("export present = %t, error = %v", export != nil, err)
	}
}

func TestWireNeverPanics(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(t *rapid.T) {
		data := rapid.SliceOfN(rapid.Byte(), 0, 256).Draw(t, "wire")
		_, _ = otlp.ParseLogs(data, instance())
		_, _ = otlp.ParseTraces(data, instance())
	})
}
