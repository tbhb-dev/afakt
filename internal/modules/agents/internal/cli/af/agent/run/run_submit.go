// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package run

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cli/serverfailure"
	"go.tbhb.dev/afakt/internal/platform/typeid"
	sdk "go.tbhb.dev/afakt/sdk/go"
	wire "go.tbhb.dev/afakt/sdk/go/agents"
)

// submit sends the request that starts the launch, once, and returns its acceptance.
func submit(ctx context.Context, server Server, request Request) (wire.AgentLaunchAccepted, error) {
	limited, cancel := context.WithTimeout(ctx, submitLimit)
	defer cancel()

	response, err := server.SubmitAgentLaunch(limited, request.Launch)
	if err != nil {
		if launch := cutAcceptance(err); launch != "" {
			return wire.AgentLaunchAccepted{
				LaunchID:        launch,
				Requester:       nil,
				RequesterClaims: nil,
			}, nil
		}

		return wire.AgentLaunchAccepted{}, submitFailure(ctx, request.Streams.Invocation, err)
	}

	defer func() { _ = response.Body.Close() }()

	launch := acceptance(response)

	if response.StatusCode != http.StatusAccepted || launch.LaunchID == "" {
		return wire.AgentLaunchAccepted{}, unsure(ctx, request.Streams.Invocation, launch.LaunchID)
	}

	return launch, nil
}

// cutAcceptance is the launch of an answer that says accepted and names it, whose body
// broke off, or "".
func cutAcceptance(err error) string {
	cut, broken := errors.AsType[*sdk.CutAnswerError](err)
	if !broken || cut.Status != http.StatusAccepted {
		return ""
	}

	return locatedID(cut.Header)
}

// acceptance reads the launch from the response body. An incomplete body can
// still leave the launch's ID in the Location header.
func acceptance(response *http.Response) wire.AgentLaunchAccepted {
	var accepted wire.AgentLaunchAccepted

	err := json.NewDecoder(response.Body).Decode(&accepted)
	if err == nil && isLaunchID(accepted.LaunchID) {
		return accepted
	}

	return wire.AgentLaunchAccepted{
		LaunchID:        locatedID(response.Header),
		Requester:       nil,
		RequesterClaims: nil,
	}
}

// locatedID is the ID of the launch whose result the Location header names, or "".
func locatedID(header http.Header) string {
	rest, prefixed := strings.CutPrefix(header.Get("Location"), location)
	launch, suffixed := strings.CutSuffix(rest, resultPath)

	if !prefixed || !suffixed || !isLaunchID(launch) {
		return ""
	}

	return launch
}

// isLaunchID says whether text is the ID of a launch, so that a server's answer can't
// put other text on a terminal or into a command.
func isLaunchID(text string) bool {
	parsed, err := typeid.Parse(idPrefix, text)

	return err == nil && parsed == text
}

// namedIn is the launch that a failed submission's Location header names, or "".
func namedIn(err error) string {
	if refused, answered := errors.AsType[*sdk.Error](err); answered {
		return locatedID(refused.Header)
	}

	if cut, broken := errors.AsType[*sdk.CutAnswerError](err); broken {
		return locatedID(cut.Header)
	}

	return ""
}

// submitFailure says whether a failed submission started nothing, or whether nobody
// knows. It never sends the request again.
func submitFailure(ctx context.Context, invocation func() string, err error) error {
	if errors.Is(err, sdk.ErrUnreachable) {
		return notSent(ctx, err)
	}

	if launch := namedIn(err); launch != "" {
		return unsure(ctx, invocation, launch)
	}

	refused, answered := errors.AsType[*sdk.Error](err)

	switch {
	case answered && refusedForSure(refused.Status):
		return serverfailure.ServerError(err)
	case answered, errors.Is(err, sdk.ErrUnknownResult):
		return unsure(ctx, invocation, "")
	default:
		return serverfailure.ServerError(err)
	}
}

// refusedForSure says whether an answer with status, and without a launch in its
// Location header, started nothing. The API names a recorded launch in each 503 and 504
// that leaves one.
func refusedForSure(status int) bool {
	return status < http.StatusInternalServerError ||
		status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

// notSent is the failure of a submission that never left.
func notSent(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return errors.Join(new(cli.CancelError))
	}

	return serverfailure.Restate(serverfailure.ServerError(err),
		"No launch started: "+cli.Escape(err.Error())+".")
}

// unsure is the failure of a submission after which the agent may be running.
func unsure(ctx context.Context, invocation func() string, launch string) error {
	code, next := "launch-unconfirmed", invocation()+" agent result "+launch
	message := "The agent of the launch " + launch + " may be running, or may start later, " +
		"because the server didn't confirm its start. Don't run agent run again. Read its result: " +
		next

	if launch == "" {
		code, next = "launch-unknown", invocation()+" workload list"
		message = "Nobody knows whether the launch started, so the agent may be running, and " +
			"the ID of its launch is unknown. Before you run agent run again, look for its workload: " +
			next
	}

	if ctx.Err() != nil {
		return &interruptedError{message: message, hint: next}
	}

	return &hintedError{err: cli.NewCodeError(code, message), hint: next}
}

// interruptedError is an interrupt after which the agent may still run.
type interruptedError struct{ message, hint string }

func (e *interruptedError) Error() string { return e.message }

// Unwrap makes the status that of an interrupt.
func (*interruptedError) Unwrap() error { return new(cli.CancelError) }

// Hint is the command that goes on from here.
func (e *interruptedError) Hint() string { return e.hint }

// hintedError is a failure with the command that goes on from it.
type hintedError struct {
	err  error
	hint string
}

func (e *hintedError) Error() string { return e.err.Error() }
func (e *hintedError) Unwrap() error { return e.err }

// Hint is the command that goes on from here.
func (e *hintedError) Hint() string { return e.hint }
