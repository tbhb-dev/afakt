// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cli_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	asksStatus = "GET /api/v1/system/status"
	// hangsUp stands for a server that ends the connection without an answer.
	hangsUp = "hangs up"
)

// reply is a server's answer to the question about its status. An empty body stands for
// silence.
type reply struct {
	status int
	body   string
}

// running is a fake server in memory, which only says its status.
type running struct {
	reply reply
	after time.Duration
	asked []string
}

func (*running) URL() string { return "http://afakt" }

func (r *running) Do(request *http.Request) (*http.Response, error) {
	r.asked = append(r.asked, request.Method+" "+request.URL.Path)

	ctx := request.Context()

	after := r.after
	if r.reply.body == "" {
		after = time.Hour
	}

	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("ask: %w", context.Cause(ctx))
	case <-time.After(after):
	}

	if r.reply.body == hangsUp {
		return nil, io.ErrUnexpectedEOF
	}

	response := new(http.Response)
	response.StatusCode, response.Header = r.reply.status, http.Header{}
	response.Body = io.NopCloser(strings.NewReader(r.reply.body))

	return response, nil
}

// statusReplies is what a server with this version can do with the question about it. Only
// the first two answers are usable.
func statusReplies(version string) []reply {
	answered := func(body string) reply { return reply{http.StatusOK, body} }

	return []reply{
		answered(`{"version":"` + version + `","pid":4711,"requests":0,"new":1}`),
		answered(`{"version":"` + version + `","pid":1}`),
		answered(""), // Silence.
		answered(hangsUp),
		answered("text"),
		{http.StatusBadGateway, `{"version":"` + version + `","pid":4711}`},
		answered(`{"pid":4711}`),
		answered(`{"version":"` + version + `"}`),
		answered(`{"version":"v1.0.0\u001b[2J","pid":4711}`),
		answered(`{"version":"v1.0.0\n","pid":4711}`),
		answered(`{"pid":4711,"version":"` + version + `","more":"` +
			strings.Repeat("a", 4<<10) + `"}`),
	}
}

// version is a version by its number. 0 is a dev build, and -1 is a client without one.
func version(number int, commit string) string {
	switch number {
	case -1:
		return ""
	case 0:
		return "dev"
	default:
		return fmt.Sprintf("v0.1.0-dev.%d+%s%d", number, commit, number)
	}
}

// difference is what an error has to say about two builds. The order comes from their
// numbers alone.
func difference(own, server int, ours, theirs, process string) string {
	restart := "Stop the server" + process +
		" and start it again: afakt-server-next --data-dir DIR"

	switch {
	case own < 0, ours == theirs:
		return ""
	case own == 0, server == 0, own == server:
		return fmt.Sprintf("The running afakt server (%s) and this afakt (%s) have different "+
			"versions. %s", theirs, ours, restart)
	case server < own:
		return fmt.Sprintf("The running afakt server (%s) is older than this afakt (%s). %s",
			theirs, ours, restart)
	default:
		return fmt.Sprintf("This afakt (%s) is older than the running afakt server (%s). "+
			"Update it.", ours, theirs)
	}
}

// outcome is how a request fails, and what a person reads without a word about versions.
type outcome struct {
	err        error
	code, text string
	asks       bool // The version of the server can explain it.
	unread     bool // The client can't read the answer.
}

func outcomes() []outcome {
	problem := func(status int, code string) error {
		refused := new(sdk.Error)
		refused.Status, refused.Problem.Code, refused.Problem.Detail = status, code, "no"

		return refused
	}
	refused := func(status int, server, code string, asks bool) outcome {
		return outcome{problem(status, server), code, "no", asks, false}
	}
	unread := func(err error, text string) outcome {
		return outcome{err, "server-answer", text, true, true}
	}

	const cannot = "The afakt server gave an answer that this afakt can't read."

	var wrong struct {
		ID string `json:"id"`
	}

	return []outcome{
		refused(http.StatusServiceUnavailable, "AuditUnavailable", "audit-unavailable", false),
		refused(http.StatusConflict, "SecretExists", "secret-exists", false),
		refused(http.StatusBadRequest, "InvalidRequest", "invalid-request", true),
		refused(http.StatusNotFound, "NotFound", "not-found", true),
		refused(http.StatusMethodNotAllowed, "MethodNotAllowed", "method-not-allowed", true),
		refused(http.StatusUnprocessableEntity, "UnknownProvider", "unknown-provider", true),
		refused(http.StatusUnprocessableEntity, "UnknownType", "unknown-type", true),
		unread(problem(http.StatusNotFound, ""),
			"the afakt server gave an answer with status 404 that this client can't read"),
		unread(json.Unmarshal([]byte("\x1b"), &wrong), cannot),
		unread(json.Unmarshal([]byte(`{"id":5}`), &wrong), cannot),
		unread(json.Unmarshal([]byte(`"yesterday"`), new(time.Time)), cannot),
		{sdk.ErrUnreachable, "server-unreachable", sdk.ErrUnreachable.Error(), false, false},
		{sdk.ErrUnknownResult, "unknown-result", sdk.ErrUnknownResult.Error(), false, false},
		{io.ErrUnexpectedEOF, "failure", "unexpected EOF", false, false},
	}
}

// want is the whole error, with what it has to say about versions.
func (o outcome) want(versions string) string {
	code, text := o.code, o.text

	if o.asks && versions != "" {
		if o.unread {
			code = "version-mismatch"
		}

		text = strings.TrimSuffix(text, ".") + ". " + versions
	}

	return "error: " + code + ": " + text + "\n"
}

func shownFailure(err error) string {
	var out strings.Builder

	cli.Exit(err, &out, cli.OutputMode{Format: "", Agent: false})

	return out.String()
}

// An error says which versions differ only if that can explain it. The client asks for the
// version at most once, for 4 seconds.
func TestOtherVersion(t *testing.T) {
	t.Parallel()

	all := outcomes()

	rapid.Check(t, func(run *rapid.T) {
		own := rapid.IntRange(-1, 12).Draw(run, "own")
		server := rapid.IntRange(0, 12).Draw(run, "server")
		commit := rapid.SampledFrom([]string{"abc", "def"}).Draw(run, "commit")
		ours, theirs := version(own, "abc"), version(server, commit)
		failure := rapid.SampledFrom(all).Draw(run, "outcome")

		replies := statusReplies(theirs)
		choice := max(0, rapid.IntRange(-6, len(replies)-1).Draw(run, "reply"))
		use := running{
			reply: replies[choice],
			after: rapid.SampledFrom([]time.Duration{0, 3 * time.Second}).Draw(run, "after"),
			asked: nil,
		}

		var (
			took  time.Duration
			asked []string
		)

		if failure.asks && own >= 0 {
			took, asked = use.after, []string{asksStatus}

			if use.reply.body == "" {
				took = 4 * time.Second
			}
		}

		versions := ""
		if process := []string{", which is process 4711,", ""}; choice < len(process) {
			versions = difference(own, server, ours, theirs, process[choice])
		}

		want := failure.want(versions)

		synctest.Test(t, func(t *testing.T) {
			start := time.Now()
			got := shownFailure(
				cli.ExplainVersion(t.Context(), &use, ours, cli.ServerError(failure.err)),
			)
			after := time.Since(start)

			if got != want || after != took || !slices.Equal(use.asked, asked) {
				run.Errorf("got %q after %s and %q, want %q after %s and %q",
					got, after, use.asked, want, took, asked)
			}
		})
	})
}

// A command that a message ends with stays at its end, and the format of the output stays.
func TestOtherVersionKeepsTheCommand(t *testing.T) {
	t.Parallel()

	const older = `{"version":"v1.0.0","pid":1}`

	versions := "The running afakt server (v1.0.0) is older than this afakt (v1.2.3). " +
		"Stop the server and start it again: afakt-server-next --data-dir DIR."
	failure := &cli.ModeError{
		Err:  &commanded{cause: cli.UnreadError("unknown-result", "Run: afakt-next run")},
		Mode: cli.OutputMode{Format: cli.ModeJSON, Agent: false},
	}
	use := running{reply: reply{http.StatusOK, older}, after: 0, asked: nil}

	got := shownFailure(cli.ExplainVersion(t.Context(), &use, "v1.2.3", failure))
	want := `{"code":"unknown-result","exit_code":1,"hint":"afakt-next run","message":"` +
		versions + ` Run: afakt-next run","schema_version":"v1"}` + "\n"

	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

// commanded is a failure that ends with a command to run.
type commanded struct{ cause error }

func (c *commanded) Error() string { return c.cause.Error() }
func (c *commanded) Unwrap() error { return c.cause }
func (*commanded) Hint() string    { return "afakt-next run" }

// A new message for a failure keeps its code, and whether the versions can explain it.
func TestRestate(t *testing.T) {
	t.Parallel()

	use := running{
		reply: reply{http.StatusOK, `{"version":"v2.0.0","pid":1}`}, after: 0, asked: nil,
	}
	update := " This afakt (v1.2.3) is older than the running afakt server (v2.0.0). Update it."

	for _, test := range []struct {
		failure error
		want    string
	}{
		{cli.AnswerError(), "error: version-mismatch: It exists." + update + "\n"},
		{cli.NewCodeError("gone", "no"), "error: gone: It exists.\n"},
		{io.ErrUnexpectedEOF, "error: failure: unexpected EOF\n"},
	} {
		restated := cli.Restate(test.failure, "It exists.")

		got := shownFailure(cli.ExplainVersion(t.Context(), &use, "v1.2.3", restated))
		if got != test.want {
			t.Errorf("got %q, want %q", got, test.want)
		}
	}
}

// A shell reads each word back as it was.
func TestShellWord(t *testing.T) {
	t.Parallel()

	for word, want := range map[string]string{
		"afakt-next":         "afakt-next",
		"/run/a.b/s_1.sock":  "/run/a.b/s_1.sock",
		"":                   "''",
		"/Application Sup/s": "'/Application Sup/s'",
		"it's $HOME;`x`":     "'it'\\''s $HOME;`x`'",
		"~/s":                "'~/s'",
	} {
		if got := cli.ShellWord(word); got != want {
			t.Errorf("%q: got %s, want %s", word, got, want)
		}
	}
}
