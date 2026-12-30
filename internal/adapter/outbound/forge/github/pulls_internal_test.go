// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/forge"
)

// theirs is a pull as GitHub writes it, which the App opened from main's repository.
const theirs = `{"number":7,"id":70,"state":"open","head":{"ref":"agent/x","sha":"abc","repo":{"id":1}},` +
	`"base":{"ref":"main","repo":{"id":1}},"user":{"login":"afakt-test[bot]","type":"Bot"}}`

func want() forge.NewPull {
	return forge.NewPull{Source: "agent/x", Target: "main", Title: "t", Text: "x"}
}

func opened() forge.Pull {
	return forge.Pull{
		Number: 7,
		ID:     70,
		URL:    "https://github.com/octocat/Hello-World/pull/7",
		Head:   "abc",
	}
}

// standIn is GitHub's side of the calls. It lists every pull, as if it ignored each filter.
type standIn struct {
	list                             []string              //exhaustruct:optional
	strict, loseList, loseOpen, hang bool                  //exhaustruct:optional // A strict one refuses a second pull.
	refuse                           func() *http.Response //exhaustruct:optional // Answers a new pull.
	asked                            string                //exhaustruct:optional
}

func (s *standIn) RoundTrip(req *http.Request) (*http.Response, error) {
	sent, _ := io.ReadAll(req.Body)
	s.asked += req.Method + " " + req.URL.EscapedPath() + " " + string(sent) + "\n"

	switch {
	case !strings.Contains(req.URL.Path, "/pulls"):
		return with("", 0, "", new(int))(req) // The two requests for a token.
	case req.Method == http.MethodGet && s.loseList:
		return nil, errors.ErrUnsupported
	case req.Method == http.MethodGet:
		page, _ := strconv.Atoi(req.URL.Query().Get("page"))
		from := min((page-1)*pageSize, len(s.list))

		return answer(
			200,
			"["+strings.Join(s.list[from:min(from+pageSize, len(s.list))], ",")+"]",
		), nil
	}

	return s.open(req)
}

func (s *standIn) open(req *http.Request) (*http.Response, error) {
	switch {
	case s.refuse != nil:
		return s.refuse(), nil
	case s.strict && slices.Contains(s.list, theirs):
		return answer(422, `{"message":"Validation Failed"}`), nil
	}

	s.list = append(s.list, theirs)

	switch {
	case s.hang:
		<-req.Context().Done()

		return nil, req.Context().Err()
	case s.loseOpen:
		return nil, errors.ErrUnsupported
	}

	return answer(201, theirs), nil
}

func open(ctx context.Context, app forge.App, side *standIn) (forge.Pull, error) {
	return newClient(side).OpenPull(ctx, app, repo(), want())
}

// However answers get lost, and whether or not GitHub refuses a second pull, the App opens one at most. Once no
// answer gets lost, a call returns it.
func TestOpenPullOnce(t *testing.T) {
	t.Parallel()

	_, app := newApp(t)

	rapid.Check(t, func(draw *rapid.T) {
		side := &standIn{strict: rapid.Bool().Draw(draw, "strict")}

		for range rapid.IntRange(1, 4).Draw(draw, "calls") {
			side.loseList = rapid.Bool().Draw(draw, "list")
			side.loseOpen = rapid.Bool().Draw(draw, "open")

			got, err := open(t.Context(), app, side)
			if err == nil && got != opened() {
				draw.Fatal("another pull", got)
			}
		}

		side.loseList, side.loseOpen = false, false

		got, err := open(t.Context(), app, side)
		if err != nil || got != opened() || len(side.list) != 1 {
			draw.Fatal(got, err, len(side.list))
		}
	})
}

// A lost answer that takes all of a request's 30 seconds leaves time to look.
func TestOpenPullSilence(t *testing.T) {
	t.Parallel()

	_, app := newApp(t)

	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		got, err := open(t.Context(), app, &standIn{hang: true})
		if err != nil || got != opened() || time.Since(start) != callLimit {
			t.Errorf("%v, %v after %s", got, err, time.Since(start))
		}
	})
}

func TestOwnPullOnly(t *testing.T) {
	t.Parallel()

	_, app := newApp(t)

	for _, test := range []struct {
		old, new string
		blocks   bool // Only a pull of the same branches by another author does.
	}{
		{`"login":"afakt-test[bot]"`, `"login":"other[bot]"`, true},
		{`"type":"Bot"`, `"type":"User"`, true},
		{`"sha":"abc","repo":{"id":1}`, `"sha":"abc","repo":{"id":2}`, false}, // A fork.
		{`"ref":"agent/x"`, `"ref":"agent/y"`, false},
		{`"ref":"main"`, `"ref":"next"`, false},
		{`"state":"open"`, `"state":"closed"`, false},
	} {
		side := &standIn{list: []string{strings.Replace(theirs, test.old, test.new, 1)}}
		_, err := open(t.Context(), app, side)

		// The call either opens another pull or says that this one blocks it.
		if test.blocks != (err != nil && err.Error() == string(forge.Blocked)) ||
			test.blocks != (len(side.list) == 1) {
			t.Error(test.new, err, len(side.list))
		}
	}

	behind := &standIn{
		list: append(slices.Repeat([]string{"{}"}, pageSize), theirs),
	} // A page of other pulls.
	if got, err := open(
		t.Context(),
		app,
		behind,
	); err != nil || got != opened() ||
		len(behind.list) != pageSize+1 {
		t.Error(got, err, len(behind.list))
	}
}

// The token can only write pull requests, names don't change the address, and a call that can't be made asks nothing.
func TestOpenPullAsks(t *testing.T) {
	t.Parallel()

	_, app := newApp(t)
	side := &standIn{}
	pull := forge.NewPull{Source: "a/../b?c#%", Target: "main", Title: "t", Text: "x"}
	_, err := newClient(side).OpenPull(t.Context(), app, repo(), pull)

	for _, part := range []string{
		`{"permissions":{"pull_requests":"write"},"repositories":["Hello-World"]}`,
		"GET /repos/octocat/Hello-World/pulls \n",
		`POST /repos/octocat/Hello-World/pulls {"base":"main","body":"x","head":"a/../b?c#%","title":"t"}`,
	} {
		// The stand-in's pull is of other branches, so the call can't return it.
		if err == nil || !strings.Contains(side.asked, part) {
			t.Error("didn't ask", part, err, side.asked)
		}
	}

	side.asked, pull.Source = "", "owner:branch"
	_, forked := newClient(side).OpenPull(t.Context(), app, repo(), pull)
	_, keyless := newClient(
		side,
	).OpenPull(t.Context(), forge.App{ID: 0, Key: app.Key}, repo(), want())

	if forked == nil || keyless == nil || side.asked != "" {
		t.Error("asked", forked, keyless, side.asked)
	}
}

func TestCallRefusals(t *testing.T) {
	t.Parallel()

	_, app := newApp(t)
	// The answer repeats the token.
	const said = `{"message":"no ghs_standin","errors":[{"message":"a body"}]}`

	for _, test := range []struct {
		status        int
		header, value string
		want          forge.Kind
		wait          time.Duration
	}{
		{403, "", "", forge.NotAllowed, 0},
		{404, "", "", forge.NotFound, 0},
		{422, "", "", forge.Rejected, 0},
		{301, "", "", forge.Moved, 0},
		{429, "Retry-After", "90", forge.NotBefore, 90 * time.Second},
		{429, "X-Ratelimit-Reset", "946688400", forge.NotBefore, time.Hour},
	} {
		synctest.Test(t, func(t *testing.T) { // The clock starts at 946684800.
			side := &standIn{refuse: func() *http.Response {
				res := answer(test.status, said)
				res.Header.Set(test.header, test.value)
				res.Header.Set("X-Ratelimit-Remaining", "0")

				return res
			}}
			_, err := open(t.Context(), app, side)

			failure, ok := errors.AsType[*forge.Error](err)
			if !ok || failure.Kind != test.want ||
				strings.Contains(failure.Message+err.Error(), "ghs_") ||
				strings.Contains(failure.Message, "a body") ||
				test.wait != 0 && time.Until(failure.NotBefore) != test.wait {
				t.Errorf("%d: %v", test.status, err)
			}
		})
	}
}
