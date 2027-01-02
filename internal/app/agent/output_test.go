// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"io"
	"strconv"
	"strings"
	"sync"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/agent"
	domain "go.tbhb.dev/afakt/internal/domain/agent"
)

// readOutput gives a new reader of harness both streams, standard output in pieces that
// end at the cuts, and returns its report. Each write has to take all its bytes.
func readOutput(check rapid.TB, harness, stdout, stderr string, cuts []int) agent.Report {
	check.Helper()

	reader := agent.NewOutputReader(harness)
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

	want := agent.Report{Stdout: "second ✓", Stderr: "e", Truncated: false, Unfinished: false}
	for _, cuts := range [][]int{nil, everyByte(two)} {
		if got := readOutput(t, domain.Codex, two, "e", cuts); got != want {
			t.Errorf("with %d cuts: %+v", len(cuts), got)
		}
	}

	rapid.Check(t, func(trial *rapid.T) {
		harness := rapid.SampledFrom([]string{claude, domain.Codex, domain.Agy}).
			Draw(trial, "harness")

		var events string

		switch harness {
		case domain.Codex:
			events, _ = drawEvents(trial)
		case domain.Agy:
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
		harness := rapid.SampledFrom([]string{domain.Codex, domain.Agy}).Draw(trial, "harness")
		valid := map[string]string{
			domain.Codex: codexDone("valid"), domain.Agy: agySuccessLine("valid"),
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
		{"records before a turn", domain.Codex, broken + codexDone("ok"), "ok", "", false},
		{"records before a result", domain.Agy, broken + agySuccessLine("ok"), "ok", "", false},
		{"a failed turn after a success", domain.Codex, codexDone("ok") + codexFailed("quota"), "", "quota\n", true},
		{"a last line without a newline", domain.Codex, strings.TrimSuffix(codexDone("ok"), "\n"), "ok", "", true},
		{
			"a result without a newline", domain.Agy,
			strings.TrimSuffix(agySuccessLine("ok"), "\n"), "", "", true,
		},
	} {
		want := agent.Report{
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

// Safety: readers that run at the same time keep their runs apart.
func TestReadersAreIndependent(t *testing.T) {
	t.Parallel()

	var group sync.WaitGroup

	for index := range 30 {
		harness := []string{claude, domain.Codex, domain.Agy}[index%3]
		answer := "answer " + strconv.Itoa(index)
		stdout := map[string]string{
			claude: answer, domain.Codex: codexDone(answer), domain.Agy: agySuccessLine(answer),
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
		name := []string{claude, domain.Codex, domain.Agy}[int(harness)%3]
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
