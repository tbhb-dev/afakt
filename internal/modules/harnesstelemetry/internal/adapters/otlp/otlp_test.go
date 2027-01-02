// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package otlp_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/harnesstelemetry/internal/adapters/otlp"
)

func instance() otlp.Identity {
	return otlp.Identity{
		WorkloadID: "workload", InstanceID: "instance", AgentID: "agent", LaunchID: "launch",
		Provider: "codex", Environment: "test",
		StartedAt: time.Unix(10_000, 0), EndedAt: time.Time{}, ArrivedAt: time.Unix(10_120, 0),
	}
}

func TestIdentity(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(check *rapid.T) {
		keys := rapid.StringMatching(`[a-z.]{0,24}`).Draw(check, "claim suffix")
		claims := []string{
			"afakt.workload.id", "deployment.environment.name", "service.name",
			"afakt." + keys, "deployment." + keys, "host." + keys, "service." + keys + ".test",
		}

		id := strings.Repeat("x", rapid.IntRange(7, 9).Draw(check, "span ID length"))
		testIdentity(check, claims, id)

		data := rapid.SliceOfN(rapid.Byte(), 0, 256).Draw(check, "arbitrary wire")
		_, _ = otlp.ParseLogs(data, instance())
		_, _ = otlp.ParseTraces(data, instance())
	})
}

func testIdentity(check *rapid.T, claims []string, spanID string) {
	res, scope := field(1, attributes(1, claims)), field(1, attributes(3, claims))
	traceID := []byte("0123456789abcdef")
	logRecord := field(2, attributes(6, claims), field(9, traceID), field(10, []byte(spanID)))
	logWire := append(exportWire(res, scope, logRecord), field(100, []byte("unknown-wire"))...)
	logs, err := otlp.ParseLogs(logWire, instance())
	require.NoError(check, err)
	verifyClaims(check, logs.String(), 3)

	link := field(13, field(1, traceID), field(2, []byte(spanID)), attributes(4, claims))
	span := field(2, field(1, traceID), field(2, []byte(spanID)), field(4, []byte(spanID)),
		attributes(9, claims), field(11, attributes(3, claims)), link)
	traces, err := otlp.ParseTraces(exportWire(res, scope, span), instance())
	require.NoError(check, err)
	verifyClaims(check, traces.String(), 5)

	record := logs.GetResourceLogs()[0].GetScopeLogs()[0].GetLogRecords()[0]
	got := traces.GetResourceSpans()[0].GetScopeSpans()[0].GetSpans()[0]
	wantID := map[int]string{8: spanID}[len(spanID)]

	require.Equal(check, wantID, string(record.GetSpanId()))
	require.Equal(check, wantID, string(got.GetSpanId()))
	require.Equal(check, wantID, string(got.GetParentSpanId()))
	require.Equal(check, wantID, string(got.GetLinks()[0].GetSpanId()))
}

func verifyClaims(check *rapid.T, text string, lists int) {
	require.NotRegexp(check, "forged|unknown-wire", text)
	require.Regexp(check, `(?s)"codex_exec".*"workload"`, text)
	require.Equal(check, lists, strings.Count(text, "service.version"))
	require.Equal(check, lists, strings.Count(text, "made-up error"))
}

func attributes(number protowire.Number, keys []string) []byte {
	wire := attribute(number, "error.message", "made-up error")
	wire = append(wire, attribute(number, "service.version", "1")...)

	for _, key := range keys {
		wire = append(wire, attribute(number, key, "forged")...)
	}

	return wire
}

func attribute(number protowire.Number, key, value string) []byte {
	return field(number, field(1, []byte(key)), field(2, field(1, []byte(value))))
}

func TestRejectBeforeParsing(t *testing.T) {
	t.Parallel()

	var nested []byte
	for range 5 {
		nested = field(5, field(1, nested))
	}

	fullRecord := field(2, bytes.Repeat(field(6, nil), 128))
	for name, payload := range map[string][]byte{
		"bytes":            make([]byte, 4<<20+1),
		"records":          exportWire(nil, bytes.Repeat(field(2, nil), 10_000)),
		"total attributes": exportWire(nil, bytes.Repeat(fullRecord, 782)),
		"local attributes": exportWire(nil, field(2, bytes.Repeat(field(6, nil), 129))),
		"key bytes":        exportWire(nil, field(2, attribute(6, strings.Repeat("k", 129), "v"))),
		"nesting":          exportWire(nil, field(2, field(5, nested))),
	} {
		// Invalid UTF-8 would fail decoding before the limit could be checked.
		wire := append(exportWire(nil, field(2, field(3, []byte{0xff}))), payload...)
		_, err := otlp.ParseLogs(wire, instance())
		require.ErrorIs(t, err, otlp.ErrLimit, "%s", name)
	}
}

func field(number protowire.Number, payload ...[]byte) []byte {
	tag := protowire.AppendTag(nil, number, protowire.BytesType)

	return protowire.AppendBytes(tag, bytes.Join(payload, nil))
}

func exportWire(resource []byte, records ...[]byte) []byte {
	return field(1, resource, field(2, records...))
}
