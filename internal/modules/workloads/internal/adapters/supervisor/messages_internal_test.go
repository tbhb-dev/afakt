// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

// read takes each message of wire, and returns them with why no more came.
func read(wire string) ([]workloads.ProxyMessage, error) {
	lines := bufio.NewReaderSize(strings.NewReader(wire), workloads.MaxProxyLine)

	var got []workloads.ProxyMessage

	for {
		next, err := nextMessage(lines)
		if err != nil {
			return got, err
		}

		got = append(got, next)
	}
}

func outputLine(size int) string {
	return `{"type":"output","stream":"stderr","data":"` +
		base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{'x'}, size)) + "\"}\n"
}

func TestEachMessageIsRead(t *testing.T) {
	t.Parallel()

	wire := `{"type":"signedIn","certificate":"pem"}` + "\n" + outputLine(workloads.MaxProxyData) +
		`{"type":"output","stream":"stdout","data":""}` + "\n" + `{"type":"outputGap"}` + "\n" +
		`{"type":"outputEnd"}` + "\n" + `{"type":"outputEnd","problem":"lost"}` + "\n" +
		`{"type":"exited","code":255}` + "\n" + `{"type":"exited","problem":"gone"}` + "\n" +
		`{"type":"exited"}` + "\n"

	got, err := read(wire)
	if got == nil || !errors.Is(err, io.EOF) || errors.Is(err, errProxy) || len(got) != 9 {
		t.Fatalf("got %d messages and %v", len(got), err)

		return
	}

	if got[1].Stream != workloads.GuestStderr || len(got[1].Data) != workloads.MaxProxyData ||
		got[2].Stream != workloads.GuestStdout || got[6].Code == nil || *got[6].Code != 255 {
		t.Errorf("got %+v", got[1:])
	}
}

// Safety: a message outside the set is refused.
func TestAnUnknownMessageIsRefused(t *testing.T) {
	t.Parallel()

	for name, line := range map[string]string{
		"not JSON":              "exit 0",
		"no type":               `{}`,
		"another type":          `{"type":"run","certificate":"pem"}`,
		"a path":                `{"type":"output","stream":"stdout","data":"","path":"/etc/passwd"}`,
		"a command":             `{"type":"outputEnd","command":["sh"]}`,
		"a name twice":          `{"type":"exited","code":1,"code":2}`,
		"a name in other case":  `{"Type":"outputGap"}`,
		"two on a line":         `{"type":"outputGap"}{"type":"outputGap"}`,
		"another type's field":  `{"type":"outputGap","code":1}`,
		"a missing field":       `{"type":"signedIn"}`,
		"code and problem":      `{"type":"exited","code":1,"problem":"p"}`,
		"a code below zero":     `{"type":"exited","code":-1}`,
		"a code over 255":       `{"type":"exited","code":256}`,
		"another stream":        `{"type":"output","stream":"log","data":""}`,
		"data that isn't":       `{"type":"output","stream":"stdout","data":"!!!"}`,
		"data with loose bits":  `{"type":"output","stream":"stdout","data":"aGVsbG9="}`,
		"a text that isn't one": "{\"type\":\"exited\",\"problem\":\"\xff\"}",
	} {
		got, err := read(line + "\n")
		if !errors.Is(err, errUnknown) || !errors.Is(err, errProxy) || len(got) != 0 {
			t.Errorf("%s: got %+v and %v", name, got, err)
		}
	}
}

// Safety: a message over a limit is refused.
func TestAnOversizedMessageIsRefused(t *testing.T) {
	t.Parallel()

	long := func(length int) string { return strings.Repeat("a", length) }

	for name, line := range map[string]string{
		"a line":        `{"type":"outputGap"` + strings.Repeat(" ", workloads.MaxProxyLine) + `}`,
		"output":        strings.TrimSuffix(outputLine(workloads.MaxProxyData+1), "\n"),
		"a certificate": `{"type":"signedIn","certificate":"` + long(workloads.MaxProxyCertificate+1) + `"}`,
		"a problem":     `{"type":"exited","problem":"` + long(workloads.MaxProxyProblem+1) + `"}`,
	} {
		got, err := read(line + "\n")
		if !errors.Is(err, errOversized) || !errors.Is(err, errProxy) || len(got) != 0 {
			t.Errorf("%s: got %d messages and %v", name, len(got), err)
		}
	}
}

// Safety: however a message gets cut off, nothing of it is taken.
func TestACutOffMessageIsRefused(t *testing.T) {
	t.Parallel()

	const whole = `{"type":"exited","code":7}` + "\n"

	for end := 1; end < len(whole); end++ {
		got, err := read(whole + whole[:end])
		if !errors.Is(err, errCut) || !errors.Is(err, errProxy) || len(got) != 1 {
			t.Errorf("cut after %d bytes: got %+v and %v", end, got, err)
		}
	}
}

// followed is what a follower did with a sequence of messages.
type followed struct {
	exits            []int
	reportedTooEarly bool
	failed           error
	log              string
}

// run gives a follower each message, and then ends the messages for why.
func run(sent []workloads.ProxyMessage, why error) followed {
	var (
		got followed
		log bytes.Buffer
	)

	session := &session{
		orders: &orders{conn: nil, client: nil, broken: make(chan error)}, proxy: nil,
		container: "main", cancel: nil, ended: nil, outputDone: make(chan struct{}), err: nil,
		exited: make(chan struct{}), identity: nil, cause: nil,
	}
	state := follower{
		session: session, log: &log, limit: time.Hour, output: nil, closed: false, code: nil,
		reported: false, drain: nil,
		exited: func(code int) {
			select {
			case <-session.outputDone:
			default:
				got.reportedTooEarly = true
			}

			got.exits = append(got.exits, code)
		},
	}

	received := &inbox{
		messages: make(
			chan workloads.ProxyMessage,
			len(sent),
		),
		err:     why,
		connect: nil,
		refused: nil,
	}
	for _, message := range sent {
		received.messages <- message
	}

	close(received.messages)

	got.failed = state.run(context.Background(), received)

	state.closeOutput()
	state.report()

	got.log = log.String()

	return got
}

const guestWords = "\x1b[31mforged\nline"

// said is a message of a kind with a code or a problem.
func said(kind workloads.ProxyMessageKind, code *int, problem string) workloads.ProxyMessage {
	return workloads.ProxyMessage{
		Kind: kind, Certificate: "", Stream: 0, Data: nil, Code: code, Problem: problem,
	}
}

// Safety: in any sequence of messages, the exit is reported at most once, only after the output has closed, and with
// the first code. A second end, or a second sign-in, fails the session. Liveness: a known code is always reported.
// The guest's words never get into an error or a log as they are.
func TestTheExitIsReportedOnceAfterTheOutput(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(check *rapid.T) {
		sent := rapid.SliceOfN(rapid.SampledFrom([]workloads.ProxyMessage{
			said(workloads.ProxyOutputEnd, nil, ""),
			said(workloads.ProxyOutputEnd, nil, guestWords),
			said(workloads.ProxyExited, new(3), ""),
			said(workloads.ProxyExited, new(4), ""),
			said(workloads.ProxyExited, nil, guestWords),
			said(workloads.ProxyExited, nil, ""),
			said(workloads.ProxySignedIn, nil, ""),
		}), 0, 6).Draw(check, "sent")

		wrong := judge(sent, run(sent, io.EOF))
		if wrong != "" {
			check.Fatal(wrong)
		}
	})
}

// judge says which property what a follower did with sent breaks, or nothing.
func judge(sent []workloads.ProxyMessage, got followed) string {
	want, mustFail := expected(sent)

	printed := got.log
	if got.failed != nil {
		printed += got.failed.Error()
	}

	switch {
	case !slices.Equal(got.exits, want):
		return fmt.Sprintf("reported %v, want %v", got.exits, want)
	case got.reportedTooEarly:
		return "reported the exit before the output's end"
	case mustFail && got.failed == nil:
		return "the session didn't fail"
	case strings.Contains(printed, "\x1b") || strings.Contains(printed, "forged\nline"):
		return "the guest's words are as they are: " + printed
	default:
		return ""
	}
}

// expected is the exit that sent has to lead to, and whether the session has to fail.
func expected(sent []workloads.ProxyMessage) ([]int, bool) {
	ends := slices.DeleteFunc(slices.Clone(sent), func(message workloads.ProxyMessage) bool {
		return message.Kind != workloads.ProxyExited && message.Kind != workloads.ProxySignedIn
	})

	if len(ends) == 0 || ends[0].Code == nil {
		return nil, true
	}

	return []int{*ends[0].Code}, len(ends) > 1
}

// Safety: messages that stop for a broken rule fail the session, also after the exit, which stays reported.
func TestABrokenRuleFailsTheSession(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(check *rapid.T) {
		why := rapid.SampledFrom([]error{errCut, errOversized, errUnknown}).Draw(check, "why")

		var sent []workloads.ProxyMessage
		if rapid.Bool().Draw(check, "exited") {
			sent = append(sent, said(workloads.ProxyExited, new(3), ""))
		}

		got := run(sent, why)
		if !errors.Is(got.failed, why) || len(got.exits) != len(sent) {
			check.Fatalf("got %v and the exits %v", got.failed, got.exits)
		}
	})
}
