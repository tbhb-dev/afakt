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
	for _, tc := range []struct {
		kind   string
		policy workload.RestartPolicy
		hold   bool
	}{
		{"empty", "", true},
		{"agent", "", true},
		{"job", workload.RestartNever, false},
		{"app", workload.RestartAlways, false},
		{"worker", workload.RestartAlways, false},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			spec := workload.SpecDocument{Type: tc.kind}
			if !tc.hold {
				spec.Containers = []workload.ContainerSpec{{Name: "main", Image: "example"}}
			}
			resolved := spec.Resolve()
			if len(resolved.Containers) != 1 || resolved.Containers[0].Hold != tc.hold ||
				resolved.RestartPolicy != tc.policy || resolved.TerminationGrace != "10s" ||
				resolved.DefaultContainer != "main" {
				t.Fatalf("unexpected defaults: %+v", resolved)
			}
			if !reflect.DeepEqual(resolved, resolved.Resolve()) {
				t.Fatal("resolution is not idempotent")
			}
			data, err := json.Marshal(resolved)
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := workload.DecodeSpecDocument(data)
			if err != nil || !reflect.DeepEqual(resolved, decoded) {
				t.Fatalf("round trip: %+v, %v", decoded, err)
			}
		})
	}
}

func TestDecodeSpecDocument(t *testing.T) {
	for _, input := range []string{
		`{"type":"empty","security":{}}`,
		`{"type":"empty","addons":[]}`,
		`{"type":"empty","profile":"example"}`,
		`{"type":"empty","template":{}}`,
		`{"type":"empty","workspace":{"repository":"owner/name"}}`,
		`{"containers":[{"name":"main","security":{}}]}`,
		`{"volumes":[{"scratch":{"unknown":true}}]}`,
		`{} {}`,
		`null`,
		strings.Repeat(" ", workload.MaxSpecDocumentBytes+1),
		`{"containers":[` + strings.Repeat("{},", 128) + `{}]}`,
	} {
		if _, err := workload.DecodeSpecDocument([]byte(input)); err == nil {
			t.Errorf("accepted invalid specification (length %d)", len(input))
		}
	}
}

func FuzzDecodeSpecDocument(f *testing.F) {
	f.Add([]byte(`{"type":"empty"}`))
	f.Add([]byte(`{"containers":[{"name":"main","startup_probe":{"tcp":1234}}]}`))
	f.Fuzz(func(t *testing.T, input []byte) {
		_, _ = workload.DecodeSpecDocument(input)
	})
}
