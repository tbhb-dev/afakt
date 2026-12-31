// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	server "go.tbhb.dev/afakt/internal/httpapi/workers"
	"go.tbhb.dev/afakt/internal/modules/audit/audittest"
	"go.tbhb.dev/afakt/internal/modules/secrets"
	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/afaktserver"
	"go.tbhb.dev/afakt/internal/platform/database/sqlite"
	"go.tbhb.dev/afakt/internal/platform/httpserver"
	"go.tbhb.dev/afakt/internal/platform/osdrivers/folders/folderstest"
	"go.tbhb.dev/afakt/internal/platform/testutil/apitest"
	"go.tbhb.dev/afakt/internal/platform/testutil/sqlitetest"
	sdk "go.tbhb.dev/afakt/sdk/go"
)

const (
	fixtureWorker = "worker_01kc000000e008000000000001"
	fixtureName   = "studio"
	fixtureRoute  = "/api/v1/workers/" + fixtureName
	fixtureTag    = `"` + fixtureWorker + `:1"`
	project       = "project_01kc000000e008000000000001"
	version       = "dev"

	// The codes of problems with a worker.
	noTag, staleTag, noWorker = "PreconditionRequired", "RevisionMismatch", "WorkerNotFound"
	badRequest                = "InvalidRequest"
)

// fixture has one worker with every field, and fails with err.
type fixture struct{ err error }

func (f fixture) List(context.Context) ([]workloads.Worker, error) {
	return []workloads.Worker{f.worker()}, f.err
}

func (f fixture) Get(_ context.Context, ref string) (workloads.Worker, error) {
	if ref != fixtureName && ref != fixtureWorker {
		return workloads.Worker{}, workloads.ErrWorkerNotFound
	}

	return f.worker(), f.err
}

// Remove takes only what the view of the fixture says.
func (f fixture) Remove(
	_ context.Context, ref, identifier string, revision uint64, force bool,
) (workloads.Removal, error) {
	var removed workloads.Removal

	removed.ID, removed.Name = identifier, fixtureName
	if force {
		removed.Lost.Total = 1
	}

	switch {
	case ref != fixtureName && ref != fixtureWorker:
		return removed, workloads.ErrWorkerNotFound
	case identifier != fixtureWorker || revision != 1:
		return removed, workloads.ErrStale
	}

	return removed, f.err
}

func (f fixture) Label(
	context.Context, string, string, uint64, []workloads.LabelChange,
) (workloads.Worker, error) {
	return f.worker(), f.err
}

// Cordon marks the fixture's worker, which is open, and answers at revision 2 if that
// changes it.
func (f fixture) Cordon(
	_ context.Context, ref, identifier string, revision uint64, unschedulable bool,
) (workloads.Worker, error) {
	switch {
	case ref != fixtureName && ref != fixtureWorker:
		return workloads.Worker{}, workloads.ErrWorkerNotFound
	case identifier != fixtureWorker || revision != 1:
		return workloads.Worker{}, workloads.ErrStale
	}

	one := f.worker()
	if unschedulable {
		one.Unschedulable, one.Revision = true, 2
	}

	return one, f.err
}

func (f fixture) worker() workloads.Worker {
	var one workloads.Worker

	one.ID, one.Name, one.Version, one.Revision = fixtureWorker, fixtureName, version, 1
	one.OS, one.Architecture, one.Hypervisor = "macos", "arm64", "vz"
	one.Capacity = workloads.WorkerResources{CPUs: 12, MemoryBytes: 64 << 30, Workloads: 1}
	one.Allocatable = workloads.WorkerResources{CPUs: 12, MemoryBytes: 56 << 30, Workloads: 1}
	one.OverheadMemoryBytes = 512 << 20
	one.UserLabels = map[string]string{"network": "home", "os": "plan9"}
	one.ReportedAt = time.Date(2026, 12, 28, 21, 14, 10, 5, time.FixedZone("", 3600))
	one.Ready = workloads.Condition{Status: "false", Reason: "VersionMismatch"}

	return one
}

// untouched fails the test if a route calls it.
type untouched struct{ t *testing.T }

func (u untouched) List(context.Context) ([]workloads.Worker, error) {
	u.reached()

	return nil, nil
}

func (u untouched) Get(context.Context, string) (workloads.Worker, error) {
	u.reached()

	var none workloads.Worker

	return none, nil
}

func (u untouched) Remove(
	context.Context, string, string, uint64, bool,
) (workloads.Removal, error) {
	u.reached()

	var none workloads.Removal

	return none, nil
}

func (u untouched) Label(
	context.Context, string, string, uint64, []workloads.LabelChange,
) (workloads.Worker, error) {
	u.reached()

	var none workloads.Worker

	return none, nil
}

func (u untouched) Cordon(
	context.Context, string, string, uint64, bool,
) (workloads.Worker, error) {
	u.reached()

	var none workloads.Worker

	return none, nil
}

func (u untouched) reached() {
	u.t.Error("a refused caller reached the table")
}

func routes(t *testing.T, directory server.Directory) *http.ServeMux {
	t.Helper()

	handler, err := server.New(server.Deps{
		Log: slog.New(slog.DiscardHandler), Workers: directory,
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	return mux
}

// owner serves the routes on a socket to the server's own user. A test that needs it
// skips on Windows. The SDK's client takes only an absolute socket path, and a test there
// has no folder whose whole path is sure to be short enough for a socket.
func owner(t *testing.T, directory server.Directory) *sdk.Client {
	t.Helper()

	// Only Windows has such a list, and [folderstest.Short] returns a relative path there.
	if folderstest.ListDecides {
		t.Skip("the SDK's client needs an absolute socket path, and a test has no short one")
	}

	var options httpserver.Options

	return apitest.Serve(t, slog.New(slog.DiscardHandler), routes(t, directory), options)
}

// answer is a status, the ETag and the body.
type answer struct {
	status    int
	tag, body string
}

// send sends a request with a body and these If-Match headers. A problem is an answer too.
func send(
	t *testing.T, through *sdk.Client, method, target, body string, tags ...string,
) answer {
	t.Helper()

	request, err := http.NewRequestWithContext(t.Context(), method, through.URL()+target,
		strings.NewReader(body))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	for _, tag := range tags {
		request.Header.Add("If-Match", tag)
	}

	response, err := through.Do(request)
	if refused, is := errors.AsType[*sdk.Error](err); is {
		return answer{refused.Status, refused.Header.Get("ETag"), string(refused.Body)}
	}

	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	defer func() { _ = response.Body.Close() }()

	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Error(err)
	}

	return answer{response.StatusCode, response.Header.Get("ETag"), string(raw)}
}

// workerRoutes are all the routes of workers, each as its method and its target.
func workerRoutes() [][2]string {
	return [][2]string{
		{http.MethodGet, "/api/v1/workers"},
		{http.MethodGet, fixtureRoute},
		{http.MethodDelete, fixtureRoute},
		{http.MethodPatch, fixtureRoute},
		{http.MethodPost, fixtureRoute + "/cordon"},
		{http.MethodPost, fixtureRoute + "/uncordon"},
	}
}

// Safety: a caller that the server doesn't know gets 403, also on a server without the
// lock, and without the lock the owner gets 503. Neither reaches the module.
func TestWorkerRoutesRefused(t *testing.T) {
	t.Parallel()

	for _, directory := range []server.Directory{nil, untouched{t}} {
		mux := routes(t, directory)

		for _, route := range workerRoutes() {
			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder,
				httptest.NewRequestWithContext(t.Context(), route[0], route[1], nil))

			if recorder.Code != http.StatusForbidden ||
				!strings.Contains(recorder.Body.String(), `"NotAllowed"`) {
				t.Errorf("%s %s by a stranger: %d %s", route[0], route[1], recorder.Code,
					recorder.Body)
			}
		}
	}

	without := owner(t, nil)

	for _, route := range workerRoutes() {
		got := send(t, without, route[0], route[1], "")
		if got.status != http.StatusServiceUnavailable ||
			!strings.Contains(got.body, `"code":"WorkersUnavailable"`) {
			t.Errorf("%s %s without the lock: %d %s", route[0], route[1], got.status, got.body)
		}
	}
}

func TestWorkerList(t *testing.T) {
	t.Parallel()

	got := send(t, owner(t, fixture{nil}), http.MethodGet, "/api/v1/workers", "")

	const want = `{"workers":[{"id":"worker_01kc000000e008000000000001",` +
		`"labels":{"architecture":"arm64","hypervisor":"vz","network":"home","os":"macos"},` +
		`"name":"studio","spec":{"unschedulable":false},"status":{` +
		`"allocatable":{"cpus":12,"memory":"56GiB","workloads":1},` +
		`"capacity":{"cpus":12,"memory":"64GiB","workloads":1},` +
		`"conditions":[{"reason":"VersionMismatch","status":"False","type":"Ready"}],` +
		`"reportedAt":"2026-12-28T20:14:10Z","version":"dev",` +
		`"workloadOverhead":{"memory":"512MiB"}}}]}`

	if got.status != http.StatusOK || !sameJSON(t, got.body, want) {
		t.Errorf("got %d %s, want %s", got.status, got.body, want)
	}
}

func sameJSON(t *testing.T, got, want string) bool {
	t.Helper()

	var left, right any

	err := errors.Join(json.Unmarshal([]byte(got), &left), json.Unmarshal([]byte(want), &right))
	if err != nil {
		t.Fatal(err)
	}

	return reflect.DeepEqual(left, right)
}

func TestWorkerView(t *testing.T) {
	t.Parallel()

	through := owner(t, fixture{nil})

	for _, ref := range []string{fixtureName, fixtureWorker} {
		got := send(t, through, http.MethodGet, "/api/v1/workers/"+ref, "")
		if got.status != http.StatusOK || got.tag != fixtureTag ||
			!strings.Contains(got.body, `"`+fixtureName+`"`) ||
			!strings.Contains(got.body, `"workloads":{"items":[],"total":0}`) {
			t.Errorf("%s: %d %q %s", ref, got.status, got.tag, got.body)
		}
	}

	got := send(t, through, http.MethodGet, "/api/v1/workers/gone", "")
	if got.status != http.StatusNotFound || !strings.Contains(got.body, `"code":"WorkerNotFound"`) {
		t.Errorf("an unknown worker: %d %s", got.status, got.body)
	}
}

// Safety: a removal needs the tag of this worker at this revision.
func TestWorkerRemoval(t *testing.T) {
	t.Parallel()

	through := owner(t, fixture{nil})

	for _, test := range []struct {
		target, code string
		status       int
		tags         []string
	}{
		{fixtureRoute, `"total":0`, http.StatusOK, []string{fixtureTag}},
		{fixtureRoute + "?force=true", `"total":1`, http.StatusOK, []string{fixtureTag}},
		{fixtureRoute + "?force=false", badRequest, http.StatusBadRequest, []string{fixtureTag}},
		{fixtureRoute, noTag, http.StatusPreconditionRequired, nil},
		{
			fixtureRoute, staleTag, http.StatusPreconditionFailed,
			[]string{`"` + fixtureWorker + `:2"`},
		},
		{"/api/v1/workers/gone", noWorker, http.StatusNotFound, []string{fixtureTag}},
		{fixtureRoute, badRequest, http.StatusBadRequest, []string{"W/" + fixtureTag}},
		{fixtureRoute, badRequest, http.StatusBadRequest, []string{fixtureTag, fixtureTag}},
		{fixtureRoute + "?dryRun=true", badRequest, http.StatusBadRequest, []string{fixtureTag}},
	} {
		got := send(t, through, http.MethodDelete, test.target, "", test.tags...)
		if got.status != test.status || !strings.Contains(got.body, test.code) {
			t.Errorf("%s %q: %d %s, want %d %s",
				test.target, test.tags, got.status, got.body, test.status, test.code)
		}
	}
}

// A removal that the server refuses names the workloads and how many there are.
func TestWorkerRemovalWithWorkloads(t *testing.T) {
	t.Parallel()

	refused := &workloads.HasWorkloadsError{Held: workloads.Held{
		Workloads: []workloads.HeldWorkload{{ID: "workload_1", Name: "build", State: "exited"}},
		Total:     1,
	}}

	got := send(t, owner(t, fixture{refused}), http.MethodDelete, fixtureRoute, "", fixtureTag)
	if got.status != http.StatusConflict ||
		!strings.Contains(got.body, `"code":"WorkerHasWorkloads"`) ||
		!strings.Contains(got.body, `"detail":"the server still has workloads on this worker, `+
			`so it removed nothing"`) ||
		!strings.Contains(got.body, `"workloads":{"items":[{"id":"workload_1","name":"build",`+
			`"state":"Exited"}],"total":1}`) {
		t.Errorf("got %d %s", got.status, got.body)
	}
}

// noGrants stands in for the secrets module, which no route here calls.
type noGrants struct{}

func (noGrants) GrantWorkload(context.Context, string, []string) (map[string]secrets.Data, error) {
	return nil, secrets.ErrNotFound
}

func (noGrants) CheckWorkloadPlaceholder(context.Context, string, string) error {
	return secrets.ErrNotAllowed
}

func (noGrants) WorkloadPlaceholder(secrets.Type) string { return "" }

// noContent stands in for the store of output, which no route here calls.
type noContent struct{ afaktserver.ContentStore }

// stored returns a client of the routes on the real module, with a worker that has
// joined and the labels network and floor, at revision 2.
func stored(t *testing.T) (*sdk.Client, string) {
	t.Helper()

	opened, err := sqlite.Open(t.Context(), sqlitetest.Path(t), afaktserver.Migrations())
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	t.Cleanup(func() { _ = opened.Close() })

	module, err := afaktserver.New(afaktserver.Deps{
		DB: opened.For("workloads"), DeploymentID: opened.DeploymentID, Secrets: noGrants{},
		Content: noContent{nil}, Project: project, Version: version,
		Audit: new(audittest.Logger), Log: slog.New(slog.DiscardHandler),
	})
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	joins := module.Joins()

	token, err := joins.CreateToken(t.Context(), "uid:test")
	if err != nil {
		t.Fatal(err)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	joined, err := joins.Join(t.Context(), workloads.Join{
		TokenID: token.ID, LastingKey: key.Public(), Name: fixtureName, Version: version,
		OS: "linux", Architecture: "amd64", Hypervisor: "",
	}, "127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}

	_, err = module.Directory().Label(t.Context(), fixtureName, joined.ID, 1,
		[]workloads.LabelChange{
			{Op: workloads.LabelAdd, Key: "network", Value: "home"},
			{Op: workloads.LabelAdd, Key: "floor", Value: "1"},
		})
	if err != nil {
		t.Fatal(err)
	}

	return owner(t, module.Directory()), `"` + joined.ID + `:2"`
}

// operations returns a patch that adds this many labels.
func operations(count int) string {
	all := make([]string, 0, count)
	for number := range count {
		all = append(all, `{"op":"add","path":"/labels/k`+strconv.Itoa(number)+`","value":""}`)
	}

	return "[" + strings.Join(all, ",") + "]"
}

const addRoom = `[{"op":"add","path":"/labels/room","value":"study"}]`

// refusedPatches are bodies that a request with the worker's tag gets 400 for, each with
// what the answer says.
func refusedPatches() map[string]string {
	const own, lacks = "belong to the worker", "lacks a label"

	return map[string]string{
		operations(65): badRequest, `[]`: badRequest, `{}`: badRequest, `null`: badRequest,
		``: badRequest, operations(63): "64 labels", // The worker has two labels.
		`[{"op":"add","path":"/labels/os","value":"plan9"}]`:          own,
		`[{"op":"remove","path":"/labels/hypervisor"}]`:               own,
		`[{"op":"replace","path":"/labels/architecture","value":""}]`: own,
		`[{"op":"remove","path":"/labels/room"}]`:                     lacks,
		`[{"op":"replace","path":"/labels/room","value":"x"}]`:        lacks,
		`[{"op":"add","path":"/labels/room","value":"a b"}]`:          own,
		`[{"op":"add","path":"/labels/room"}]`:                        badRequest,
		`[{"op":"add","path":"/labels/room","value":null}]`:           badRequest,
		`[{"op":"add","path":"/labels/room","value":1}]`:              badRequest,
		`[{"op":"remove","path":"/labels/network","value":""}]`:       badRequest,
		`[{"op":"remove","path":"/labels/network","value":null}]`:     badRequest,
		`[{"op":"move","path":"/labels/network"}]`:                    badRequest,
		`[{"op":"add","path":"/spec/unschedulable","value":"x"}]`:     badRequest,
		`[{"op":"add","path":"/labels/room","value":"x","from":""}]`:  badRequest,
	}
}

// Safety: each refusal has its status and code, and changes nothing.
func TestWorkerLabelRefusals(t *testing.T) {
	t.Parallel()

	through, tag := stored(t)

	for body, says := range refusedPatches() {
		got := send(t, through, http.MethodPatch, fixtureRoute, body, tag)
		if got.status != http.StatusBadRequest || got.tag != "" ||
			!strings.Contains(got.body, says) {
			t.Errorf("%.80s: %d %q %s", body, got.status, got.tag, got.body)
		}
	}

	large := send(t, through, http.MethodPatch, fixtureRoute, strings.Repeat(" ", 64<<10+1), tag)
	if large.status != http.StatusRequestEntityTooLarge ||
		!strings.Contains(large.body, "RequestTooLarge") {
		t.Errorf("too large: %d %s", large.status, large.body)
	}

	if got := send(t, through, http.MethodGet, fixtureRoute, ""); got.tag != tag {
		t.Errorf("a refusal changed the worker: %s", got.tag)
	}
}

// A whole patch on the labels of people changes them.
func TestWorkerLabelChanges(t *testing.T) {
	t.Parallel()

	for body, says := range map[string]string{
		addRoom: `"room":"study"`,
		`[{"op":"remove","path":"/labels/network"}]`:             `"architecture"`,
		`[{"op":"replace","path":"/labels/network","value":""}]`: `"network":""`,
		operations(62): `"k61":""`, // The worker has two labels, so 62 more make 64.
	} {
		through, tag := stored(t)

		got := send(t, through, http.MethodPatch, fixtureRoute, body, tag)
		if got.status != http.StatusOK || got.tag != strings.Replace(tag, `:2"`, `:3"`, 1) ||
			!strings.Contains(got.body, says) {
			t.Errorf("%.80s: %d %q %s", body, got.status, got.tag, got.body)
		}
	}
}

// Safety: a patch needs the tag of this worker at this revision, and a server that
// can answer.
func TestWorkerLabelTarget(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		target, code string
		status       int
		fails        error
		tags         []string
	}{
		{fixtureRoute + "?dryRun=true", badRequest, 400, nil, []string{fixtureTag}},
		{fixtureRoute, noTag, 428, nil, nil},
		{fixtureRoute, staleTag, 412, workloads.ErrStale, []string{`"` + fixtureWorker + `:2"`}},
		{fixtureRoute, badRequest, 400, nil, []string{"W/" + fixtureTag}},
		{fixtureRoute, badRequest, 400, nil, []string{fixtureTag, fixtureTag}},
		{
			"/api/v1/workers/gone", noWorker, 404, workloads.ErrWorkerNotFound,
			[]string{fixtureTag},
		},
		{fixtureRoute, "InternalError", 500, io.ErrClosedPipe, []string{fixtureTag}},
	} {
		got := send(t, owner(t, fixture{test.fails}), http.MethodPatch, test.target, addRoom,
			test.tags...)
		if got.status != test.status || got.tag != "" || !strings.Contains(got.body, test.code) {
			t.Errorf("%s %q: %d %q %s", test.target, test.tags, got.status, got.tag, got.body)
		}
	}
}

// Safety: cordon and uncordon take no body, need the tag of this worker at this
// revision, and answer with the worker and its tag.
func TestWorkerCordonStatuses(t *testing.T) {
	t.Parallel()

	const (
		closed = `"spec":{"unschedulable":true}`
		open   = `"spec":{"unschedulable":false}`
		next   = `"` + fixtureWorker + `:2"`
	)

	for action, shows := range map[string][2]string{
		"cordon": {closed, next}, "uncordon": {open, fixtureTag},
	} {
		route := fixtureRoute + "/" + action

		for _, test := range []struct {
			target, body, says, tag string
			status                  int
			fails                   error
			match                   []string
		}{
			{route, "", shows[0], shows[1], 200, nil, []string{fixtureTag}},
			{route, "{}", badRequest, "", 400, nil, []string{fixtureTag}},
			{route, " ", badRequest, "", 400, nil, []string{fixtureTag}},
			{route + "?dryRun=true", "", badRequest, "", 400, nil, []string{fixtureTag}},
			{route, "", noTag, "", 428, nil, nil},
			{route, "", staleTag, "", 412, nil, []string{next}},
			{route, "", badRequest, "", 400, nil, []string{fixtureTag, fixtureTag}},
			{"/api/v1/workers/gone/" + action, "", noWorker, "", 404, nil, []string{fixtureTag}},
			{route, "", "InternalError", "", 500, io.ErrClosedPipe, []string{fixtureTag}},
		} {
			got := send(t, owner(t, fixture{test.fails}), http.MethodPost, test.target,
				test.body, test.match...)
			if got.status != test.status || got.tag != test.tag ||
				!strings.Contains(got.body, test.says) {
				t.Errorf("%s %q %q: %d %q %s", test.target, test.body, test.match,
					got.status, got.tag, got.body)
			}
		}
	}
}
