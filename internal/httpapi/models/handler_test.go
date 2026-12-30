// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package models_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	server "go.tbhb.dev/afakt/internal/httpapi/models"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/models/afaktserver"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
	client "go.tbhb.dev/afakt/sdk/go/models"
)

const (
	project  = "project_01kc000000e008000000000001"
	madeUp   = "MADEUPforthistest0123456789"
	profiles = "/api/v1/models/llm-profiles"
	primary  = "claude-code:primary"

	invalid = "InvalidRequest"
)

// vault stands in for the module of secrets: what models asks it about a secret.
type vault struct {
	mu      sync.Mutex
	records map[string]secrets.Secret
	grants  []error // What the next grants fail with, one for each.
	made    byte    // How many secrets it has got, which keeps their IDs apart.
}

func (v *vault) ReadSecret(_ context.Context, id string) (secrets.Secret, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	record, found := v.records[id]
	if !found {
		return record, secrets.ErrNotFound
	}

	return record, nil
}

func (v *vault) GetSecretsByIDs(
	_ context.Context, ids []string,
) (map[string]secrets.Secret, error) {
	v.mu.Lock()
	defer v.mu.Unlock()

	records := make(map[string]secrets.Secret, len(ids))
	for _, id := range ids {
		if record, found := v.records[id]; found {
			records[id] = record
		}
	}

	return records, nil
}

func (v *vault) GrantForProfile(ctx context.Context, secretID string) (secrets.Grant, error) {
	record, err := v.ReadSecret(ctx, secretID)

	v.mu.Lock()
	defer v.mu.Unlock()

	if len(v.grants) > 0 {
		err, v.grants = v.grants[0], v.grants[1:]
	}

	if err != nil {
		return secrets.Grant{}, err
	}

	return secrets.NewGrant("grant_test", secretID, record.Version, []byte(madeUp)), nil
}

func (*vault) Refresh(context.Context, string, uint64) error { return nil }

// put adds a secret, and returns its ID.
func (v *vault) put(name string, kind secrets.Type, state secrets.State) string {
	v.mu.Lock()
	defer v.mu.Unlock()

	var record secrets.Secret

	v.made++
	record.ID = secrets.NewID(time.Now(), [10]byte{v.made})
	record.ProjectID, record.Name, record.Type = project, name, kind
	record.State, record.Version = state, 1
	v.records[record.ID] = record

	return record.ID
}

func (v *vault) set(secretID string, state secrets.State) {
	v.mu.Lock()
	defer v.mu.Unlock()

	record := v.records[secretID]
	record.State = state
	v.records[secretID] = record
}

// fixture is the handler with the module of models on a server's socket.
type fixture struct {
	api       *client.ClientWithResponses
	transport *sdk.Client
	secrets   *vault
	log       *apitest.Log
}

// serve puts the handler of manager on a socket.
func serve(
	t *testing.T, log *apitest.Log, manager models.ProfileManager, options httpserver.Options,
) (*client.ClientWithResponses, *sdk.Client) {
	t.Helper()

	handler, err := server.New(server.Deps{
		Log: log.Logger(), Profiles: manager, ProjectID: project,
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	transport := apitest.Serve(t, log.Logger(), mux, options)

	api, err := client.NewClientWithResponses(transport.URL(), client.WithHTTPClient(transport))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return api, transport
}

func start(t *testing.T) fixture {
	t.Helper()

	opened, err := sqlite.Open(t.Context(), sqlitetest.Path(t), afaktserver.Migrations())
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = opened.Close() })

	log, held := new(apitest.Log), new(vault)
	held.records = map[string]secrets.Secret{}

	module, err := afaktserver.New(afaktserver.Deps{
		DB: opened.For("models"), Secrets: held, ProjectID: project, Log: log.Logger(),
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	var options httpserver.Options

	api, transport := serve(t, log, module.Facade(), options)

	return fixture{api: api, transport: transport, secrets: held, log: log}
}

// must returns an answer of the client, which has one when it has no error.
func must[T any](answer *T, err error) *T {
	if err != nil || answer == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return answer
}

// creates saves a profile, which the server has to take, and returns it and its tag.
func (f fixture) creates(
	t *testing.T, provider, secretID string,
) (client.LLMProfile, string) {
	t.Helper()

	const name = "primary"

	answer := must(f.api.CreateLLMProfileWithResponse(t.Context(), client.CreateLLMProfileRequest{
		Provider: provider, Name: name, SecretID: secretID,
	}))
	if answer.JSON201 == nil || answer.Headers201 == nil {
		panic(string(answer.Body)) // nilaway doesn't see that t.Fatal ends the test
	}

	if answer.Headers201.Location != profiles+"/"+provider+":"+name {
		t.Errorf("Location %s", answer.Headers201.Location)
	}

	return *answer.JSON201, answer.Headers201.ETag
}

func (f fixture) views(t *testing.T, ref string) client.LLMProfile {
	t.Helper()

	answer := must(f.api.GetLLMProfileWithResponse(t.Context(), ref))
	if answer.JSON200 == nil {
		panic(string(answer.Body)) // nilaway doesn't see that t.Fatal ends the test
	}

	if strings.Contains(string(answer.Body), madeUp) {
		t.Errorf("the value left the server: %s", answer.Body)
	}

	return *answer.JSON200
}

func (f fixture) lists(t *testing.T, secretID *string) []string {
	t.Helper()

	answer := must(f.api.ListLLMProfilesWithResponse(t.Context(),
		&client.ListLLMProfilesParams{SecretID: secretID}))
	if answer.JSON200 == nil {
		panic(string(answer.Body)) // nilaway doesn't see that t.Fatal ends the test
	}

	refs := make([]string, 0, len(answer.JSON200.Profiles))
	for _, one := range answer.JSON200.Profiles {
		refs = append(refs, one.Ref)
	}

	return refs
}

// repoints changes the profile's secret, and returns the new profile and tag.
func (f fixture) repoints(
	t *testing.T, ref, tag, secretID string,
) (client.LLMProfile, string) {
	t.Helper()

	answer := must(f.api.UpdateLLMProfileWithApplicationJSONPatchPlusJSONBodyWithResponse(
		t.Context(), ref, &client.UpdateLLMProfileParams{IfMatch: tag},
		client.UpdateLLMProfileRequest{{
			Op: client.LLMProfilePatchOpReplace, Path: "/secretID", Value: secretID,
		}},
	))
	if answer.JSON200 == nil || answer.Headers200 == nil {
		panic(string(answer.Body)) // nilaway doesn't see that t.Fatal ends the test
	}

	return *answer.JSON200, answer.Headers200.ETag
}

// viewsByBoth views a profile by its ref and by its ID.
func (f fixture) viewsByBoth(t *testing.T, created client.LLMProfile) {
	t.Helper()

	if seen := f.views(t, primary); seen.State != client.LLMProfileStateReady {
		t.Errorf("by ref: %+v", seen)
	}

	if seen := f.views(t, created.Id); seen.Ref != primary {
		t.Errorf("by ID: %+v", seen)
	}
}

// createsFirst makes the profile of a sign-in that no one has loaded yet.
func (f fixture) createsFirst(t *testing.T, secretID string) (client.LLMProfile, string) {
	t.Helper()

	created, tag := f.creates(t, "claude-code", secretID)
	if created.Ref != primary || created.SecretID != secretID || created.SecretName != "claude" ||
		created.Revision != 1 || created.State != client.LLMProfileStateNotLoaded ||
		tag != `"`+created.Id+`:1"` {
		t.Errorf("created %+v, tag %s", created, tag)
	}

	return created, tag
}

// A person makes a profile from a sign-in, looks at it, points it to another one, and
// deletes it.
func TestPersonManagesAProfile(t *testing.T) {
	t.Parallel()

	stored := start(t)
	first := stored.secrets.put("claude", secrets.ClaudeCodeOAuthToken, secrets.Unchecked)
	second := stored.secrets.put("claude-2", secrets.ClaudeCodeOAuthToken, secrets.Ready)

	created, tag := stored.createsFirst(t, first)
	stored.viewsByBoth(t, created)

	changed, next := stored.repoints(t, primary, tag, second)
	if changed.SecretID != second || changed.Revision != 2 || next == tag {
		t.Errorf("changed %+v, tag %s", changed, next)
	}

	deleted := must(stored.api.DeleteLLMProfileWithResponse(
		t.Context(), primary, &client.DeleteLLMProfileParams{IfMatch: next},
	))
	if deleted.StatusCode() != http.StatusNoContent || len(stored.lists(t, nil)) != 0 {
		t.Errorf("delete: %d", deleted.StatusCode())
	}

	if strings.Contains(stored.log.String(), madeUp) {
		t.Errorf("the value is in the log: %s", stored.log)
	}
}

func TestListFiltersBySecret(t *testing.T) {
	t.Parallel()

	stored := start(t)
	first := stored.secrets.put("claude", secrets.ClaudeCodeOAuthToken, secrets.Ready)
	second := stored.secrets.put("openai", secrets.OpenAIAPIKey, secrets.Ready)

	stored.creates(t, "claude-code", first)
	stored.creates(t, "openai-api", second)

	all := []string{"openai-api:primary", primary} // The newest comes first.
	empty := ""

	for name, test := range map[string]struct {
		secretID *string
		want     []string
	}{
		"all": {nil, all}, "an empty filter": {&empty, all}, "one": {&first, []string{primary}},
	} {
		if got := stored.lists(t, test.secretID); !slices.Equal(got, test.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
}

type refusal struct {
	method, target, tag, body string
	status                    int
	code, field               string
}

// field is the one that a refusal blames, or empty.
func field(refused *sdk.Error) string {
	if refused.Problem.Errors == nil {
		return ""
	}

	return (*refused.Problem.Errors)[0].Field
}

// refused sends a request, and compares the server's refusal.
func (f fixture) refused(t *testing.T, test refusal) {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), test.method,
		f.transport.URL()+test.target, strings.NewReader(test.body))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	for tag := range strings.SplitSeq(test.tag, "\n") {
		if tag != "" {
			request.Header.Add("If-Match", tag)
		}
	}

	answer, err := f.transport.Do(request)
	if err == nil {
		_ = answer.Body.Close()

		t.Errorf("%s %s %.100s: the server took it", test.method, test.target, test.body)

		return
	}

	got, ok := errors.AsType[*sdk.Error](err)
	if !ok {
		t.Fatal(err)

		return
	}

	if got.Status != test.status || got.Problem.Code != test.code || field(got) != test.field ||
		strings.Contains(string(got.Body), madeUp) {
		t.Errorf("%s %s %.100s: got %d %s, field %q", test.method, test.target, test.body,
			got.Status, got.Problem.Code, field(got))
	}
}

func newProfile(provider, name, secretID string) string {
	return `{"provider":"` + provider + `","name":"` + name + `","secretID":"` + secretID + `"}`
}

func patch(secretID string) string {
	return `[{"op":"replace","path":"/secretID","value":"` + secretID + `"}]`
}

func refusedProfiles(claude, openai, unknown string) []refusal {
	post := func(body string, status int, code, field string) refusal {
		return refusal{http.MethodPost, profiles, "", body, status, code, field}
	}
	bad := func(body, field string) refusal {
		return post(body, http.StatusBadRequest, invalid, field)
	}
	good := newProfile("claude-code", "other", claude)

	return []refusal{
		bad(``, ""), bad(`[]`, ""), bad(`null`, ""), bad(good+`{}`, ""),
		bad(`{"provider":"claude-code","name":"other"}`, ""),
		bad(`{"provider":"claude-code","name":"other","secretID":null}`, ""),
		bad(`{"provider":"claude-code","name":1,"secretID":"`+claude+`"}`, ""),
		bad(`{"`+madeUp+`":1,`+good[1:], ""),
		bad(`{"name":"other",`+good[1:], ""),
		bad(newProfile(strings.Repeat("a", 65), "other", claude), ""),
		bad(newProfile("claude-code", strings.Repeat("a", 257), claude), ""),
		bad(newProfile("claude-code", "other", strings.Repeat("a", 65)), ""),
		bad(newProfile("claude-code", "other", madeUp), "secretID"),
		bad(newProfile("claude-code", "Other", claude), "name"),
		{http.MethodPost, profiles + "?dryRun=true", "", good, 400, invalid, ""},
		post(good+strings.Repeat(" ", 64<<10), 413, "RequestTooLarge", ""),
		post(newProfile(madeUp, "other", claude), 422, "UnknownProvider", "provider"),
		post(newProfile("claude-code", "other", openai), 422, "SecretTypeMismatch", "secretID"),
		post(newProfile("claude-code", "other", unknown), 404, "SecretNotFound", "secretID"),
		post(newProfile("claude-code", "primary", claude), 409, "ProfileExists", ""),
	}
}

func refusedReads(claude string) []refusal {
	get := func(target string, status int, code, field string) refusal {
		return refusal{http.MethodGet, target, "", "", status, code, field}
	}

	return []refusal{
		get(profiles+"?secretid="+claude, 400, invalid, ""),
		get(profiles+"?secretID="+claude+"&x=1", 400, invalid, ""),
		get(profiles+"?secretID="+claude+"&secretID="+claude, 400, invalid, "secretID"),
		get(profiles+"?secretID=junk", 400, invalid, "secretID"),
		get(profiles+"?secretID=%zz", 400, invalid, ""),
		get(profiles+"/nope:primary", 400, invalid, ""),
		get(profiles+"/claude-code:Primary", 400, invalid, ""),
		get(profiles+"/junk", 404, "IDPrefixMismatch", ""),
		get(profiles+"/claude-code:none", 404, "ProfileNotFound", ""),
		get(profiles+"/"+models.NewID(time.Now(), [10]byte{9}), 404, "ProfileNotFound", ""),
	}
}

func refusedChanges(claude, openai, unknown, tag, stale string) []refusal {
	one := profiles + "/" + primary
	change := func(tag, body string, status int, code, field string) refusal {
		return refusal{http.MethodPatch, one, tag, body, status, code, field}
	}
	remove := func(tag string, status int, code, field string) refusal {
		return refusal{http.MethodDelete, one, tag, "", status, code, field}
	}
	bad := func(body, field string) refusal {
		return change(tag, body, http.StatusBadRequest, invalid, field)
	}
	good := patch(claude)

	refusals := make([]refusal, 0, 40)
	refusals = append(refusals,
		bad(``, ""), bad(`{}`, ""), bad(`null`, ""), bad(`[]`, ""), bad(`[null]`, ""),
		bad(`[{"op":"replace","path":"/secretID"}]`, ""),
		bad(`[{"op":"add","path":"/secretID","value":"`+claude+`"}]`, ""),
		bad(`[{"op":"replace","path":"/name","value":"`+claude+`"}]`, ""),
		bad(`[{"op":"replace","path":"/secretID","value":"a","`+madeUp+`":1}]`, ""),
		bad(good[:len(good)-1]+","+good[1:], ""),
		bad(patch(strings.Repeat("a", 65)), ""),
		bad(patch("junk"), "secretID"),
		refusal{http.MethodPatch, one + "?dryRun=true", tag, good, 400, invalid, ""},
		change(tag, good+strings.Repeat(" ", 64<<10), 413, "RequestTooLarge", ""),
		change(tag, patch(openai), 422, "SecretTypeMismatch", "secretID"),
		change(tag, patch(unknown), 404, "SecretNotFound", "secretID"),
		change(stale, good, 412, "RevisionMismatch", ""),
		refusal{http.MethodDelete, one + "?dryRun=true", tag, "", 400, invalid, ""},
		remove(stale, 412, "RevisionMismatch", ""),
	)

	for _, method := range []func(string, int, string, string) refusal{
		remove,
		func(tag string, status int, code, field string) refusal {
			return change(tag, good, status, code, field)
		},
	} {
		refusals = append(refusals, method("", 428, "PreconditionRequired", ""))
		for _, wrong := range []string{"junk", "W/" + tag, tag + "," + tag, tag + "\n" + tag} {
			refusals = append(refusals, method(wrong, 400, invalid, "If-Match"))
		}
	}

	return refusals
}

// Each refusal has its status, code, and field, quotes no value, and changes nothing.
func TestRefusals(t *testing.T) {
	t.Parallel()

	stored := start(t)
	claude := stored.secrets.put("claude", secrets.ClaudeCodeOAuthToken, secrets.Ready)
	openai := stored.secrets.put("openai", secrets.OpenAIAPIKey, secrets.Ready)
	unknown := secrets.NewID(time.Now(), [10]byte{200})

	created, tag := stored.creates(t, "claude-code", claude)
	stale := `"` + created.Id + `:7"`

	refusals := slices.Concat(refusedProfiles(claude, openai, unknown), refusedReads(claude),
		refusedChanges(claude, openai, unknown, tag, stale))
	for _, test := range refusals {
		stored.refused(t, test)
	}

	if seen := stored.views(t, primary); seen.Revision != 1 || len(stored.lists(t, nil)) != 1 {
		t.Errorf("a refusal changed something: %+v", seen)
	}
}

// A view says why the profile's secret can't be used, and it's no error.
func TestViewSaysTheState(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		state  secrets.State
		grant  error
		want   client.LLMProfileState
		reason client.LLMProfileStateReason
	}{
		{
			secrets.NeedsRotation, nil, client.LLMProfileStateNeedsRotation,
			client.LLMProfileStateReasonSecretNeedsRotation,
		},
		{
			secrets.Missing, nil, client.LLMProfileStateNeedsRotation,
			client.LLMProfileStateReasonSecretMissing,
		},
		{
			secrets.Deleted, nil, client.LLMProfileStateSecretDeleted,
			client.LLMProfileStateReasonSecretDeleted,
		},
		{
			secrets.Ready, secrets.ErrSecretStoreLocked, client.LLMProfileStateUnavailable,
			client.LLMProfileStateReasonSecretStoreLocked,
		},
		{
			secrets.Ready, secrets.ErrAuditUnavailable, client.LLMProfileStateUnavailable,
			client.LLMProfileStateReasonAuditUnavailable,
		},
	} {
		stored := start(t)
		id := stored.secrets.put("claude", secrets.ClaudeCodeOAuthToken, secrets.Ready)
		stored.creates(t, "claude-code", id)
		stored.secrets.set(id, test.state)

		if test.grant != nil {
			stored.secrets.grants = []error{test.grant}
		}

		seen := stored.views(t, primary)
		if seen.State != test.want || seen.StateReason == nil || *seen.StateReason != test.reason {
			t.Errorf("%s, %v: %+v", test.state, test.grant, seen)
		}
	}
}

// fake is a module whose views and lists answer what the test gives it.
type fake struct {
	models.ProfileManager // Nil: the test calls only these.

	get  func(ctx context.Context) error
	list error
}

func (f fake) Get(ctx context.Context, _ string, _ models.Lookup) (models.View, error) {
	var view models.View

	err := f.get(ctx)

	return view, err
}

func (f fake) List(context.Context, string, string) ([]models.View, error) { return nil, f.list }

var errStore = errors.New("the store failed")

// Each error of a module has main's status and code. The log of a failure of the server
// never has the cause, because a store can put anything into it.
func TestModuleErrors(t *testing.T) {
	t.Parallel()

	cause := fmt.Errorf("%w: row %s", errStore, madeUp)

	var options httpserver.Options

	for _, test := range []struct {
		err    error
		status int
		code   string
		logged bool
	}{
		{cause, 500, "InternalError", true},
		{secrets.ErrDatabaseUnavailable, 500, "InternalError", true},
		{secrets.ErrSecretStoreUnavailable, 503, "SecretStoreUnavailable", true},
		{context.Canceled, 503, "Cancelled", false},
		{context.DeadlineExceeded, 504, "Timeout", true},
	} {
		log := new(apitest.Log)
		_, transport := serve(t, log, fake{ProfileManager: nil, get: nil, list: test.err}, options)
		stored := fixture{api: nil, transport: transport, secrets: nil, log: log}

		stored.refused(t, refusal{
			http.MethodGet, profiles, "", "", test.status, test.code, "",
		})

		if strings.Contains(log.String(), "list LLM profiles") != test.logged ||
			strings.Contains(log.String(), madeUp) {
			t.Errorf("%v: log %q", test.err, log.String())
		}
	}
}

// A view can wait for a person at a prompt, for longer than the server gives other
// requests. A secret that changed meanwhile gets a second look.
func TestViewWaitsAndLooksAgain(t *testing.T) {
	t.Parallel()

	var (
		options httpserver.Options
		calls   int
		left    time.Duration
	)

	options.ReadTimeout, options.WriteTimeout = 200*time.Millisecond, 200*time.Millisecond
	slow := func(ctx context.Context) error {
		calls++
		if calls == 1 {
			return secrets.ErrUnusable
		}

		if deadline, set := ctx.Deadline(); set {
			left = time.Until(deadline)
		}

		select {
		case <-ctx.Done():
		case <-time.After(600 * time.Millisecond):
		}

		return ctx.Err()
	}
	api, _ := serve(t, new(apitest.Log),
		fake{ProfileManager: nil, get: slow, list: nil}, options)

	answer := must(api.GetLLMProfileWithResponse(t.Context(), primary))
	if answer.JSON200 == nil || calls != 2 || left < 30*time.Second || left > models.LoadLimit {
		t.Errorf("%d calls, %s left: %s", calls, left, answer.Body)
	}
}

// Without a server that knows its caller, as over TCP, no route answers.
func TestUnknownCallerIsRefused(t *testing.T) {
	t.Parallel()

	handler, err := server.New(server.Deps{
		Log: slog.New(slog.DiscardHandler), ProjectID: project,
		Profiles: fake{ProfileManager: nil, get: nil, list: nil},
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	open := httptest.NewServer(mux)
	t.Cleanup(open.Close)

	for _, route := range []string{
		"GET " + profiles, "POST " + profiles, "GET " + profiles + "/" + primary,
		"PATCH " + profiles + "/" + primary, "DELETE " + profiles + "/" + primary,
	} {
		method, path, _ := strings.Cut(route, " ")

		request, err := http.NewRequestWithContext(t.Context(), method, open.URL+path, nil)
		if err != nil {
			panic(err) // nilaway doesn't see that t.Fatal ends the test
		}

		answer, err := open.Client().Do(request)
		if err != nil {
			panic(err) // nilaway doesn't see that t.Fatal ends the test
		}

		body, err := io.ReadAll(answer.Body)

		err = errors.Join(err, answer.Body.Close())
		if err != nil {
			t.Fatal(err)
		}

		if answer.StatusCode != http.StatusForbidden ||
			!strings.Contains(string(body), `"NotAllowed"`) {
			t.Errorf("%s: %d %s", route, answer.StatusCode, body)
		}
	}
}

func TestNewRefusesMissingDeps(t *testing.T) {
	t.Parallel()

	log, manager := slog.New(slog.DiscardHandler), fake{ProfileManager: nil, get: nil, list: nil}

	for name, deps := range map[string]server.Deps{
		"log":      {Log: nil, Profiles: manager, ProjectID: project},
		"profiles": {Log: log, Profiles: nil, ProjectID: project},
		"project":  {Log: log, Profiles: manager, ProjectID: ""},
	} {
		made, err := server.New(deps)
		if err == nil || made != nil {
			t.Errorf("New took Deps without a %s", name)
		}
	}
}
