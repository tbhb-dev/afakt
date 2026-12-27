// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentrun_test

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
)

// text draws 1 to 50 characters, none of them from banned.
func text(banned string) *rapid.Generator[string] {
	allowed := func(r rune) bool { return !strings.ContainsRune(banned, r) }

	return rapid.StringOfN(rapid.Rune().Filter(allowed), 1, 50, -1)
}

// requests draws a request with every field within its limit, often at the limit.
func requests(longPrompt, longCheck string) *rapid.Generator[agentrun.Request] {
	check := rapid.OneOf(text("\x00\r\n"), rapid.Just(longCheck))

	return rapid.Custom(func(run *rapid.T) agentrun.Request {
		return agentrun.Request{
			Repo:    text("\x00").Draw(run, "repo"),
			Image:   text("").Draw(run, "image"),
			Profile: text("").Draw(run, "profile"),
			Model: rapid.OneOf(
				rapid.StringMatching(`[A-Za-z0-9][A-Za-z0-9._\[\]-]{0,127}`),
				rapid.Just(strings.Repeat("m", 128)),
			).Draw(run, "model"),
			Effort: rapid.SampledFrom(
				[]string{"", "low", "medium", "high", "xhigh", "max"},
			).Draw(run, "effort"),
			Prompt: rapid.OneOf(text("\x00"), rapid.Just(longPrompt)).Draw(run, "prompt"),
			Checks: rapid.OneOf(
				rapid.SliceOfN(check, 0, 16),
				rapid.SliceOfN(check, 16, 16),
			).Draw(run, "checks"),
			Timeout: rapid.OneOf(
				rapid.SampledFrom([]time.Duration{time.Minute, 24 * time.Hour}),
				rapid.Map(rapid.IntRange(60, 24*60*60), func(n int) time.Duration {
					return time.Duration(n) * time.Second
				}),
			).Draw(run, "timeout"),
		}
	})
}

// violations puts one field of a request just outside its limit.
func violations(longPrompt, longCheck string) []func(*agentrun.Request) {
	all := []func(*agentrun.Request){ //nolint:prealloc // A table.
		func(r *agentrun.Request) { r.Repo = "" },
		func(r *agentrun.Request) { r.Repo += "\x00" },
		func(r *agentrun.Request) { r.Image = "" },
		func(r *agentrun.Request) { r.Profile = "" },
		func(r *agentrun.Request) { r.Checks = slices.Repeat([]string{"true"}, 17) },
	}

	for _, model := range []string{"", "-m", ".m", "[m]", "a b", "a/b", "a\n", strings.Repeat("m", 129)} {
		all = append(all, func(r *agentrun.Request) { r.Model = model })
	}

	for _, effort := range []string{"Low", "minimal", "none", "max ", "-max"} {
		all = append(all, func(r *agentrun.Request) { r.Effort = effort })
	}

	for _, prompt := range []string{"", longPrompt + "p", "a\x00", "a\xff"} {
		all = append(all, func(r *agentrun.Request) { r.Prompt = prompt })
	}

	for _, timeout := range []time.Duration{
		-time.Hour, 0, time.Minute - time.Second, time.Minute + time.Millisecond, 24*time.Hour + time.Second,
	} {
		all = append(all, func(r *agentrun.Request) { r.Timeout = timeout })
	}

	// One bad check, last among good ones.
	for _, check := range []string{"", longCheck + "c", "a\nb", "true\n", "a\rb", "a\x00", "a\xff"} {
		all = append(all, func(r *agentrun.Request) {
			r.Checks = append(slices.Clip(r.Checks[:min(len(r.Checks), 15)]), check)
		})
	}

	return all
}

func TestValidate(t *testing.T) {
	t.Parallel()

	// The longest prompt and the longest check, the second one in two-byte characters.
	longPrompt, longCheck := strings.Repeat("p", 1<<20), strings.Repeat("é", 512)
	spoils := violations(longPrompt, longCheck)

	rapid.Check(t, func(run *rapid.T) {
		request := requests(longPrompt, longCheck).Draw(run, "request")

		err := agentrun.Validate(request)
		if err != nil {
			run.Fatalf("refused a request within the limits: %v", err)
		}

		for index, spoil := range spoils {
			spoiled := request
			spoil(&spoiled)

			err = agentrun.Validate(spoiled)
			if !errors.Is(err, agentrun.ErrInvalidRequest) {
				run.Fatalf("violation %d: got %v", index, err)
			}
		}
	})
}

// plainName says whether id names one folder right below another one.
func plainName(id string) bool {
	return id != "" && id != "." && id != ".." && len(id) <= 64 &&
		!strings.ContainsAny(id, "/\\\x00") && filepath.Base(id) == id
}

func TestCheckID(t *testing.T) {
	t.Parallel()

	for _, id := range []string{"ABCDEFGHIJKLMNOPQRSTUVWXYZ", "a", strings.Repeat("Z", 64)} {
		err := agentrun.CheckID(id)
		if err != nil {
			t.Errorf("CheckID(%q) = %v", id, err)
		}
	}

	refused := []string{
		"", ".", "..", "../a", "a/..", "/a", `a\b`, "a\x00", "a\n", strings.Repeat("a", 65),
	}
	for _, id := range refused {
		err := agentrun.CheckID(id)
		if !errors.Is(err, agentrun.ErrInvalidID) {
			t.Errorf("CheckID(%q) = %v, want ErrInvalidID", id, err)
		}
	}

	rapid.Check(t, func(run *rapid.T) {
		valid := rapid.StringMatching(`[A-Za-z0-9]{1,64}`).Draw(run, "valid")
		position := rapid.IntRange(0, len(valid)).Draw(run, "position")
		odd := rapid.SampledFrom(
			[]string{".", "..", "/", `\`, "\x00", "-", " ", "\n", "é"},
		).Draw(run, "odd")

		spoiled := valid[:position] + odd + valid[position:]

		id := rapid.OneOf(rapid.Just(valid), rapid.Just(spoiled), rapid.String()).Draw(run, "id")
		if agentrun.CheckID(id) == nil && !plainName(id) {
			run.Fatalf("CheckID accepts %q", id)
		}
	})
}

func TestParseCopy(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		size := rapid.SampledFrom([]int{40, 64}).Draw(run, "size")
		digests := rapid.StringOfN(rapid.RuneFrom([]rune("0123456789abcdef")), size, size, -1)
		base, source := digests.Draw(run, "base"), digests.Draw(run, "source")
		line := base + " Copy of commit " + source

		for _, whole := range []string{line, line + "\n"} {
			gotBase, gotSource, err := agentrun.ParseCopy(whole)
			if err != nil || gotBase != base || gotSource != source {
				run.Fatalf("ParseCopy(%q) = %q, %q, %v", whole, gotBase, gotSource, err)
			}
		}

		cut := rapid.IntRange(1, len(line)).Draw(run, "cut")
		position := rapid.IntRange(0, size-1).Draw(run, "position")
		other := strings.Repeat("a", 104-size) // The other length of a digest.

		for _, bad := range []string{
			line[:len(line)-cut], line[cut:], // Cut.
			line + "a", "a" + line, line + " ", " " + line, line + "\r\n", line + "\n\n", // Longer.
			line + "\n" + line,
			base + "a Copy of commit " + source + "a",
			base + " Copy of commit " + other, other + " Copy of commit " + source, // Mixed.
			base[:position] + "A" + base[position+1:] + " Copy of commit " + source,
			base + " Copy of commit " + source[:position] + "g" + source[position+1:],
			base + " Copy of " + source,
		} {
			gotBase, gotSource, err := agentrun.ParseCopy(bad)
			if !errors.Is(err, agentrun.ErrInvalidCopy) || gotBase != "" || gotSource != "" {
				run.Fatalf("ParseCopy(%q) = %q, %q, %v", bad, gotBase, gotSource, err)
			}
		}
	})
}

func FuzzParseCopy(f *testing.F) {
	f.Fuzz(func(t *testing.T, line string) {
		base, source, err := agentrun.ParseCopy(line)
		if err != nil {
			return
		}

		if len(base) != len(source) || (len(base) != 40 && len(base) != 64) ||
			strings.Trim(base+source, "0123456789abcdef") != "" ||
			strings.TrimSuffix(line, "\n") != base+" Copy of commit "+source {
			t.Errorf("ParseCopy(%q) = %q, %q", line, base, source)
		}
	})
}

// The files keep these names, and reading a file gives back what was written.
func TestJSON(t *testing.T) {
	t.Parallel()

	when, code := time.Date(2026, 12, 25, 14, 0, 0, 0, time.UTC), 0

	for _, test := range []struct {
		value any
		want  string
	}{
		{
			&agentrun.Launch{
				SchemaVersion: agentrun.SchemaVersion, ID: "ID", Repo: "/r", Image: "i", Profile: "p",
				Model: "m", Effort: "max", Checks: []string{"make test"}, TimeoutSeconds: 60,
				SourceCommit: "s", BaseCommit: "b", CreatedAt: when,
			},
			`{"schema_version":"v1","id":"ID","repo":"/r","image":"i","profile":"p","model":"m","effort":"max",` +
				`"checks":["make test"],"timeout_seconds":60,"source_commit":"s","base_commit":"b",` +
				`"created_at":"2026-12-25T14:00:00Z"}`,
		},
		{
			&agentrun.Result{
				SchemaVersion: agentrun.SchemaVersion, ID: "ID", Outcome: agentrun.Failed, Reason: "check-failed",
				ExitCode: &code, Summary: "done", SessionID: "s", Usage: json.RawMessage(`{"input_tokens":1}`),
				Checks: []agentrun.Check{{Command: "false", ExitCode: 1}}, Tree: "t", PatchVerified: true,
				FinishedAt: when,
			},
			`{"schema_version":"v1","id":"ID","outcome":"failed","reason":"check-failed","exit_code":0,` +
				`"summary":"done","session_id":"s","usage":{"input_tokens":1},` +
				`"checks":[{"command":"false","exit_code":1}],"tree":"t","patch_verified":true,` +
				`"finished_at":"2026-12-25T14:00:00Z"}`,
		},
		// A lost run has no exit status and no usage.
		{
			&agentrun.Result{ //nolint:exhaustruct_v5 // A lost run has none of the rest.
				SchemaVersion: agentrun.SchemaVersion, ID: "ID", Outcome: agentrun.Lost, FinishedAt: when,
			},
			`{"schema_version":"v1","id":"ID","outcome":"lost","reason":"","exit_code":null,"summary":"",` +
				`"session_id":"","checks":null,"tree":"","patch_verified":false,"finished_at":"2026-12-25T14:00:00Z"}`,
		},
	} {
		got, err := json.Marshal(test.value)
		if err != nil || string(got) != test.want {
			t.Errorf("got %s, %v\nwant %s", got, err, test.want)
		}

		read := reflect.New(reflect.TypeOf(test.value).Elem()).Interface()

		err = json.Unmarshal(got, read)
		if err != nil || !reflect.DeepEqual(read, test.value) {
			t.Errorf("read %+v, %v\nwant %+v", read, err, test.value)
		}
	}
}
