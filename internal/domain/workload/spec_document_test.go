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

		err = resolved.Validate()
		if err != nil || len(resolved.Containers) != 1 || resolved.Containers[0].Hold != row.hold ||
			resolved.RestartPolicy != row.policy || resolved.TerminationGrace != "10s" || resolved.DefaultContainer != "main" {
			t.Fatalf("unexpected defaults: %+v, %v", resolved, err)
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

	for _, input := range []string{
		`{"security":{}}`, `{"addons":[]}`, `{"profile":"example"}`, `{"template":{}}`,
		`{"workspace":{"repository":"owner/name"}}`, `{"containers":[{"security":{}}]}`,
		`{"volumes":[{"scratch":{"unknown":true}}]}`, `{} {}`, `null`,
		strings.Repeat(" ", workload.MaxSpecDocumentBytes+1),
		`{"containers":[` + strings.Repeat("{},", 128) + `{}]}`,
	} {
		_, err := workload.DecodeSpecDocument([]byte(input))
		if err == nil {
			t.Errorf("accepted invalid specification (length %d)", len(input))
		}
	}
}

func FuzzDecodeSpecDocument(f *testing.F) {
	f.Add([]byte(`{"containers":[{"name":"main","startup_probe":{"tcp":1234}}]}`))
	f.Fuzz(func(_ *testing.T, input []byte) { _, _ = workload.DecodeSpecDocument(input) })
}

func TestValidateSpecDocument(t *testing.T) {
	t.Parallel()

	for _, row := range []struct{ input, fields string }{
		{`{"type":"job","init_containers":[{"name":"main"}],"containers":[{"name":"main"},{"name":"Bad"}],
		"volumes":[{"name":"img","image":{}}],
		"default_container":"missing"}`, "volumes[0].image.ref init_containers[0].name containers[1].name default_container"},
		{
			`{"type":"app","volumes":[{"name":"data","scratch":{}}],"containers":[{"name":"main","mounts":[
		{"volume":"missing","path":"relative"},{"volume":"data","path":"/a/../b"},{"volume":"data","path":"/b"}]}]}`,
			"mounts[0].volume mounts[0].path mounts[1].path mounts[2].path",
		},
		{
			`{"type":"worker","resources":{"vcpus":0,"memory":"2TiB"},"lease":{"ttl":"0s"},"active_deadline":"9000h",
		"containers":[{"name":"main","hold":true,"startup_probe":{"exec":["true"],"tcp":0}},{"name":"extra"}]}`,
			"resources.vcpus resources.memory lease.ttl active_deadline containers containers[0].hold startup_probe.tcp",
		},
	} {
		spec, err := workload.DecodeSpecDocument([]byte(row.input))
		if err != nil {
			t.Fatal(err)
		}

		err = spec.Resolve().Validate()
		if err == nil {
			t.Fatalf("validate %s: %v", row.input, err)
		}

		for field := range strings.FieldsSeq(row.fields) {
			if !strings.Contains(err.Error(), field+":") {
				t.Errorf("missing %s in %v", field, err)
			}
		}
	}
}
