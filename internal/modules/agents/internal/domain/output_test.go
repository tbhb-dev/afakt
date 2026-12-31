// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/domain"
)

// readOutput gives a new reader of harness both streams, standard output in pieces that
// end at the cuts, and returns its report. Each write has to take all its bytes.
func readOutput(check rapid.TB, harness, stdout, stderr string, cuts []int) domain.Report {
	check.Helper()

	reader := domain.NewOutputReader(harness)
	_, errOut := io.Copy(reader.Stderr(), strings.NewReader(stderr))
	written, err := io.Copy(reader.Stdout(), pieces(stdout, cuts))

	if err != nil || errOut != nil || written != int64(len(stdout)) {
		check.Fatalf("took %d of %d bytes: %v, %v", written, len(stdout), err, errOut)
	}

	return reader.Report()
}

// Safety: however the output is split into writes, also with a record across several
// writes and several records in one, the reader reports the same turn.
func TestReaderChunks(t *testing.T) {
	t.Parallel()

	two := codexDone("first ✓") + codexDone("second ✓")

	want := domain.Report{Stdout: "second ✓", Stderr: "e", Truncated: false, Unfinished: false}
	for _, cuts := range [][]int{nil, everyByte(two)} {
		if got := readOutput(t, agents.Codex, two, "e", cuts); got != want {
			t.Errorf("with %d cuts: %+v", len(cuts), got)
		}
	}

	rapid.Check(t, func(trial *rapid.T) {
		harness := rapid.SampledFrom([]string{claude, agents.Codex, agents.Agy}).
			Draw(trial, "harness")

		var events string

		switch harness {
		case agents.Codex:
			events, _ = drawEvents(trial)
		case agents.Agy:
			events, _ = drawAgyEvents(trial)
		default:
			events = rapid.String().Draw(trial, "answer")
		}

		cuts := rapid.SliceOfN(rapid.IntRange(0, len(events)), 0, 20).Draw(trial, "cuts")
		whole := readOutput(trial, harness, events, "diagnostic", nil)

		if got := readOutput(trial, harness, events, "diagnostic", cuts); got != whole {
			trial.Fatalf(
				"%s split at %v: %.80q, and whole: %.80q",
				harness,
				cuts,
				got.Stdout,
				whole.Stdout,
			)
		}
	})
}

// Liveness: the reader takes every byte, also of a line over its limit, and a turn after
// that line is in the report as soon as its last write returns.
func TestReaderDrain(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(trial *rapid.T) {
		harness := rapid.SampledFrom([]string{agents.Codex, agents.Agy}).Draw(trial, "harness")
		valid := map[string]string{
			agents.Codex: codexDone("valid"), agents.Agy: agySuccessLine("valid"),
		}[harness]
		long := strings.Repeat(
			"x",
			rapid.IntRange(longestLine+1, 3*longestLine).Draw(trial, "long"),
		)
		stream := long + "\n" + valid
		cuts := rapid.SliceOfN(rapid.IntRange(0, len(stream)), 0, 10).Draw(trial, "cuts")

		got := readOutput(trial, harness, stream, "", cuts)
		if got.Stdout != "valid" || got.Unfinished {
			trial.Fatalf("after a long line: %+v", got)
		}

		if got = readOutput(trial, harness, long, "", []int{len(long) / 2}); !got.Unfinished {
			trial.Fatalf("a long line alone: %+v", got)
		}
	})
}

// What counts as the last turn, among records that the reader can't use.
func TestReaderTurns(t *testing.T) {
	t.Parallel()

	broken := "not JSON\n{\"type\":\n" + strings.Repeat("x", longestLine+1) + "\n"

	for _, test := range []struct {
		name, harness, stdout string
		answer, failure       string
		unfinished            bool
	}{
		{"records before a turn", agents.Codex, broken + codexDone("ok"), "ok", "", false},
		{"records before a result", agents.Agy, broken + agySuccessLine("ok"), "ok", "", false},
		{"a failed turn after a success", agents.Codex, codexDone("ok") + codexFailed("quota"), "", "quota\n", true},
		{"a last line without a newline", agents.Codex, strings.TrimSuffix(codexDone("ok"), "\n"), "ok", "", true},
		{
			"a result without a newline", agents.Agy,
			strings.TrimSuffix(agySuccessLine("ok"), "\n"), "", "", true,
		},
		{
			"other records after a turn", agents.Codex,
			codexDone("ok") + `{"type":"item.completed","item":{"type":"reasoning","text":"hm"}}` + "\n" +
				`{"type":"error","message":"retrying"}` + "\n",
			"ok", "", false,
		},
		{
			"another event after a result", agents.Agy,
			agySuccessLine("ok") + `{"event":"init"}` + "\n", "ok", "", false,
		},
		{
			"a failed result", agents.Agy,
			`{"event":"result","result":{"status":"ERROR","response":"part","error":"quota"}}` + "\n",
			"part", "quota\n", true,
		},
	} {
		want := domain.Report{
			Stdout:     test.answer,
			Stderr:     test.failure,
			Truncated:  false,
			Unfinished: test.unfinished,
		}
		if got := readOutput(t, test.harness, test.stdout, "", nil); got != want {
			t.Errorf("%s: %+v, want %+v", test.name, got, want)
		}
	}
}

// An answer over the limit is cut at it, and the report says so.
func TestReaderTruncates(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("a", outLimit+1)

	for harness, stdout := range map[string]string{claude: long, agents.Codex: codexDone(long)} {
		got := readOutput(t, harness, stdout, "", nil)
		if got.Stdout != long[:outLimit] || !got.Truncated {
			t.Errorf("%s: %d bytes, truncated %t", harness, len(got.Stdout), got.Truncated)
		}
	}
}

// The rest of a line over the limit goes too when it comes in a later write.
func TestReaderSkipsRestOfLine(t *testing.T) {
	t.Parallel()

	stream := strings.Repeat("x", longestLine+1) + "\n" + codexDone("ok")

	got := readOutput(t, agents.Codex, stream, "", []int{longestLine + 1})
	if got.Stdout != "ok" || got.Unfinished {
		t.Errorf("%+v", got)
	}
}

// Safety: readers that run at the same time keep their runs apart.
func TestReadersAreIndependent(t *testing.T) {
	t.Parallel()

	var group sync.WaitGroup

	for index := range 30 {
		harness := []string{claude, agents.Codex, agents.Agy}[index%3]
		answer := "answer " + strconv.Itoa(index)
		stdout := map[string]string{
			claude: answer, agents.Codex: codexDone(answer), agents.Agy: agySuccessLine(answer),
		}[harness]

		group.Go(func() {
			got := readOutput(t, harness, stdout, answer, everyByte(stdout))
			if got.Stdout != answer || got.Stderr != answer {
				t.Errorf("%s: %+v", harness, got)
			}
		})
	}

	group.Wait()
}

// The readers of harness output take any bytes: each write succeeds, the report stays
// within its limits, and a split doesn't change it.
func FuzzOutputReader(f *testing.F) {
	f.Fuzz(func(t *testing.T, harness byte, stdout, stderr string, cut uint) {
		name := []string{claude, agents.Codex, agents.Agy}[int(harness)%3]
		whole := readOutput(t, name, stdout, stderr, nil)

		at := int(cut % uint(len(stdout)+1))
		if got := readOutput(t, name, stdout, stderr, []int{at}); got != whole {
			t.Errorf("%s split at %d: %+v, and whole: %+v", name, at, got, whole)
		}

		if len(whole.Stdout) > outLimit || len(whole.Stderr) > errLimit {
			t.Errorf("%s: %d and %d bytes", name, len(whole.Stdout), len(whole.Stderr))
		}
	})
}

const (
	claude      = "claude"
	longestLine = 2 << 20
	outLimit    = 256 << 10
	errLimit    = 16 << 10
)

// pieces reads data in parts that end at the cuts.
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

const (
	codexStarted   = `{"type":"turn.started"}` + "\n"
	codexCompleted = `{"type":"turn.completed","usage":{}}` + "\n"
)

func codexAnswer(text string) string {
	return `{"type":"item.completed","item":{"type":"agent_message","text":"` + text + `"}}` + "\n"
}

func codexDone(answer string) string { return codexStarted + codexAnswer(answer) + codexCompleted }

func codexFailed(message string) string {
	return codexStarted + `{"type":"turn.failed","error":{"message":"` + message + `"}}` + "\n"
}

func agySuccessLine(response string) string {
	return `{"event":"result","result":{"status":"SUCCESS","response":"` + response + `"}}` + "\n"
}
