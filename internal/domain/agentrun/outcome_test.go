// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentrun_test

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"unicode/utf8"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/agentrun"
)

const (
	lineLimit     = 4 << 20
	payloadLimit  = 64 << 10
	labelLimit    = 256
	reportDamaged = "report-damaged"
	checkFailed   = "check-failed"
)

func TestParseTranscript(t *testing.T) {
	t.Parallel()

	const result = `{"type":"result","is_error":false,"result":"edit","session_id":"s","usage":{},"api_error_status":429}`

	// Valid JSON followed by enough whitespace to exceed the line limit.
	long := `{"type":"result","is_error":true}` + strings.Repeat(" ", lineLimit*2)
	atLimit := result + strings.Repeat(" ", lineLimit-len(result))
	passed, status := false, 429
	want := agentrun.Transcript{
		HasResult: true, IsError: &passed, Result: "edit", SessionID: "s",
		Usage: json.RawMessage("{}"), APIErrorStatus: &status, Error: "rate_limit",
	}

	rapid.Check(t, func(run *rapid.T) {
		tail := rapid.SampledFrom([]string{"", "\n", "\n" + long}).Draw(run, "tail")
		before := long[:rapid.IntRange(lineLimit+2, len(long)).Draw(run, "length")]
		reader := bufio.NewReaderSize(io.MultiReader(
			strings.NewReader(long[:lineLimit+1]+"\n"+before+"\n"),
			strings.NewReader(`{"type":"assistant","error":"old"}`+"\n"),
			strings.NewReader(`{"type":"assistant","error":"rate_limit"}`+"\n"),
			strings.NewReader(`{"type":"assistant"}`+"\n"+`{"type":"result",`+"\n"+atLimit+tail),
		), lineLimit+2)

		transcript, err := agentrun.ParseTranscript(reader)
		if err != nil || !reflect.DeepEqual(transcript, want) {
			run.Fatalf("transcript = %+v, %v", transcript, err)
		}
	})

	_, err := agentrun.ParseTranscript(iotest.ErrReader(io.ErrUnexpectedEOF))
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("transcript read error = %v", err)
	}
}

func TestTranscriptFields(t *testing.T) {
	t.Parallel()

	summary := strings.Repeat("x", payloadLimit-1)
	label := strings.Repeat("x", labelLimit-1)
	stream := `{"type":"assistant","error":"` + label + `é"}` + "\n" +
		`{"type":"result","result":"` + summary + `é","session_id":"` + label +
		`é","usage":"` + summary + `é","is_error":false,"api_error_status":"invalid"}`

	got, err := agentrun.ParseTranscript(strings.NewReader(stream))
	if err != nil || got.Result != summary || got.SessionID != label ||
		got.Error != label || got.Usage != nil || !got.HasResult || got.IsError != nil {
		t.Fatal("failed to truncate transcript fields at their limits", err)
	}
}

func FuzzParseTranscript(f *testing.F) {
	f.Fuzz(func(t *testing.T, input string) {
		got, err := agentrun.ParseTranscript(strings.NewReader(input))
		if err != nil || len(got.Result) > payloadLimit || !utf8.ValidString(got.Result) ||
			len(got.SessionID) > labelLimit || len(got.Error) > labelLimit ||
			len(got.Usage) > payloadLimit || (len(got.Usage) != 0 && !json.Valid(got.Usage)) {
			t.Fatal("invalid or oversized transcript fields", err)
		}
	})
}

func FuzzParseReport(f *testing.F) {
	const code = `0*(?:[0-9]{1,2}|1[0-9]{2}|2[0-4][0-9]|25[0-5])`

	pattern := `^agent ` + code + `(\ncheck ` + code + `)*(\nstop (cancelled|timed-out))?\n?$`
	grammar := regexp.MustCompile(pattern)

	f.Fuzz(func(t *testing.T, input string) {
		_, err := agentrun.ParseReport([]byte(input))
		valid := len(input) <= payloadLimit && grammar.MatchString(input)

		if valid != (err == nil) {
			t.Fatalf("valid=%t, error=%v", valid, err)
		}
	})
}

func TestParseReport(t *testing.T) {
	t.Parallel()

	atLimit := "agent " + strings.Repeat("0", payloadLimit-len("agent "))

	_, err := agentrun.ParseReport([]byte(atLimit))
	if err != nil {
		t.Fatalf("rejected the maximum-sized report: %v", err)
	}

	for _, stop := range []agentrun.Outcome{agentrun.Cancelled, agentrun.TimedOut} {
		for _, newline := range []string{"", "\n"} {
			input := "agent 255\ncheck 0\ncheck 1\nstop " + string(stop) + newline
			report, readErr := agentrun.ParseReport([]byte(input))
			//nolint:exhaustruct_v5 // A stop only needs the report.
			ending := agentrun.Ending{Report: report, ReportError: readErr}

			result := agentrun.Classify(ending)
			if result.Outcome != stop || !reflect.DeepEqual(result.ExitCode, new(255)) ||
				!slices.Equal(report.Checks, []uint8{0, 1}) {
				t.Fatalf("report = %+v, %v; outcome = %s", report, readErr, result.Outcome)
			}

			t.Logf("%s, exit status %d", result.Outcome, report.Agent)
		}
	}

	for _, bad := range []string{
		"0", "agent -1", "agent 0\ncheck 256", "agent 0\nstop finished",
		"agent 0\nstop cancelled\nstop timed-out", atLimit + "\n",
	} {
		_, err = agentrun.ParseReport([]byte(bad))
		if err == nil {
			t.Errorf("accepted %q", bad[:min(len(bad), 32)])
		}
	}
}

func TestClassify(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		passed, failed := false, true
		failure := rapid.Uint8Range(1, 255).Draw(run, "failure")
		status := rapid.SampledFrom([]uint8{0, failure}).Draw(run, "status")
		stops := []agentrun.Outcome{"", agentrun.Cancelled, agentrun.TimedOut}
		stop := rapid.SampledFrom(stops).Draw(run, "stop")
		launch := agentrun.Launch{ //nolint:exhaustruct_v5 // Use an expired launch.
			TimeoutSeconds: 60,
			Checks:         []string{"true", "make test"},
		}
		transcript := agentrun.Transcript{ //nolint:exhaustruct_v5 // A retry may leave an earlier error.
			HasResult: rapid.Bool().Draw(run, "result"),
			Error:     "rate_limit",
		}

		for _, history := range []struct {
			codes  []uint8
			reason string
		}{
			{[]uint8{0, 0}, ""},
			{[]uint8{0}, reportDamaged},
			{[]uint8{0, 0, failure}, reportDamaged},
			{[]uint8{0, failure}, checkFailed},
			{[]uint8{failure}, checkFailed},
		} {
			for _, isError := range []*bool{nil, &failed, &passed} {
				transcript.IsError = isError
				report := agentrun.Report{Agent: status, Checks: history.codes, Stop: stop}
				ending := agentrun.Ending{ //nolint:exhaustruct_v5 // Both records exist.
					Launch: launch, Report: report, Transcript: transcript,
				}
				success := status == 0 && transcript.HasResult && isError == &passed
				checkOutcome(run, ending, success, history.reason)
			}
		}
	})
}

func checkOutcome(run *rapid.T, ending agentrun.Ending, agentPassed bool, reason string) {
	report := ending.Report
	outcome := agentrun.Failed

	switch {
	case report.Stop != "":
		outcome, reason = report.Stop, ""
	case !agentPassed:
		reason = "usage-limit"
	case reason == "":
		outcome = agentrun.Succeeded
	}

	got := agentrun.Classify(ending)
	if got.Outcome != outcome || got.Reason != reason {
		run.Fatalf("ending = %+v, got %+v, want %s/%s", ending, got, outcome, reason)
	}

	if outcome == agentrun.Succeeded || reason == checkFailed {
		want := make([]agentrun.Check, len(report.Checks))
		for index, status := range report.Checks {
			command := ending.Launch.Checks[index]
			want[index] = agentrun.Check{Command: command, ExitCode: int(status)}
		}

		if !slices.Equal(got.Checks, want) {
			run.Fatalf("checks = %v, want %v", got.Checks, want)
		}
	}
}

//nolint:exhaustruct_v5 // Every fixture supplies only the evidence for the rule it exercises.
func TestClassifyFailures(t *testing.T) {
	t.Parallel()

	limited, other := 429, 500
	damaged := io.ErrUnexpectedEOF
	stopped := agentrun.Report{Stop: agentrun.TimedOut}
	unreachable := agentrun.Transcript{
		APIErrorStatus: &other,
		Result:         "Error: afakt LLM gateway: refused",
	}

	for _, test := range []struct {
		ending  agentrun.Ending
		outcome agentrun.Outcome
		reason  string
	}{
		{agentrun.Ending{Lost: true, Gone: true, ReportError: damaged}, agentrun.Lost, ""},
		{agentrun.Ending{Gone: true, ReportError: damaged}, agentrun.Failed, "runner-died"},
		{agentrun.Ending{ReportError: damaged, Report: stopped}, agentrun.Failed, reportDamaged},
		{agentrun.Ending{Transcript: agentrun.Transcript{APIErrorStatus: &limited}}, agentrun.Failed, "usage-limit"},
		{agentrun.Ending{Transcript: unreachable}, agentrun.Failed, "model-unreachable"},
		{agentrun.Ending{}, agentrun.Failed, "no-result"},
		{agentrun.Ending{Transcript: agentrun.Transcript{HasResult: true}}, agentrun.Failed, "agent-error"},
	} {
		got := agentrun.Classify(test.ending)
		if got.Outcome != test.outcome || got.Reason != test.reason {
			t.Errorf("ending = %+v, outcome = %s/%s", test.ending, got.Outcome, got.Reason)
		}
	}
}
