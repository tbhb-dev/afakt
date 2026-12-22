// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/domain/workload"
)

func TestResolveSpecDocument(t *testing.T) {
	t.Parallel()

	for _, row := range []struct {
		input  string
		policy workload.RestartPolicy
		hold   bool
	}{
		{`{"type":"empty"}`, "", true},
		{`{"type":"agent","volumes":[],"init_containers":[]}`, "", true},
		{
			`{"type":"job","init_containers":[{"name":"db","restart_policy":"always","startup_probe":{"tcp":5432}}],
		"volumes":[{"name":"data","scratch":{}}],
		"containers":[{"name":"main","env":[],"args":[],"mounts":[{"volume":"data","path":"~/data"}]}]}`,
			workload.RestartNever, false,
		},
		{`{"type":"app","containers":[{"name":"main"}]}`, workload.RestartAlways, false},
		{`{"type":"worker","containers":[{"name":"main"}]}`, workload.RestartAlways, false},
	} {
		spec, err := workload.DecodeSpecDocument([]byte(row.input))
		if err != nil {
			t.Fatal(err)
		}

		resolved := spec.Resolve()

		if len(resolved.Containers) != 1 || resolved.Containers[0].Hold != row.hold ||
			resolved.RestartPolicy != row.policy || resolved.TerminationGrace != "10s" || resolved.DefaultContainer != "main" {
			t.Fatalf("unexpected defaults: %+v", resolved)
		}

		checkRoundTrip(t, resolved)
	}
}

func checkRoundTrip(t *testing.T, resolved workload.SpecDocument) {
	t.Helper()

	data, err := json.Marshal(resolved)
	if err != nil {
		t.Fatal(err)
	}

	decoded, err := workload.DecodeSpecDocument(data)
	if err != nil || !reflect.DeepEqual(resolved, decoded) ||
		!reflect.DeepEqual(resolved, resolved.Resolve()) {
		t.Fatalf("round trip or resolution: %+v, %v", decoded, err)
	}
}

func TestDecodeSpecDocument(t *testing.T) {
	t.Parallel()

	for _, row := range []struct{ input, named string }{
		{`{"security":{}}`, "security"},
		{`{"addons":[]}`, "addons"},
		{`{"profile":"example"}`, "profile"},
		{`{"template":{}}`, "template"},
		{`{"workspace":{"repository":"owner/name"}}`, "workspace"},
		{`{"containers":[{"security":{}}]}`, "security"},
		{`{"volumes":[{"scratch":{"surprise":true}}]}`, "surprise"},
		{`{} {}`, ""},
		{`null`, "object"},
		{strings.Repeat(" ", workload.MaxSpecDocumentBytes+1), "byte limit"},
		{`{"containers":[` + strings.Repeat("{},", 128) + `{}]}`, "containers"},
	} {
		_, err := workload.DecodeSpecDocument([]byte(row.input))
		if err == nil || !strings.Contains(err.Error(), row.named) {
			t.Errorf("want refusal naming %q (length %d), got %v", row.named, len(row.input), err)
		}
	}
}

func FuzzDecodeSpecDocument(f *testing.F) {
	f.Add([]byte(`{"containers":[{"name":"main","startup_probe":{"tcp":1234}}]}`))
	f.Fuzz(func(_ *testing.T, input []byte) { _, _ = workload.DecodeSpecDocument(input) })
}
