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
		{`{"type":"agent","resources":{},"lease":{},"volumes":[],"init_containers":[]}`, "", true},
		{
			`{"type":"job","resources":{"vcpus":4,"memory":"8GiB","arch":"arm64"},"active_deadline":"1h",
		"init_containers":[{"name":"db","restart_policy":"always","startup_probe":{"tcp":5432},"resources":{}}],
		"volumes":[{"name":"data","scratch":{}},{"name":"src","workspace":{}},{"name":"in","run_files":{}},
		{"name":"h","home":{}},{"name":"mod","image":{"ref":"r","digest":"d"}}],
		"containers":[{"name":"main","env":[],"args":[],"working_dir":"/a..b",
		"mounts":[{"volume":"data","path":"~/data"}]}]}`,
			workload.RestartNever, false,
		},
		{`{"type":"app","containers":[{"name":"main"}]}`, workload.RestartAlways, false},
		{`{"type":"worker","containers":[{"name":"main"}]}`, workload.RestartAlways, false},
	} {
		resolved, err := workload.ResolveSpecDocument([]byte(row.input))
		if err != nil {
			t.Fatal(err)
		}

		spec := resolved.Document()
		if len(spec.Containers) != 1 || spec.Containers[0].Hold != row.hold ||
			spec.RestartPolicy != row.policy || spec.TerminationGrace != "10s" || spec.DefaultContainer != "main" {
			t.Fatalf("unexpected defaults: %+v", spec)
		}

		checkRoundTrip(t, resolved)
	}
}

func checkRoundTrip(t *testing.T, resolved workload.ResolvedSpec) {
	t.Helper()

	data, err := json.Marshal(resolved)
	if err != nil {
		t.Fatal(err)
	}

	again, err := workload.ResolveSpecDocument(data)
	if err != nil || again != resolved ||
		!reflect.DeepEqual(again.Document(), resolved.Document()) {
		t.Fatalf("round trip: %s, %v", data, err)
	}

	spec := resolved.Document()
	spec.Containers[0].Name = "changed"

	if resolved.Document().Containers[0].Name != "main" {
		t.Fatal("a caller changed the resolved specification")
	}
}

func TestResolveSpecDocumentProblems(t *testing.T) {
	t.Parallel()

	for _, row := range []struct{ input, fields string }{
		{`{}`, "/type /containers"},
		{
			`{"type":"job","init_containers":[{"name":"main","hold":true}],
		"containers":[{"name":"main"},{"name":"Bad","hold":true}],"default_container":"db"}`,
			"/init_containers/0/name /init_containers/0/hold /containers/1/name /containers/1/hold /default_container",
		},
		{
			`{"type":"app","volumes":[{"name":"data","scratch":{}},{"name":"data"}],"containers":[{"name":"a",
		"working_dir":"~","user":"nobody","restart_policy":"sometimes","ports":[65536],"readiness_probe":{},
		"mounts":[{"volume":"none","path":"rel"},{"volume":"data","path":"/a/../b"},
		{"volume":"data","path":"/c"},{"volume":"data","path":"/c/"}]}]}`,
			"/volumes/1/name /volumes/1 /containers/0/working_dir /containers/0/user /containers/0/restart_policy " +
				"/containers/0/ports/0 /containers/0/readiness_probe /containers/0/mounts/0/volume " +
				"/containers/0/mounts/0/path /containers/0/mounts/1/path /containers/0/mounts/3/path",
		},
		{
			`{"type":"worker","restart_policy":"x","termination_grace":"-1s","active_deadline":"9000h",
		"lease":{"ttl":"0s","idle_timeout":"soon"},"resources":{"vcpus":0,"memory":"2TiB","arch":"mips"},
		"containers":[{"name":"a","resources":{"vcpus":1025,"memory":"0B"},
		"startup_probe":{"exec":["true"],"tcp":1}},{"name":"b","startup_probe":{"exec":[]}}]}`,
			"/restart_policy /termination_grace /active_deadline /lease/ttl /lease/idle_timeout /resources/vcpus " +
				"/resources/memory /resources/arch /containers /containers/0/resources/vcpus " +
				"/containers/0/resources/memory /containers/0/startup_probe /containers/1/startup_probe/exec",
		},
		{`{"type":"empty","containers":[{"name":"a"},{"name":"b"}]}`, "/containers"},
		{
			`{"type":"job","resources":{"memory":"8GB"},"containers":[{"name":"a","working_dir":"/a\u0000b",
		"ports":[0],"startup_probe":{"tcp":0},"resources":{"memory":"` + strings.Repeat("9", 400) + `B"}}]}`,
			"/resources/memory /containers/0/working_dir /containers/0/ports/0 /containers/0/startup_probe/tcp " +
				"/containers/0/resources/memory",
		},
		{`{"type":"job","containers":[` + strings.Repeat("{},", 99) + `{}]}`, "more problems omitted"},
	} {
		_, err := workload.ResolveSpecDocument([]byte(row.input))
		if err == nil {
			t.Fatalf("accepted %s", row.input)
		}

		for field := range strings.SplitSeq(row.fields, " /") {
			field = "/" + strings.TrimPrefix(field, "/") + ": "
			if field == "/more problems omitted: " {
				field = "more problems omitted"
			}

			if !strings.Contains(err.Error(), field) {
				t.Errorf("missing %q in %v", field, err)
			}
		}
	}
}

// A specification at the item limit gains a container from its defaults.
func TestResolveSpecDocumentLimits(t *testing.T) {
	t.Parallel()

	containers := make([]string, 32)
	for i := range containers {
		containers[i] = fmt.Sprintf(`{"name":"c%d","env":[%s""]}`, i, strings.Repeat(`"",`, 126))
	}

	input := []byte(`{"type":"empty","init_containers":[` + strings.Join(containers, ",") + `]}`)

	_, err := workload.DecodeSpecDocument(input)
	if err != nil {
		t.Fatal(err)
	}

	_, err = workload.ResolveSpecDocument(input)
	if err == nil || !strings.Contains(err.Error(), "resolved specification: ") ||
		!strings.Contains(err.Error(), "total item limit") {
		t.Fatalf("want a refusal of the resolved form, got %v", err)
	}
}

// A document that doesn't decode isn't checked for meaning.
func TestResolveSpecDocumentUndecodable(t *testing.T) {
	t.Parallel()

	resolved, err := workload.ResolveSpecDocument([]byte(`{"surprise":true}`))
	if err == nil || !strings.HasPrefix(err.Error(), "decode specification: ") ||
		strings.Contains(err.Error(), "/type") || resolved != (workload.ResolvedSpec{}) {
		t.Fatalf("got %v", err)
	}
}

func TestContainerSpecIsSidecar(t *testing.T) {
	t.Parallel()

	for policy, want := range map[workload.RestartPolicy]bool{
		"": false, workload.RestartNever: false, workload.RestartOnFailure: false, workload.RestartAlways: true,
	} {
		var container workload.ContainerSpec

		container.RestartPolicy = policy

		if got := container.IsSidecar(); got != want {
			t.Errorf("restart policy %q: sidecar %v, want %v", policy, got, want)
		}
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
