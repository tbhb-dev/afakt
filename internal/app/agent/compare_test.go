// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"testing/synctest"

	"pgregory.net/rapid"

	domain "go.tbhb.dev/afakt/internal/domain/agent"
)

// comparison is what a stored copy of a run says beside its complete streams. It has
// counts, hashes, and outcomes, and no byte of a stream.
type comparison struct {
	completeStdout, completeStderr digest
	storedStdout, storedStderr     digest
	complete, stored               observation
}

// compareStored reads both stored streams to their ends.
func compareStored(check rapid.TB, run synthetic, stdout, stderr io.Reader) comparison {
	check.Helper()

	var out, errOut bytes.Buffer

	stored := observe(check, run, io.TeeReader(stdout, &out), io.TeeReader(stderr, &errOut))

	return comparison{
		completeStdout: digestOf([]byte(run.stdout)), completeStderr: digestOf([]byte(run.stderr)),
		storedStdout: digestOf(out.Bytes()), storedStderr: digestOf(errOut.Bytes()),
		complete: observe(check, run, strings.NewReader(run.stdout), strings.NewReader(run.stderr)),
		stored:   stored,
	}
}

// cut says whether the stored copy lacks bytes of a stream, or has other ones. What the
// reader makes of the copy has no say in it.
func (c comparison) cut() bool {
	return c.storedStdout != c.completeStdout || c.storedStderr != c.completeStderr
}

func (c comparison) sameResult() bool { return reflect.DeepEqual(c.stored.Result, c.complete.Result) }

// pieces gives data in one write for each piece that ends at a cut.
func pieces(data string, cuts []int) io.Reader {
	ends := append(slices.Sorted(slices.Values(cuts)), len(data))
	parts := make([]io.Reader, 0, len(ends))
	start := 0

	for _, end := range ends {
		parts = append(parts, strings.NewReader(data[start:end]))
		start = end
	}

	return io.MultiReader(parts...)
}

func everyByte(data string) []int {
	cuts := make([]int, len(data))
	for i := range cuts {
		cuts[i] = i
	}

	return cuts
}

// Safety: a complete stream gives the same answer and outcome however it's split, also
// inside a character, a token of JSON, or at a newline.
func TestCompleteStreamPartitions(t *testing.T) {
	t.Parallel()

	runs := syntheticRuns()
	names := []string{
		"claude-answer",
		"codex-answer",
		"codex-failed",
		"codex-unfinished",
		"agy-success",
		"agy-error",
	}

	for _, name := range names {
		run := runs[name]
		got := compareStored(t, run,
			pieces(run.stdout, everyByte(run.stdout)), pieces(run.stderr, everyByte(run.stderr)))

		if got.cut() || !got.sameResult() {
			t.Errorf("%s byte by byte: %+v", name, got)
		}
	}

	rapid.Check(t, func(trial *rapid.T) {
		run := runs[rapid.SampledFrom(names).Draw(trial, "run")]
		cuts := rapid.SliceOfN(rapid.IntRange(0, len(run.stdout)), 1, 30).Draw(trial, "stdout")
		errCuts := rapid.SliceOfN(rapid.IntRange(0, len(run.stderr)), 0, 3).Draw(trial, "stderr")

		got := compareStored(trial, run, pieces(run.stdout, cuts), pieces(run.stderr, errCuts))
		if got.cut() || !got.sameResult() {
			trial.Fatalf("%+v", got)
		}
	})
}

// finalEvents is a stream as what comes before its final events, those events, and what
// comes after them.
type finalEvents struct {
	run    synthetic
	head   string
	finals []string
	tail   string
}

func finalEventRuns() []finalEvents {
	all := []finalEvents{
		{
			run:    plain(claude, "", "", 0),
			head:   "",
			finals: []string{"Verdict: approve ✓\n"},
			tail:   "",
		},
		{
			run:    plain(domain.Codex, "", "", 0),
			head:   codexDone("earlier") + codexStarted,
			finals: []string{codexAnswer("later ✓"), codexCompleted},
			tail:   `{"type":"thread.closed"}` + "\n",
		},
		{
			run:    plain(domain.Agy, "", "", 0),
			head:   agySteps(200),
			finals: []string{agyResultLine("SUCCESS", "later ✓")},
			tail:   agySteps(100),
		},
	}
	for i := range all {
		all[i].run.stdout = all[i].head + strings.Join(all[i].finals, "") + all[i].tail
		all[i].run.stderr = "diagnostic\n"
	}

	return all
}

// checkCuts draws a cut before, within, and after each final event of one stream.
func checkCuts(trial *rapid.T, events finalEvents) {
	run, start := events.run, len(events.head)

	for index, event := range events.finals {
		end := start + len(event)

		for where, bounds := range map[string][2]int{
			"before": {0, start}, "within": {start + 1, end - 1}, "after": {end, len(run.stdout)},
		} {
			offset := rapid.IntRange(bounds[0], bounds[1]).
				Draw(trial, fmt.Sprintf("%s %d %s", run.harness, index, where))
			got := compareStored(trial, run,
				strings.NewReader(run.stdout[:offset]), strings.NewReader(run.stderr))

			if got.storedStdout.Bytes != offset || got.completeStdout.Bytes != len(run.stdout) ||
				got.cut() != (offset < len(run.stdout)) {
				trial.Fatalf("%s cut at %d of %d: %+v", run.harness, offset, len(run.stdout), got)
			}
		}

		start = end
	}
}

// Safety: the comparison reports every stored copy that lacks a byte, whether the cut is
// before, within, or after a final event, and by the number of bytes.
func TestCutStream(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		for _, events := range finalEventRuns() {
			checkCuts(trial, events)
		}

		run := finalEventRuns()[1].run
		offset := rapid.IntRange(0, len(run.stderr)-1).Draw(trial, "stderr")

		got := compareStored(trial, run,
			strings.NewReader(run.stdout), strings.NewReader(run.stderr[:offset]))
		if !got.cut() || got.storedStderr.Bytes != offset {
			trial.Fatalf("standard error cut at %d: %+v", offset, got)
		}
	})
}

// Safety: a copy that the reader calls a success is still reported, at the proposed
// limits. So a successful reading says nothing about whether the copy is complete.
func TestCutStreamAtStoredLimit(t *testing.T) {
	t.Parallel()

	runs := syntheticRuns()

	for _, test := range []struct {
		name   string
		stored domain.Outcome
		same   bool
	}{
		{"codex-turn-past-stream-limit", domain.Succeeded, false}, // The earlier turn's answer.
		{"agy-result-past-stream-limit", domain.Succeeded, false}, // The complete run failed.
		{"codex-straddles-stream-limit", domain.Failed, false},
		{"agy-straddles-stream-limit", domain.Failed, false},
	} {
		run := runs[test.name]
		got := compareStored(t, run,
			strings.NewReader(run.stdout[:storedStream]), strings.NewReader(run.stderr))

		if !got.cut() || got.stored.Result.Outcome != test.stored || got.sameResult() != test.same {
			t.Errorf("%s: %+v", test.name, got)
		}
	}

	// Each stream is within its own limit, and both are over the limit of a start. The
	// result that the reader gives doesn't change, and the comparison still reports it.
	run := runs["codex-past-start-limit"]
	got := compareStored(t, run, strings.NewReader(run.stdout),
		strings.NewReader(run.stderr[:storedStart-len(run.stdout)]))

	if len(run.stdout) > storedStream || len(run.stderr) > storedStream ||
		!got.cut() || !got.sameResult() {
		t.Errorf("past the limit of a start: %+v", got)
	}
}

// Liveness: the comparison ends at the end of the streams, without a newline or the
// event that it expects, and without a worker.
func TestStreamEOF(t *testing.T) {
	t.Parallel()

	runs := syntheticRuns()
	codex := runs["codex-answer"]
	unterminated := strings.TrimSuffix(codex.stdout, "\n")

	for _, test := range []struct {
		name   string
		run    synthetic
		stored string
		want   domain.Outcome
		cut    bool
	}{
		{"last newline lost", codex, unterminated, domain.Failed, true},
		{"no completion", runs["codex-unfinished"], runs["codex-unfinished"].stdout, domain.Failed, false},
		{"no result", runs["agy-done-is-not-the-end"], `{"event":"step_update"`, domain.Failed, true},
		{"nothing", runs["agy-success"], "", domain.Failed, true},
		{"plain answer", runs["claude-answer"], "Done", domain.Succeeded, true},
	} {
		synctest.Test(t, func(t *testing.T) {
			// A comparison that waits for more than the end deadlocks the bubble.
			reader, writer := io.Pipe()

			go func() {
				_, _ = io.WriteString(writer, test.stored) // The comparison reads it all.
				_ = writer.Close()
			}()

			got := compareStored(t, test.run, reader, strings.NewReader(test.run.stderr))
			if got.stored.Result.Outcome != test.want || got.cut() != test.cut {
				t.Errorf("%s: %+v", test.name, got)
			}
		})
	}
}

// The names of a harness's two streams in an evidence folder.
const outStream, errStream = "stdout", "stderr"

// captureLimit is the most that a capture may keep of one stream.
const captureLimit = 64 << 20

// manifest says what an evidence folder's starts are, and how their capture ended.
type manifest struct {
	Limit  int                      `json:"limit"` // The most bytes of one stream that the capture keeps.
	Starts map[string]capturedStart `json:"starts"`
}

// capturedStart is one start of a workload, and what its capture saw.
type capturedStart struct {
	Harness  string         `json:"harness"`
	Version  string         `json:"version"`
	Image    string         `json:"image"`
	Platform string         `json:"platform"`
	Result   domain.Result  `json:"result"`   // How the workload ended.
	Complete bool           `json:"complete"` // The capture saw the end of both streams.
	Bytes    map[string]int `json:"bytes"`    // Of each complete stream.
}

var errEvidence = errors.New("incomplete evidence")

// check refuses a manifest that could pass an incomplete capture off as a full run.
func (m manifest) check() error {
	if m.Limit <= 0 || m.Limit > captureLimit || len(m.Starts) == 0 {
		return fmt.Errorf("%w: capture limit %d, %d starts", errEvidence, m.Limit, len(m.Starts))
	}

	for name, start := range m.Starts {
		within := func(stream string) bool {
			length, there := start.Bytes[stream]

			return there && length >= 0 && length < m.Limit
		}

		for field, holds := range map[string]bool{
			"harness":     slices.Contains([]string{claude, domain.Codex, domain.Agy}, start.Harness),
			"version":     start.Version != "",
			"image":       start.Image != "",
			"platform":    start.Platform != "",
			"exit code":   start.Result.ExitCode != nil,
			"capture end": start.Complete,
			outStream:     within(outStream),
			errStream:     within(errStream),
		} {
			if !holds {
				return fmt.Errorf("%w: %s: %s", errEvidence, name, field)
			}
		}
	}

	return nil
}

// evidenceFolder returns the synthetic evidence folder of testdata: its manifest, and
// each stream and part under its name.
func evidenceFolder(t *testing.T) fstest.MapFS {
	t.Helper()

	var streams map[string]string

	err := json.Unmarshal(readEvidence(t, os.DirFS("testdata"), "streams.json"), &streams)
	if err != nil {
		t.Fatal(err)
	}

	folder := fstest.MapFS{}

	for name, data := range streams {
		var file fstest.MapFile

		file.Data = []byte(data)
		folder[name] = &file
	}

	return folder
}

// storedParts joins the parts of one stream in the order of their names.
func storedParts(t *testing.T, folder fs.FS, start, stream string) []byte {
	t.Helper()

	names, err := fs.Glob(folder, start+"/stored/*."+stream)
	if err != nil {
		t.Fatal(err)
	}

	all := make([]byte, 0, len(names))

	for _, name := range names {
		all = append(all, readEvidence(t, folder, name)...)
	}

	return all
}

func readEvidence(t *testing.T, folder fs.FS, name string) []byte {
	t.Helper()

	data, err := fs.ReadFile(folder, name)
	if err != nil {
		t.Fatal(err)
	}

	return data
}

// The evidence folder in testdata has a synthetic start of each harness. Its manifest
// holds, its lengths are those of its files, and each stored copy gives the same result.
func TestStreamManifestEvidence(t *testing.T) {
	t.Parallel()

	folder := evidenceFolder(t)

	var said manifest

	err := json.Unmarshal(
		readEvidence(t, os.DirFS("testdata"), "manifest.json"),
		&said,
		json.RejectUnknownMembers(true),
	)
	if err == nil {
		err = said.check()
	}

	if err != nil {
		t.Fatal(err)
	}

	harnesses := make([]string, 0, len(said.Starts))

	for _, name := range slices.Sorted(maps.Keys(said.Starts)) {
		start := said.Starts[name]
		run := plain(start.Harness,
			string(readEvidence(t, folder, name+"/complete/"+outStream)),
			string(readEvidence(t, folder, name+"/complete/"+errStream)), *start.Result.ExitCode)
		got := compareStored(t, run,
			bytes.NewReader(storedParts(t, folder, name, outStream)),
			bytes.NewReader(storedParts(t, folder, name, errStream)))

		if len(run.stdout) != start.Bytes[outStream] || len(run.stderr) != start.Bytes[errStream] ||
			got.cut() || !got.sameResult() || got.stored.Result.Outcome != domain.Succeeded {
			t.Errorf("%s: %+v", name, got)
		}

		harnesses = append(harnesses, start.Harness)
	}

	if !slices.Equal(harnesses, []string{domain.Agy, claude, domain.Codex}) {
		t.Errorf("harnesses: %q", harnesses)
	}
}

// manifestBreaks returns each way to make a start's evidence incomplete, with over as a
// length at or past the capture's limit.
func manifestBreaks(stream string, over int) map[string]func(*capturedStart) {
	length := func(change func(map[string]int)) func(*capturedStart) {
		return func(s *capturedStart) {
			s.Bytes = maps.Clone(s.Bytes)
			change(s.Bytes)
		}
	}

	return map[string]func(*capturedStart){
		"no length":         length(func(b map[string]int) { delete(b, stream) }),
		"negative length":   length(func(b map[string]int) { b[stream] = -1 }),
		"length over limit": length(func(b map[string]int) { b[stream] = over }),
		"no version":        func(s *capturedStart) { s.Version = "" },
		"no image":          func(s *capturedStart) { s.Image = "" },
		"no platform":       func(s *capturedStart) { s.Platform = "" },
		"unknown harness":   func(s *capturedStart) { s.Harness = "gemini" },
		"no exit code":      func(s *capturedStart) { s.Result.ExitCode = nil },
		"no end of capture": func(s *capturedStart) { s.Complete = false },
	}
}

// Safety: evidence without a length, a version, or proof of its end, or with a stream at
// the capture's limit, doesn't count.
func TestStreamManifest(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		limit := rapid.IntRange(1, captureLimit).Draw(trial, "limit")
		code := rapid.IntRange(0, 2).Draw(trial, "code")
		lengths := map[string]int{
			outStream: rapid.IntRange(0, limit-1).Draw(trial, "out"),
			errStream: rapid.IntRange(0, limit-1).Draw(trial, "err"),
		}

		var ended domain.Result

		ended.ExitCode = &code
		start := capturedStart{
			Harness: rapid.SampledFrom([]string{claude, domain.Codex, domain.Agy}).
				Draw(trial, "harness"),
			Version:  "1",
			Image:    "sha256:a",
			Platform: "linux/amd64",
			Result:   ended,
			Complete: true,
			Bytes:    lengths,
		}
		said := manifest{Limit: limit, Starts: map[string]capturedStart{"a": start}}

		err := said.check()
		if err != nil {
			trial.Fatalf("a full capture: %v", err)
		}

		over := rapid.IntRange(limit, limit+1<<20).Draw(trial, "over")
		stream := rapid.SampledFrom([]string{outStream, errStream}).Draw(trial, "stream")
		breaks := manifestBreaks(stream, over)
		name := rapid.SampledFrom(slices.Sorted(maps.Keys(breaks))).Draw(trial, "break")
		broken := start
		breaks[name](&broken)

		for _, bad := range []manifest{
			{Limit: limit, Starts: map[string]capturedStart{"a": start, "b": broken}},
			{Limit: captureLimit + over, Starts: said.Starts},
			{Limit: 0, Starts: said.Starts},
			{Limit: limit, Starts: nil},
		} {
			err = bad.check()
			if !errors.Is(err, errEvidence) {
				trial.Fatalf("%s: %+v gave %v", name, bad, err)
			}
		}
	})
}
