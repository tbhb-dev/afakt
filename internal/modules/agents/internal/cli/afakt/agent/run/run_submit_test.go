// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"go.tbhb.dev/afakt/internal/modules/agents/internal/cli/afakt/agent/run"
	"go.tbhb.dev/afakt/internal/platform/cli"
	sdk "go.tbhb.dev/afakt/sdk/go"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

// answering gives each submission the same answer.
type answering struct {
	run.Server

	status   int
	location string
	err      error
}

func (a answering) SubmitAgentLaunch(
	context.Context, wire.SubmitAgentLaunchJSONRequestBody, ...wire.RequestEditorFn,
) (*http.Response, error) {
	if a.err != nil {
		return nil, a.err
	}

	response := new(http.Response)
	response.StatusCode = a.status
	response.Header = http.Header{"Location": {a.location}}
	response.Body = io.NopCloser(strings.NewReader("{}"))

	return response, nil
}

// answered is a server that answers with status and a Location header.
func answered(status int, location string) answering {
	return answering{Server: nil, status: status, location: location, err: nil}
}

// failed is a server whose submissions fail with err.
func failed(err error) answering {
	return answering{Server: nil, status: 0, location: "", err: err}
}

// invocation stands for the start of a command line.
func invocation() string { return "a command" }

// refusal is a server's answer that isn't a success.
func refusal(status int, location string) error {
	refused := new(sdk.Error)
	refused.Status, refused.Header = status, http.Header{"Location": {location}}

	return refused
}

// Until agent run has a command line, this calls Run for each way that a submission can
// end, and checks what it says.
func TestSubmitOutcomes(t *testing.T) {
	t.Parallel()

	const (
		named   = "/api/v1/agent-launches/" + launchID + "/result"
		may     = "The agent of the launch " + launchID + " may be running"
		unknown = "Nobody knows whether the launch started"
		printed = launchID + "\n"
	)

	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	for name, test := range map[string]struct {
		server      answering
		format      string
		interrupted bool
		out, says   string
	}{
		"named by its header": {answered(202, named), cli.ModePlain, false, printed, ""},
		"as JSON":             {answered(202, named), cli.ModeJSON, false, `"launchID"`, ""},
		"no ID":               {answered(202, ""), cli.ModePlain, false, "", unknown},
		"another status":      {answered(200, named), cli.ModePlain, false, "", may},
		"a named refusal":     {failed(refusal(503, named)), cli.ModePlain, false, "", may},
		"a fault":             {failed(refusal(500, "")), cli.ModePlain, false, "", unknown},
		"a refusal":           {failed(refusal(404, "x")), cli.ModePlain, false, "", "404"},
		"a lost answer":       {failed(sdk.ErrUnknownResult), cli.ModePlain, false, "", unknown},
		"an interrupt":        {failed(sdk.ErrUnknownResult), cli.ModePlain, true, "", unknown},
		"never sent": {
			failed(sdk.ErrUnreachable), cli.ModePlain, false, "", "No launch started: ",
		},
		"never sent, interrupted": {failed(sdk.ErrUnreachable), cli.ModePlain, true, "", ""},
		"another failure":         {failed(io.ErrNoProgress), cli.ModePlain, false, "", "Read"},
	} {
		ctx := t.Context()
		if test.interrupted {
			ctx = canceled
		}

		var out strings.Builder

		var request run.Request

		request.Streams = run.Streams{
			Format: test.format, Out: &out, ErrOut: &out,
			Invocation: invocation, WorkloadInvocation: invocation,
		}

		err := run.Run(ctx, test.server, request)

		said := ""
		if err != nil {
			said = err.Error()
		}

		_, stopped := errors.AsType[*cli.CancelError](err)
		if !strings.Contains(out.String(), test.out) || !strings.Contains(said, test.says) ||
			stopped != test.interrupted {
			t.Errorf("%s: %q, %q", name, out.String(), said)
		}
	}
}

// The launch is named even if its ID can't be printed.
func TestPrintFails(t *testing.T) {
	t.Parallel()

	reader, writer := io.Pipe()
	_ = reader.Close()

	var request run.Request

	request.Streams = run.Streams{
		Format: cli.ModePlain, Out: writer, ErrOut: writer,
		Invocation: invocation, WorkloadInvocation: invocation,
	}

	named := "/api/v1/agent-launches/" + launchID + "/result"

	err := run.Run(t.Context(), answered(202, named), request)
	if err == nil || !strings.Contains(err.Error(), launchID) {
		t.Errorf("%v", err)
	}
}
