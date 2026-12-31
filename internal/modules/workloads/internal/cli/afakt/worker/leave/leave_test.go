// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package leave_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/cli/afakt/worker/leave"
	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
)

const (
	keeps  = "Workloads that run there keep running until they end."
	block  = "Server:        https://s.example\nTrust domain:  d.example\n\n"
	forgot = "It forgets its lasting key too, so that a later join makes another worker.\n"
)

// worker stands in for the one on this computer, and notes what it's asked to forget.
type worker struct {
	server      workloads.WorkerServer
	joined      bool
	err, onSend error
	left        []bool // newKey of each leave.
}

func (w *worker) Server(context.Context) (workloads.WorkerServer, bool, error) {
	return w.server, w.joined, w.err
}

func (w *worker) Leave(_ context.Context, newKey bool) error {
	w.left = append(w.left, newKey)

	return w.onSend
}

func joined() worker {
	return worker{server: workloads.WorkerServer{
		Address: "https://s.example", TrustDomain: "d.example", WorkerID: "w",
	}, joined: true}
}

func run(
	t *testing.T, on *worker, answer bool, noAnswer error, args ...string,
) (string, string, error) {
	t.Helper()

	var (
		asked []string
		out   strings.Builder
	)

	cmd := leave.NewCmdLeave(leave.Options{
		Connect: func(string) (leave.Worker, error) { return on, nil },
		Ask: func(_ context.Context, text, question string) (bool, error) {
			asked = append(asked, text, question)

			return answer, noAnswer
		},
		FolderVariable: "AFAKT_TEST_FOLDER",
	}, leave.Run)
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	cmd.SetArgs(args)
	cmd.SetOut(&out)

	err := cmd.ExecuteContext(t.Context())

	return out.String(), strings.Join(asked, ""), err
}

func TestLeave(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		joined     bool
		args       []string
		asked, out string
		left       []bool
	}{
		"asks first": {
			true, nil,
			block + "The worker forgets this server. " + keeps + "\nLeave it?",
			"The worker left d.example. " + keeps + "\n",
			[]bool{false},
		},
		"the key too": {
			true, []string{"--new-key"},
			block + "The worker forgets this server. " + keeps + "\n" + forgot + "Leave it?",
			"The worker left d.example. " + keeps + " It forgot its lasting key.\n",
			[]bool{true},
		},
		"ahead": {
			true, []string{"--yes"}, "", "The worker left d.example. " + keeps + "\n", []bool{false},
		},
		"no server": {false, nil, "", "The worker has no server.\n", nil},
		"only the key": {
			false,
			[]string{"--new-key"},
			"The worker has no server.\n" + forgot + "Forget its lasting key?",
			"The worker has no server. It forgot its lasting key.\n",
			[]bool{true},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			on := joined()
			on.joined = test.joined

			out, asked, err := run(t, &on, true, nil, test.args...)
			if err != nil || out != test.out || asked != test.asked || !slices.Equal(on.left, test.left) {
				t.Errorf("out %q, asked %q, left %v, %v", out, asked, on.left, err)
			}
		})
	}
}

// Without a yes, the worker keeps what it has.
func TestLeaveNotAgreed(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		why  error
		code string
	}{
		"no":          {nil, "not-confirmed"},
		"no terminal": {cliprompt.ErrInteractiveRequired, "interactive-required"},
		"Ctrl+C":      {new(cli.CancelError), ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			on := joined()
			_, _, err := run(t, &on, test.why != nil, test.why, "--new-key")

			code, _ := cli.ErrorCode(err)
			if on.left != nil || err == nil || code != test.code {
				t.Errorf("left %v, %v", on.left, err)
			}
		})
	}
}

// A server's name from the worker can't change what the person sees.
func TestLeaveShowsNamesAsTheyAre(t *testing.T) {
	t.Parallel()

	on := joined()
	on.server.Address = "https://evil.example\r\x1b[2Khttps://good.example"
	on.server.TrustDomain = "prоd\nTrust domain:  prod‮"

	out, asked, err := run(t, &on, true, nil)
	if err != nil {
		t.Fatal(err)
	}

	for _, char := range out + asked {
		if char != '\n' && (char < ' ' || char > '~') {
			t.Fatalf("shows %s", strconv.QuoteToASCII(out+asked))
		}
	}

	if strings.Contains(asked, "\nTrust domain:  prod\\") || strings.Count(asked, "\n") != 4 {
		t.Errorf("a line break got through: %q", asked)
	}
}

func TestLeaveFailures(t *testing.T) {
	t.Parallel()

	missing := &workloads.NoWorkerError{Folder: "/var/lib/afakt-worker"}
	broken := errors.New("broken")

	for name, test := range map[string]struct {
		on   worker
		code string
	}{
		"no worker":              {worker{err: missing}, "no-worker"},
		"gone before the leave":  {worker{joined: true, onSend: missing}, "no-worker"},
		"cannot say":             {worker{err: broken}, ""},
		"fails to forget a key":  {worker{joined: true, onSend: broken}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			out, _, err := run(t, &test.on, true, nil)

			code, _ := cli.ErrorCode(err)
			if err == nil || code != test.code || out != "" {
				t.Errorf("out %q, %v", out, err)
			}

			if test.code == "no-worker" && !strings.Contains(err.Error(), "afakt worker start") {
				t.Errorf("no word on how to start one: %v", err)
			}
		})
	}
}
