// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agent_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/app/agent"
	domain "go.tbhb.dev/afakt/internal/domain/agent"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// The LLM profiles of the launches of Codex and agy.
const codexProfile, agyProfile = "codex:primary", "agy:primary"

// The limits that the plan gives the stored output, and the reader's limit of a line.
// The streams below come from these numbers and the harnesses' event formats alone, and
// from no code that reads them.
const (
	storedStream = 8 << 20  // Bytes that the stored copy of one stream keeps.
	storedStart  = 12 << 20 // Bytes of all streams of one start.
	longestLine  = 2 << 20
	agyPrompt    = 184 << 10
)

// synthetic is one made-up run of a harness.
type synthetic struct {
	harness, prompt, model, effort string
	commands                       []domain.AllowedCommand
	stdout, stderr                 string
	code                           int
	err                            error // What the worker says about the run.
}

// plain is a run of a harness without settings, whose launch has the prompt "go".
func plain(harness, stdout, stderr string, code int) synthetic {
	return synthetic{
		harness: harness, prompt: "go", model: "", effort: "", commands: nil,
		stdout: stdout, stderr: stderr, code: code, err: nil,
	}
}

func (s synthetic) launch() domain.Launch {
	request := launch(s.prompt)
	request.Harness, request.Model, request.Effort = s.harness, s.model, s.effort
	request.LLMProfile = map[string]string{
		claude: profile, domain.Codex: codexProfile, domain.Agy: agyProfile,
	}[s.harness]
	request.HarnessSettings.AllowedCommands = s.commands

	return request
}

func codexAnswer(text string) string {
	return `{"type":"item.completed","item":{"type":"agent_message","text":"` + text + `"}}` + "\n"
}

const (
	codexStarted   = `{"type":"turn.started"}` + "\n"
	codexCompleted = `{"type":"turn.completed","usage":{}}` + "\n"
	codexOther     = `{"type":"item.started","item":{}}` + "\n"
)

func codexDone(answer string) string { return codexStarted + codexAnswer(answer) + codexCompleted }

func codexFailed(message string) string {
	return codexStarted + `{"type":"turn.failed","error":{"message":"` + message + `"}}` + "\n"
}

func agySuccessLine(response string) string {
	return `{"event":"result","result":{"status":"SUCCESS","response":"` + response + `"}}` + "\n"
}

// filler returns exactly total bytes of whole events that say nothing about a turn, each
// at most 1 MiB long.
func filler(total int, before, after string) string {
	var events strings.Builder

	overhead := len(before) + len(after) + 1

	for total > 0 {
		size := min(total, 1<<20)
		if rest := total - size; rest > 0 && rest < overhead {
			size -= overhead
		}

		events.WriteString(before + strings.Repeat("x", size-overhead) + after + "\n")
		total -= size
	}

	return events.String()
}

func codexCommands(total int) string {
	return filler(total,
		`{"type":"item.completed","item":{"type":"command_execution","aggregated_output":"`, `"}}`)
}

func agySteps(total int) string {
	return filler(total, `{"event":"step_update","status":"DONE","text":"`, `"}`)
}

// sized returns the line that build makes, without its newline, at exactly size bytes.
func sized(size int, build func(string) string) string {
	return build(strings.Repeat("a", size-len(build(""))+1))
}

func claudeRuns() map[string]synthetic {
	answer := func(text, stderr string, code int) synthetic {
		return plain(claude, text, stderr, code)
	}
	settings := answer("Done.\n", "", 0)
	settings.model, settings.effort = "opus[1m]", "max"
	settings.commands = []domain.AllowedCommand{
		{Command: "git diff", RefusedOptions: []string{"--output"}},
	}

	return map[string]synthetic{
		"claude-answer":            answer("Done – ünïcödé ✓\n", "", 0),
		"claude-settings":          settings,
		"claude-blank":             answer(" \n", "", 0),
		"claude-failed":            answer("part", "boom\n", 1),
		"claude-answer-at-limit":   answer(strings.Repeat("a", outLimit), "", 0),
		"claude-answer-over-limit": answer(strings.Repeat("a", outLimit+1), "", 0),
		"claude-stderr-at-limit":   answer("ok", strings.Repeat("e", errLimit), 0),
		"claude-stderr-over-limit": answer("ok", strings.Repeat("e", errLimit+1), 0),
	}
}

func codexRuns() map[string]synthetic {
	events := func(stdout, stderr string, code int) synthetic {
		return plain(domain.Codex, stdout, stderr, code)
	}
	settings := events(codexDone("Done."), "", 0)
	settings.model, settings.effort = "gpt-5.4", "medium"
	settings.commands = []domain.AllowedCommand{}

	return map[string]synthetic{
		"codex-answer": events(
			codexDone("earlier")+codexDone("Done – ünïcödé ✓"),
			"",
			0,
		),
		"codex-settings": settings,
		"codex-blank":    events(codexDone(" "), "", 0),
		"codex-failed": events(
			codexDone("earlier")+codexFailed("no quota"),
			"trace\n",
			1,
		),
		"codex-unfinished": events(codexStarted+codexAnswer("part"), "", 0),
	}
}

// codexLimitRuns has the runs at the limits of the reader and of a stored copy.
func codexLimitRuns() map[string]synthetic {
	events := func(stdout, stderr string) synthetic {
		return plain(domain.Codex, stdout, stderr, 0)
	}
	long := sized(longestLine, codexAnswer)
	longer := sized(longestLine+1, codexAnswer)
	earlier := codexDone("earlier")
	// The new turn starts 20 bytes before the bound, so its answer straddles it.
	before := earlier + codexCommands(storedStream-len(earlier)-len(codexStarted)-20)

	return map[string]synthetic{
		"codex-answer-at-limit":   events(codexDone(strings.Repeat("a", outLimit)), ""),
		"codex-answer-over-limit": events(codexDone(strings.Repeat("a", outLimit+1)), ""),
		"codex-line-at-limit": events(
			codexStarted+codexAnswer("early")+long+codexCompleted,
			"",
		),
		"codex-line-over-limit": events(
			codexStarted+codexAnswer("early")+longer+codexCompleted,
			"",
		),
		"codex-stderr-at-limit":        events(codexDone("ok"), strings.Repeat("e", errLimit)),
		"codex-stderr-over-limit":      events(codexDone("ok"), strings.Repeat("e", errLimit+1)),
		"codex-straddles-stream-limit": events(before+codexDone("later"), ""),
		"codex-turn-past-stream-limit": events(
			earlier+codexCommands(storedStream-len(earlier))+codexDone("later"), "",
		),
		"codex-past-start-limit": events(
			codexCommands(storedStream-1<<20)+codexDone("Done."),
			strings.Repeat("e", storedStart-storedStream+2<<20),
		),
		"codex-many-parts": events(strings.Repeat(codexOther, 2000)+codexDone("Done."), ""),
	}
}

func agyRuns() map[string]synthetic {
	events := func(stdout, stderr string, code int) synthetic {
		return plain(domain.Agy, stdout, stderr, code)
	}
	success := agySuccessLine(`Done – ünïcödé ✓\n`)
	failure := `{"event":"result","result":{"status":"ERROR","response":"","error":"no quota"}}` + "\n"
	settings := events(success, "", 0)
	settings.model, settings.effort = "gemini-4-neon-high", "xhigh"
	long := events(success, "", 0)
	long.prompt = strings.Repeat("a", agyPrompt)

	return map[string]synthetic{
		"agy-success":                events(agySteps(100)+success, "", 0),
		"agy-settings":               settings,
		"agy-long-prompt":            long,
		"agy-error":                  events(failure, "warning\n", 1),
		"agy-error-after-success":    events(success+failure, "", 0),
		"agy-blank":                  events(agySuccessLine(" "), "", 0),
		"agy-done-is-not-the-end":    events(agySteps(100), "", 0),
		"agy-straddles-stream-limit": events(agySteps(storedStream-20)+success, "", 0),
		"agy-result-past-stream-limit": events(
			success+agySteps(storedStream-len(success))+failure, "", 0,
		),
	}
}

// workerRuns has runs that the worker couldn't start, follow, or remove.
func workerRuns() map[string]synthetic {
	with := func(harness, stdout string, code int, err error) synthetic {
		run := plain(harness, stdout, "", code)
		run.err = err

		return run
	}

	return map[string]synthetic{
		"codex-not-removed":   with(domain.Codex, codexDone("Done."), 0, workload.ErrFilesLeft),
		"agy-not-started":     with(domain.Agy, "", -1, workload.ErrNotStarted),
		"claude-exit-unknown": with(claude, "part", -1, io.ErrUnexpectedEOF),
	}
}

func syntheticRuns() map[string]synthetic {
	all := claudeRuns()
	maps.Copy(all, codexRuns())
	maps.Copy(all, codexLimitRuns())
	maps.Copy(all, agyRuns())
	maps.Copy(all, workerRuns())

	return all
}

// digest names some bytes without keeping them.
type digest struct {
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

func digestOf(data []byte) digest {
	sum := sha256.Sum256(data)

	return digest{Bytes: len(data), SHA256: hex.EncodeToString(sum[:])}
}

// observation is what the runner does with one run: what it starts, and what it reports.
// The result has the digests of its streams in their place.
type observation struct {
	Argv   []string      `json:"argv"`
	Input  digest        `json:"input"`
	Result domain.Result `json:"result"`
}

func (d digest) String() string { return fmt.Sprintf("%d bytes, sha256 %s", d.Bytes, d.SHA256) }

// observe replays these streams as the run's main process.
func observe(check rapid.TB, run synthetic, stdout, stderr io.Reader) observation {
	check.Helper()

	var got observation

	result := agent.Runner{Slot: openSlot{}, View: gone, Run: func(
		_ context.Context, _ workload.LocalOptions, _ *workload.BundleInfo, _ io.ReadSeeker,
		argv []string, stdin io.Reader, out, errOut io.Writer,
	) (string, int, error) {
		input, inputErr := io.ReadAll(stdin)
		_, outErr := io.Copy(out, stdout)
		_, errErr := io.Copy(errOut, stderr)

		if inputErr != nil || outErr != nil || errErr != nil {
			check.Fatalf("replay: %v, %v, %v", inputErr, outErr, errErr)
		}

		got.Argv, got.Input = argv, digestOf(input)

		return "id", run.code, run.err
	}}.Launch(context.Background(), run.launch())

	got.Result = result
	got.Result.Stdout = digestOf([]byte(result.Stdout)).String()
	got.Result.Stderr = digestOf([]byte(result.Stderr)).String()

	return got
}

// Safety: each synthetic run gets the command and input that it got before the reader
// became a part of its own, and gives the same answer, reason, and exit code.
// testdata/recorded.json has what the runner of commit 77bfd80a1 did with these runs.
func TestReaderParity(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("testdata/recorded.json")
	if err != nil {
		t.Fatal(err)
	}

	var recorded map[string]observation

	err = json.Unmarshal(data, &recorded)
	if err != nil {
		t.Fatal(err)
	}

	runs := syntheticRuns()
	if len(runs) != len(recorded) {
		t.Fatalf("%d runs, %d recorded", len(runs), len(recorded))
	}

	for name, run := range runs {
		got := observe(t, run, strings.NewReader(run.stdout), strings.NewReader(run.stderr))

		if !reflect.DeepEqual(got, recorded[name]) {
			t.Errorf("%s:\ngot  %+v\nwant %+v", name, got, recorded[name])
		}
	}
}
