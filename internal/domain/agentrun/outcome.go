// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agentrun

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxTranscriptLine = 4 << 20
	maxReport         = 64 << 10
	maxResultField    = 64 << 10
	maxLabel          = 256
	tooManyRequests   = 429
	reportDamaged     = "report-damaged"
)

var errInvalidReport = errors.New("invalid agent run report")

// Transcript holds the last Claude Code result and the last assistant error.
type Transcript struct {
	HasResult      bool            `json:"-"`
	IsError        *bool           `json:"is_error"` //nolint:tagliatelle // Claude Code's field name.
	Result         string          `json:"result"`
	SessionID      string          `json:"session_id"` //nolint:tagliatelle // Claude Code's field name.
	Usage          json.RawMessage `json:"usage,omitempty"`
	APIErrorStatus *int            `json:"api_error_status"` //nolint:tagliatelle // Claude Code's field name.
	Error          string          `json:"error"`
}

// ParseTranscript skips malformed and oversized lines. On a read error it
// returns what it saw in the complete lines before the error.
func ParseTranscript(input io.Reader) (Transcript, error) {
	// One additional byte allows the newline after a line exactly at the limit.
	reader := bufio.NewReaderSize(input, maxTranscriptLine+1)

	var transcript Transcript

	discard := false

	for {
		line, err := reader.ReadSlice('\n')

		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			discard = true

			continue
		case err == nil, errors.Is(err, io.EOF):
			if !discard && len(bytes.TrimSuffix(line, []byte{'\n'})) <= maxTranscriptLine {
				transcript.readLine(line)
			}
		default:
			return transcript, fmt.Errorf("read agent transcript: %w", err)
		}

		if errors.Is(err, io.EOF) {
			return transcript, nil
		}

		discard = false
	}
}

func (transcript *Transcript) readLine(raw []byte) {
	var line struct {
		Transcript

		Type string `json:"type"`
	}

	// JSON syntax errors leave the type empty. A result with incompatible
	// field types still replaces the previous result, but cannot pass.
	err := json.Unmarshal(raw, &line)

	switch line.Type {
	case "assistant":
		if line.Error != "" {
			transcript.Error = clipText(line.Error, maxLabel)
		}
	case "result":
		if err != nil {
			line.IsError = nil
		}

		if len(line.Usage) > maxResultField {
			line.Usage = nil
		}

		line.HasResult = true
		line.Result = clipText(line.Result, maxResultField)
		line.SessionID = clipText(line.SessionID, maxLabel)
		line.Error = transcript.Error
		*transcript = line.Transcript
	}
}

// clipText also releases the original string when only a prefix is kept.
func clipText(text string, limit int) string {
	if len(text) <= limit {
		return text
	}

	for !utf8.RuneStart(text[limit]) {
		limit--
	}

	return strings.Clone(text[:limit])
}

// Report is the guest's ordered record of exit statuses and any stop request.
type Report struct {
	Agent  uint8
	Checks []uint8
	Stop   Outcome
}

// ParseReport reads one agent status, followed by check statuses and an optional
// stop. Exit statuses are unsigned decimal bytes and the final LF is optional.
func ParseReport(data []byte) (Report, error) {
	if len(data) > maxReport {
		return Report{}, errInvalidReport
	}

	first, rest, _ := strings.Cut(string(data), "\n")
	agent, found := strings.CutPrefix(first, "agent ")

	status, err := strconv.ParseUint(agent, 10, 8)
	if err != nil || !found {
		return Report{}, errInvalidReport
	}

	report := Report{Agent: uint8(status), Checks: nil, Stop: ""}

	for strings.HasPrefix(rest, "check ") {
		line, tail, _ := strings.Cut(rest, "\n")

		code, err := strconv.ParseUint(strings.TrimPrefix(line, "check "), 10, 8)
		if err != nil {
			return Report{}, errInvalidReport
		}

		report.Checks = append(report.Checks, uint8(code))
		rest = tail
	}

	switch rest {
	case "":
	case "stop cancelled", "stop cancelled\n":
		report.Stop = Cancelled
	case "stop timed-out", "stop timed-out\n":
		report.Stop = TimedOut
	default:
		return Report{}, errInvalidReport
	}

	return report, nil
}

// Ending holds the evidence available when a run is classified. Gone means
// the runner exited without leaving a report. Lost means the workload ended.
type Ending struct {
	Launch      Launch
	Transcript  Transcript
	Report      Report
	ReportError error
	Lost        bool
	Gone        bool
}

// Classify determines the run outcome from guest evidence. The caller records
// the finish time and any change verification.
func Classify(ending Ending) Result {
	transcript := ending.Transcript
	result := Result{ //nolint:exhaustruct_v5 // The caller fills in the time and change verification.
		SchemaVersion: SchemaVersion,
		ID:            ending.Launch.ID,
		Summary:       transcript.Result,
		SessionID:     transcript.SessionID,
		Usage:         transcript.Usage,
		Outcome:       Failed,
	}

	switch {
	case ending.Lost:
		result.Outcome = Lost
	case ending.Gone:
		result.Reason = "runner-died"
	case ending.ReportError != nil:
		result.Reason = reportDamaged
	default:
		result.ExitCode = new(int(ending.Report.Agent))
		result.Outcome, result.Reason, result.Checks = classifyReport(ending)
	}

	return result
}

func classifyReport(ending Ending) (Outcome, string, []Check) {
	commands, transcript, report := ending.Launch.Checks, ending.Transcript, ending.Report

	switch {
	case report.Stop != "":
		return report.Stop, "", nil
	case report.Agent != 0 || !transcript.HasResult || transcript.IsError == nil || *transcript.IsError:
		return Failed, agentFailure(transcript), nil
	case len(report.Checks) > len(commands):
		return Failed, reportDamaged, nil
	}

	checks := make([]Check, len(report.Checks))
	for index, code := range report.Checks {
		checks[index] = Check{Command: commands[index], ExitCode: int(code)}
	}

	if slices.ContainsFunc(report.Checks, func(code uint8) bool { return code != 0 }) {
		return Failed, "check-failed", checks
	}

	if len(checks) < len(commands) {
		return Failed, reportDamaged, checks
	}

	return Succeeded, "", checks
}

func agentFailure(transcript Transcript) string {
	switch {
	case transcript.APIErrorStatus != nil && *transcript.APIErrorStatus == tooManyRequests,
		transcript.Error == "rate_limit":
		return "usage-limit"
	case strings.Contains(transcript.Result, "afakt LLM gateway: "):
		return "model-unreachable"
	case !transcript.HasResult:
		return "no-result"
	default:
		return "agent-error"
	}
}
