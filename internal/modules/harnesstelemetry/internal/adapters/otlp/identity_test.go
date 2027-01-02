// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package otlp_test

import (
	"bytes"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/harnesstelemetry/internal/adapters/otlp"
)

func instance() otlp.Identity {
	start := time.Unix(10_000, 0)

	return otlp.Identity{
		WorkloadID: "workload", InstanceID: "instance", AgentID: "agent", LaunchID: "launch",
		Provider: "codex", Environment: "test",
		StartedAt: start, EndedAt: start.Add(time.Minute), ArrivedAt: start.Add(2 * time.Minute),
	}
}

func TestIdentity(t *testing.T) {
	t.Parallel()

	original := []byte("0123456789abcdef")
	log := bytes.Repeat(field(6, attribute("afakt.agent_launch.id", "forged")), 2)
	log = append(log, field(6, attribute("error.message", "made-up error"))...)
	log = append(log, field(9, original)...)
	log = append(log, field(100, []byte("unknown wire field"))...)
	res := field(1, field(1, attribute("service.name", "forged")))
	identity := instance()

	export, err := otlp.ParseLogs(exportWire(res, field(2, log)), identity)
	if err != nil {
		t.Fatal(err)
	}

	group := export.GetResourceLogs()[0]
	record := group.GetScopeLogs()[0].GetLogRecords()[0]

	want := []string{"made-up error", "workload", "instance", "agent", "launch", "codex"}
	if len(record.GetAttributes()) != len(want) || len(record.ProtoReflect().GetUnknown()) != 0 {
		t.Fatalf("wrong attributes or unknown fields: %v", record)
	}

	for i, attr := range record.GetAttributes() {
		if attr.GetValue().GetStringValue() != want[i] {
			t.Fatalf("attribute %s = %v, want %s", attr.GetKey(), attr.GetValue(), want[i])
		}
	}

	if group.GetResource().GetAttributes()[0].GetValue().GetStringValue() != "codex_exec" {
		t.Fatal("resource service name did not come from the provider")
	}

	checkSpan(t, identity, original, record.GetTraceId())
}

func checkSpan(t *testing.T, identity otlp.Identity, original, rewritten []byte) {
	t.Helper()

	span := append(field(1, original), field(13, field(1, original))...)

	traces, err := otlp.ParseTraces(exportWire(nil, field(2, span)), identity)
	if err != nil {
		t.Fatal(err)
	}

	got := traces.GetResourceSpans()[0].GetScopeSpans()[0].GetSpans()[0]

	if len(rewritten) != 16 || bytes.Equal(original, rewritten) ||
		!bytes.Equal(
			got.GetTraceId(),
			rewritten,
		) || !bytes.Equal(got.GetLinks()[0].GetTraceId(), rewritten) ||
		got.GetStartTimeUnixNano() != uint64(identity.ArrivedAt.UnixNano()) {
		t.Fatalf("wrong stamped span: %v", got)
	}
}

func attribute(key, value string) []byte {
	return append(field(1, []byte(key)), field(2, field(1, []byte(value)))...)
}
