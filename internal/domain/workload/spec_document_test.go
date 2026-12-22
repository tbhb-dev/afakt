// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"runtime"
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
		{`{} {}`, "after top-level value"},
		{`{"type":"job","type":"app"}`, "duplicate"},
		{`{"containers":[` + strings.Repeat(`{"env":[`+strings.Repeat(`"",`, 127)+`""]},`, 32) + `{}]}`, "total item limit"},
		{strings.Repeat("[", 9), "nests too deeply"},
		{`{"` + strings.Repeat("n", 33) + `":0}`, "too long"},
		{`null`, "object"},
		{strings.Repeat(" ", workload.MaxSpecDocumentBytes+1), "byte limit"},
		{`{"containers":[` + strings.Repeat("{},", 128) + `{}]}`, "/containers: exceeds list limit"},
		{
			`{"containers":[{"env":[` + strings.Repeat("0,", 128) + `0],"args":[` + strings.Repeat("0,", 128) + `0]}]}`,
			"/containers/0/env: exceeds list limit\n/containers/0/args: exceeds list limit",
		},
	} {
		_, err := workload.DecodeSpecDocument([]byte(row.input))
		if err == nil || !strings.Contains(err.Error(), row.named) {
			t.Errorf("want refusal naming %q (length %d), got %v", row.named, len(row.input), err)
		}
	}
}

//nolint:paralleltest // It reads process-wide allocation counters.
func TestDecodeSpecDocumentAllocation(t *testing.T) {
	long := `"` + strings.Repeat("n", 32) + `":`
	list := `[` + strings.Repeat("0,", 128) + `0]`

	var members strings.Builder

	for i := 0; members.Len() < workload.MaxSpecDocumentBytes-32; i++ {
		fmt.Fprintf(&members, `"%d":0,`, i)
	}

	for name, input := range map[string]string{
		"empty objects":    fill(`{"containers":[`, "{},", `{}]}`),
		"long lists":       fill(`{`+long+`{`+long+`[`, list+",", `0]}}`),
		"distinct members": `{` + members.String() + `"z":0}`,
	} {
		var before, after runtime.MemStats

		data := []byte(input)

		runtime.ReadMemStats(&before)

		_, _ = workload.DecodeSpecDocument(data)

		runtime.ReadMemStats(&after)

		if used := after.TotalAlloc - before.TotalAlloc; used > 16<<20 {
			t.Errorf("%s: allocated %d bytes", name, used)
		}
	}
}

// fill repeats unit between head and tail, up to the size limit.
func fill(head, unit, tail string) string {
	count := (workload.MaxSpecDocumentBytes - len(head) - len(tail)) / len(unit)

	return head + strings.Repeat(unit, count) + tail
}

func FuzzDecodeSpecDocument(f *testing.F) {
	f.Add([]byte(`{"containers":[{"name":"main","startup_probe":{"tcp":1234}}]}`))
	f.Fuzz(func(_ *testing.T, input []byte) { _, _ = workload.DecodeSpecDocument(input) })
}
