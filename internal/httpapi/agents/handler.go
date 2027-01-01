// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package agents

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.tbhb.dev/afakt/api"
	"go.tbhb.dev/afakt/internal/httpapi/apiwire"
	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/platform/agentheader"
	"go.tbhb.dev/afakt/internal/platform/apiroute"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/problemdetails"
	sdk "go.tbhb.dev/afakt/sdk/go/agents"
)

const (
	// SubmitRoute is the route that submits a launch. Its body can be longer than a
	// server's usual limit, so the server of the mux has to allow [MaxLaunch] bytes.
	SubmitRoute = "POST /api/v1/agent-launch-requests"
	// MaxLaunch is the most bytes of a launch request, whose prompt can have 6 bytes
	// for one.
	MaxLaunch = 1600 << 10

	resultRoute = "GET /api/v1/agent-launches/{id}/result"
	patchRoute  = "GET /api/v1/agent-launches/{id}/patch"

	// A patch of up to 8 MiB gets more time than the server's limit for an answer, so
	// that a reader doesn't get a part of it, which could still apply.
	patchLimit  = 25 * time.Second
	patchAnswer = 5 * time.Second

	// How long the work of a submission can take, with up to 35 seconds for a person at
	// a prompt for the profile's secret, and how long the answer gets after it.
	submitLimit  = 50 * time.Second
	submitAnswer = 5 * time.Second

	unavailable = http.StatusServiceUnavailable
)

var (
	_ StrictServerInterface = (*Handler)(nil)

	errDeps = errors.New("the handler of the group agents needs a log and the launches")

	_ error = (*http.MaxBytesError)(nil) // Tells errortype how net/http uses it.
	_ error = (*json.SemanticError)(nil)
)

// Launches is what the module of agents does with launches, in the server's project.
type Launches interface {
	// Submit returns the ID of a launch that's recorded, also with
	// [agents.ErrLaunchUnacknowledged].
	Submit(ctx context.Context, launch agents.Launch) (string, error)
	// Result fails with [agents.ErrLaunchPending] while the launch runs.
	Result(ctx context.Context, launchID string) (agents.Result, error)
	// Patch returns the stored patch of an ended launch, byte for byte.
	Patch(ctx context.Context, launchID string) ([]byte, error)
}

// Deps is what the program passes to the handler.
type Deps struct {
	Log      *slog.Logger
	Launches Launches
}

// Handler answers the operations of the group agents.
type Handler struct {
	deps     Deps
	problems problemdetails.Errors
	guard    func(http.Handler) http.Handler
}

// New returns the handler of the group agents.
func New(deps Deps) (*Handler, error) {
	if deps.Log == nil || deps.Launches == nil {
		return nil, errDeps
	}

	problems := problemdetails.Errors{Log: deps.Log}

	guard, err := apiwire.Guard(api.Schemas, map[string]apiwire.Route{
		SubmitRoute: {
			Schema: "agents/v1/schemas/AgentLaunchRequest.yaml", Limit: 0, Refusal: unknownMember,
		},
	}, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the agents API: %w", err)
	}

	return &Handler{deps: deps, problems: problems, guard: guard}, nil
}

// RegisterHTTP adds the routes of the group to mux. They answer only a caller that the
// server of mux knows.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	strict := NewStrictHandlerWithOptions(h, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  h.problems.Request,
		ResponseErrorHandlerFunc: h.fail,
	})

	HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", Middlewares: []MiddlewareFunc{h.guard},
		BaseRouter: apiroute.Mux{
			ServeMux: mux,
			Problems: h.problems,
			Routes: map[string]apiroute.Route{
				SubmitRoute: {Check: checkSize, Limit: submitLimit, Answer: submitAnswer},
				resultRoute: {Check: nil, Limit: 0, Answer: 0},
				patchRoute:  {Check: nil, Limit: patchLimit, Answer: patchAnswer},
			},
		},
		ErrorHandlerFunc: h.problems.Request,
	})
}

// checkSize refuses a body over the limit of a launch, and a query, which could be a
// mistyped dry run.
func checkSize(writer http.ResponseWriter, request *http.Request) error {
	if request.URL.RawQuery != "" {
		return apiroute.Invalid()
	}

	// The check of the schema reads the whole body, so it gets the limit first.
	request.Body = http.MaxBytesReader(writer, request.Body, MaxLaunch)

	return nil
}

// unknownMember names the first member that a launch request doesn't have, such as a
// misspelled one, so that the caller learns which to take out.
func unknownMember(body []byte) error {
	var asked sdk.AgentLaunchRequest

	err := json.Unmarshal(body, &asked, json.RejectUnknownMembers(true))

	failed, ok := errors.AsType[*json.SemanticError](err)
	if ok && errors.Is(failed.Err, json.ErrUnknownName) {
		const longest = 64 // As the answer's field allows.

		name := failed.JSONPointer.LastToken()

		return apiroute.Invalid(strings.ToValidUTF8(name[:min(len(name), longest)], ""))
	}

	return nil
}

// SubmitAgentLaunch records and starts a launch.
func (h *Handler) SubmitAgentLaunch(
	ctx context.Context, request SubmitAgentLaunchRequestObject,
) (SubmitAgentLaunchResponseObject, error) {
	if request.Body == nil {
		return nil, apiroute.Invalid()
	}

	asked, err := launchOf(*request.Body)
	if err != nil {
		return nil, err
	}

	caller, _ := httpserver.CallerFrom(ctx)
	asked.Requester = caller.Actor

	launchID, err := h.deps.Launches.Submit(ctx, asked)
	if launchID == "" {
		return nil, &submitError{cause: err}
	}

	location := "/api/v1/agent-launches/" + launchID + "/result"

	if err != nil {
		return nil, &unacknowledgedError{location: location, cause: err}
	}

	h.deps.Log.InfoContext(ctx, "agent launch accepted", "launch_id", launchID)

	return SubmitAgentLaunch202JSONResponse{
		Body: sdk.AgentLaunchAccepted{
			LaunchID: launchID, Requester: optionalRequester(asked.Requester),
			RequesterClaims: claimsOf(agentheader.RequestFields(ctx)),
		},
		Headers: SubmitAgentLaunch202ResponseHeaders{Location: location},
	}, nil
}

// GetAgentLaunchResult answers with the result of one launch, or says that it still
// runs.
func (h *Handler) GetAgentLaunchResult(
	ctx context.Context, request GetAgentLaunchResultRequestObject,
) (GetAgentLaunchResultResponseObject, error) {
	result, err := h.deps.Launches.Result(ctx, request.Id)
	if errors.Is(err, agents.ErrLaunchPending) {
		return GetAgentLaunchResult202JSONResponse{
			LaunchID: request.Id,
			Outcome:  sdk.AgentLaunchPendingOutcomeRunning,
			Requester: optionalRequester(
				result.Requester,
			),
			RequesterClaims: claimsOf(result.RequesterClaims),
		}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read an agent launch: %w", err)
	}

	var message *string
	if result.Message != "" {
		message = &result.Message
	}

	return GetAgentLaunchResult200JSONResponse{
		LaunchID: result.LaunchID, Worker: result.Worker, WorkloadID: result.WorkloadID,
		Outcome:  sdk.AgentLaunchResultOutcome(apiroute.Code(string(result.Outcome))),
		ExitCode: result.ExitCode, Stdout: result.Stdout, Stderr: result.Stderr,
		Reason: apiroute.Code(result.Reason), Message: message, Patch: patchOf(result.Patch),
		Requester:       optionalRequester(result.Requester),
		RequesterClaims: claimsOf(result.RequesterClaims),
	}, nil
}

// GetAgentLaunchPatch answers with the stored patch of one launch. Its bytes come from
// a workload, so they go into the body only.
func (h *Handler) GetAgentLaunchPatch(
	ctx context.Context, request GetAgentLaunchPatchRequestObject,
) (GetAgentLaunchPatchResponseObject, error) {
	patch, err := h.deps.Launches.Patch(ctx, request.Id)
	if err != nil {
		return nil, fmt.Errorf("read an agent launch's patch: %w", err)
	}

	size := int64(len(patch))

	return GetAgentLaunchPatch200ApplicationoctetStreamResponse{
		Body: bytes.NewReader(patch), ContentLength: size,
		Headers: GetAgentLaunchPatch200ResponseHeaders{ContentLength: size},
	}, nil
}

// patchOf is a launch's stored patch as the API has it.
func patchOf(stored *workloads.PatchRef) *sdk.AgentLaunchPatch {
	if stored == nil {
		return nil
	}

	return &sdk.AgentLaunchPatch{
		Size: int(stored.Size), Sha256: strings.TrimPrefix(stored.Digest, "sha256:"),
	}
}

func optionalRequester(actor string) *string {
	if actor == "" {
		return nil
	}

	return &actor
}

func claimsOf(claims []agentheader.Claim) *[]sdk.AgentRequesterClaim {
	if len(claims) == 0 {
		return nil
	}

	shown := make([]sdk.AgentRequesterClaim, 0, len(claims))
	for _, claim := range claims {
		shown = append(shown, sdk.AgentRequesterClaim{
			Name:       claim.Name,
			Value:      claim.Value,
			SourceName: sdk.AgentRequesterClaimSourceName(claim.Source),
		})
	}

	return &shown
}

// launchOf returns a launch without an ID.
func launchOf(asked sdk.AgentLaunchRequest) (agents.Launch, error) {
	var launch agents.Launch

	model, err := given("model", asked.Model)
	if err != nil {
		return launch, err
	}

	effort, err := given("effort", asked.Effort)
	if err != nil {
		return launch, err
	}

	launch.Harness, launch.LLMProfile = asked.Harness, asked.LlmProfile
	launch.ImageDigest, launch.Prompt = asked.ImageDigest, asked.Prompt
	launch.Model, launch.Effort = model, effort
	launch.HarnessSettings.AllowedCommands = allowedCommands(asked.HarnessSettings)

	if asked.TimeLimitSeconds != nil {
		launch.TimeLimitSeconds = *asked.TimeLimitSeconds
	}

	launch.Workspace = workspaceOf(asked.Workspace)

	return launch, nil
}

// workspaceOf is a request's workspace as a launch has it. The schema refuses an
// empty ref or branch, which a launch would read as left out.
func workspaceOf(asked *sdk.WorkloadWorkspace) *workloads.JobWorkspace {
	if asked == nil {
		return nil
	}

	git := &workloads.JobGit{
		Repository: asked.Git.Repository, Ref: "", Branch: "",
		CreateBranch: asked.Git.CreateBranch != nil && *asked.Git.CreateBranch,
	}
	if asked.Git.Ref != nil {
		git.Ref = *asked.Git.Ref
	}

	if asked.Git.Branch != nil {
		git.Branch = *asked.Git.Branch
	}

	return &workloads.JobWorkspace{Git: git}
}

func allowedCommands(settings *sdk.AgentHarnessSettings) []agents.AllowedCommand {
	if settings == nil || settings.AllowedCommands == nil {
		return nil
	}

	commands := make([]agents.AllowedCommand, len(*settings.AllowedCommands))
	for i, entry := range *settings.AllowedCommands {
		commands[i].Command = entry.Command
		if entry.RefusedOptions != nil {
			commands[i].RefusedOptions = *entry.RefusedOptions
		}
	}

	return commands
}

// given returns the text of an optional field. It refuses an empty one, which a launch
// would read as left out.
func given(field string, text *string) (string, error) {
	switch {
	case text == nil:
		return "", nil
	case *text == "":
		return "", apiroute.Invalid(field)
	default:
		return *text, nil
	}
}

// submitError keeps the cause's text out of the log, because the store of a profile's
// secret can put anything into it.
type submitError struct{ cause error }

func (*submitError) Error() string {
	return "submit agent launch (the cause may hold private data)"
}

func (e *submitError) Unwrap() error { return e.cause }

// unacknowledgedError is a recorded launch whose workflow Temporal didn't confirm. The
// log gets Temporal's own error, which has no part of the prompt.
type unacknowledgedError struct {
	location string
	cause    error
}

func (e *unacknowledgedError) Error() string { return e.cause.Error() }

func (e *unacknowledgedError) Unwrap() error { return e.cause }

// known is how the API answers the modules' errors. The first match counts, so an
// unconfirmed start comes before the context that ended it.
func known() []apiroute.Known {
	return []apiroute.Known{
		apiroute.On(agents.ErrLaunchUnacknowledged, unavailable, "TemporalUnavailable",
			"Temporal did not acknowledge the launch. The server starts it later. Read the "+
				"result at Location before you submit again"),
		apiroute.On(agents.ErrLaunchNotFound, http.StatusNotFound, "LaunchNotFound",
			"no such agent launch"),
		noPatch(agents.ErrNoRepository, "NoRepository"),
		noPatch(agents.ErrPatchPending, "PatchPending"),
		noPatch(agents.ErrPatchTooLarge, "PatchMissing"),
		noPatch(agents.ErrPatchMissing, "PatchMissing"),
		noPatch(agents.ErrPatchLost, "PatchMissing"),
		apiroute.On(workloads.ErrContentDamaged, http.StatusInternalServerError, "ContentDamaged",
			"the stored patch is damaged or gone"),
		apiroute.On(workloads.ErrContentStoreUnavailable, unavailable, "ContentStoreUnavailable",
			"the server can't reach the store for workload content"),
		apiroute.On(agents.ErrPromptTooLarge, http.StatusRequestEntityTooLarge, "PromptTooLarge",
			agents.ErrPromptTooLarge.Error()),
		apiroute.On(agents.ErrInvalidLaunch, http.StatusBadRequest, "InvalidRequest",
			"the request isn't valid"),
		apiroute.On(models.ErrNotFound, http.StatusNotFound, "ProfileNotFound",
			"no such LLM profile"),
		apiroute.On(models.ErrNotReady, http.StatusUnprocessableEntity, "ProfileNotReady",
			"the LLM profile is not ready"),
		apiroute.On(context.Canceled, unavailable, apiroute.Cancelled, "the request was cancelled"),
		apiroute.On(context.DeadlineExceeded, http.StatusGatewayTimeout, "Timeout",
			"this took too long"),
		apiroute.On(secrets.ErrSecretStoreUnavailable, unavailable, "SecretStoreUnavailable",
			"the store failed, see the server's log"),
	}
}

// noPatch is how the API answers why a launch has no patch to give.
func noPatch(cause agents.Error, code string) apiroute.Known {
	return apiroute.On(cause, http.StatusNotFound, code, cause.Error())
}

// fail answers the error of a method, or of the reading of its request.
func (h *Handler) fail(writer http.ResponseWriter, request *http.Request, err error) {
	problem := apiroute.Find(known(), err)

	if invalid, ok := errors.AsType[*agents.FieldError](err); ok && problem != nil {
		problem.Fields = []problemdetails.Field{
			{Name: invalid.Field, Detail: cmp.Or(invalid.Detail, problem.Message)},
		}
	}

	if started, ok := errors.AsType[*unacknowledgedError](err); ok {
		writer.Header().Set("Location", started.location)
	}

	// A method's own refusal is a problem already.
	if marked, ok := errors.AsType[*problemdetails.Error](err); ok {
		problem = marked
	}

	apiroute.Respond(h.problems, writer, request, problem, err)
}
