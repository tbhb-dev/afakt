// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/agents"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/adapters/launchrecords"
	"go.tbhb.dev/afakt/internal/modules/agents/internal/app"
	"go.tbhb.dev/afakt/internal/modules/models"
	"go.tbhb.dev/afakt/internal/modules/workloads"
)

const (
	project = "project_01kc000000e008000000000001"
	profile = "claude-code:primary"
)

var (
	errOutside = errors.New("no answer")
	errStore   = errors.New("the database is busy")
	errFirst   = errors.New("the first workflow didn't start")
	errThird   = errors.New("the third workflow didn't start")
)

// memory is a store that holds the launches of one test.
type memory struct {
	records map[string]agents.LaunchRecord
	tasks   []agents.Task
	keys    map[string]agents.SubmitReplay
	listErr error
}

func newMemory(records ...agents.LaunchRecord) *memory {
	store := &memory{
		records: map[string]agents.LaunchRecord{}, tasks: nil,
		keys: map[string]agents.SubmitReplay{}, listErr: nil,
	}
	for _, record := range records {
		store.records[record.Launch.LaunchID] = record
	}

	return store
}

func (*memory) InTx(ctx context.Context, work func(context.Context) error) error {
	return work(ctx)
}

func (m *memory) InsertTask(_ context.Context, task agents.Task) error {
	m.tasks = append(m.tasks, task)

	return nil
}

func (m *memory) InsertSubmitKey(_ context.Context, replay agents.SubmitReplay) (bool, error) {
	_, exists := m.keys[replay.Key]
	if !exists {
		m.keys[replay.Key] = replay
	}

	return !exists, nil
}

func (m *memory) GetSubmitKey(
	_ context.Context, _, _, key string, _ time.Time,
) (agents.SubmitReplay, error) {
	if replay, ok := m.keys[key]; ok {
		return replay, nil
	}

	return agents.SubmitReplay{}, agents.ErrSubmitKeyNotFound
}

func (*memory) EndTask(context.Context, agents.TaskEnd) (bool, error) { return true, nil }

func (m *memory) InsertLaunch(_ context.Context, record agents.LaunchRecord) error {
	m.records[record.Launch.LaunchID] = record

	return nil
}

func (m *memory) GetLaunch(_ context.Context, _, launchID string) (agents.LaunchRecord, error) {
	record, found := m.records[launchID]
	if !found {
		return record, agents.ErrLaunchNotFound
	}

	return record, nil
}

func (m *memory) SetLaunchWorkload(
	_ context.Context, launchID, workloadID, instanceID string,
) error {
	record := m.records[launchID]
	record.WorkloadID, record.InstanceID = workloadID, instanceID
	m.records[launchID] = record

	return nil
}

func (m *memory) EndLaunch(_ context.Context, result agents.Result) (bool, error) {
	record := m.records[result.LaunchID]
	ended := !record.Ended()

	if ended {
		record.Result = result
		m.records[result.LaunchID] = record
	}

	return ended, nil
}

func (m *memory) UnendedLaunches(context.Context, string) ([]string, error) {
	var unended []string

	for launchID, record := range m.records {
		if !record.Ended() {
			unended = append(unended, launchID)
		}
	}

	slices.Sort(unended)

	return unended, m.listErr
}

// profiles answers each lookup in the same way, and counts them.
type profiles struct {
	state models.State
	err   error
	reads int
}

func (p *profiles) Get(context.Context, string, models.Lookup) (models.View, error) {
	p.reads++

	var view models.View

	view.State = p.state

	return view, p.err
}

// workflows keeps what it was asked to start, and fails for the launches in broken.
type workflows struct {
	startErr        error
	broken          map[string]error
	started, ensure []string
}

func (w *workflows) Start(_ context.Context, launchID string) error {
	w.started = append(w.started, launchID)

	return w.startErr
}

func (w *workflows) Ensure(_ context.Context, launchID string) error {
	w.ensure = append(w.ensure, launchID)

	return w.broken[launchID]
}

func asked() agents.Launch {
	return agents.Launch{
		LaunchID: "", Harness: agents.Claude, LLMProfile: profile,
		ImageDigest: "sha256:" + strings.Repeat("a", 64), Prompt: "Reply", TimeLimitSeconds: 0,
	}
}

func service(store *memory, found *profiles, temporal *workflows) app.Service {
	return app.Service{
		ProjectID: project, Store: store, Profiles: found, Workflows: temporal, Records: records(),
		Patches: nil,
	}
}

// records writes only log lines, to nowhere.
func records() *launchrecords.Records {
	return launchrecords.New(nil, slog.New(slog.DiscardHandler))
}

// refused submits a launch that the service has to refuse, and checks that nothing was
// recorded or started.
func refused(t *testing.T, launch agents.Launch, found *profiles, want error) {
	t.Helper()

	store, temporal := newMemory(), new(workflows)

	var none agents.Submitted

	ids, err := service(store, found, temporal).Submit(t.Context(), launch, agents.SubmitKey{})
	if ids != none || !errors.Is(err, want) || len(store.records) != 0 ||
		len(store.tasks) != 0 || len(temporal.started) != 0 {
		t.Errorf("want %v: %v, %v, %d records, %d starts",
			want, ids, err, len(store.records), len(temporal.started))
	}
}

// Safety: a launch with a workspace that can't work is refused, before anything reads its
// profile.
func TestSubmitWorkspace(t *testing.T) {
	t.Parallel()

	launch := asked()
	launch.Workspace = &workloads.JobWorkspace{Git: &workloads.JobGit{
		Repository: "http://example.test/widgets.git", Ref: "", Branch: "", CreateBranch: false,
	}}
	found := &profiles{state: models.StateReady, err: nil, reads: 0}

	refused(t, launch, found, agents.ErrInvalidLaunch)

	if found.reads != 0 {
		t.Errorf("%d reads of the profile", found.reads)
	}
}

// Safety: a launch whose profile isn't ready, or isn't found, never starts.
func TestSubmitProfile(t *testing.T) {
	t.Parallel()

	for _, state := range []models.State{
		models.StateNotLoaded, models.StateUnavailable, models.StateNeedsRotation,
		models.StateSecretDeleted, "",
	} {
		refused(t, asked(), &profiles{state: state, err: nil, reads: 0}, models.ErrNotReady)
	}

	for _, lookup := range []error{models.ErrNotFound, errOutside} {
		refused(t, asked(), &profiles{state: models.StateReady, err: lookup, reads: 0}, lookup)
	}
}

// checkTask checks that the store has one task, with the IDs that the caller got.
func checkTask(t *testing.T, store *memory, ids agents.Submitted) {
	t.Helper()

	if len(store.tasks) != 1 || store.tasks[0].AgentID != ids.AgentID ||
		store.tasks[0].LaunchID != ids.LaunchID {
		t.Errorf("tasks %+v", store.tasks)
	}
}

// The caller needs the IDs also when Temporal doesn't acknowledge the launch, because it's
// recorded, and a sweep starts it.
func TestSubmitUnacknowledged(t *testing.T) {
	t.Parallel()

	store := newMemory()
	temporal := &workflows{startErr: errOutside, broken: nil, started: nil, ensure: nil}
	ready := &profiles{state: models.StateReady, err: nil, reads: 0}
	launches := service(store, ready, temporal)

	ids, err := launches.Submit(t.Context(), asked(), agents.SubmitKey{})
	launchID := ids.LaunchID

	if launchID == "" || !errors.Is(err, agents.ErrLaunchUnacknowledged) ||
		!errors.Is(err, errOutside) {
		t.Fatalf("%v, %v", ids, err)
	}

	checkTask(t, store, ids)

	if record := store.records[launchID]; record.Ended() || record.Launch.LaunchID != launchID ||
		record.Launch.TimeLimitSeconds != agents.DefaultTimeLimit {
		t.Errorf("record %+v", record)
	}

	err = launches.Sweep(t.Context())
	if err != nil || !slices.Equal(temporal.ensure, []string{launchID}) {
		t.Errorf("sweep: %v, %q", err, temporal.ensure)
	}
}

// Liveness: a launch whose workflow a sweep can't start doesn't keep the others waiting,
// and the sweep returns each failure.
func TestSweepFailures(t *testing.T) {
	t.Parallel()

	ids := []string{"agent_launch_a", "agent_launch_b", "agent_launch_c", "agent_launch_d"}

	records := make([]agents.LaunchRecord, 0, len(ids))

	for _, id := range ids {
		var record agents.LaunchRecord

		record.Launch.LaunchID = id
		records = append(records, record)
	}

	temporal := &workflows{
		startErr: nil, broken: map[string]error{ids[0]: errFirst, ids[2]: errThird},
		started: nil, ensure: nil,
	}
	store := newMemory(records...)

	err := service(store, nil, temporal).Sweep(t.Context())
	if !errors.Is(err, errFirst) || !errors.Is(err, errThird) ||
		!slices.Equal(temporal.ensure, ids) {
		t.Errorf("%v after %q", err, temporal.ensure)
	}

	store.listErr, temporal.ensure = errStore, nil

	err = service(store, nil, temporal).Sweep(t.Context())
	if !errors.Is(err, errStore) || len(temporal.ensure) != 0 {
		t.Errorf("%v after %q", err, temporal.ensure)
	}
}

func TestSubmitKey(t *testing.T) {
	t.Parallel()

	store, temporal := newMemory(), new(workflows)
	found := &profiles{state: models.StateReady, err: nil, reads: 0}
	svc, key := service(store, found, temporal), agents.SubmitKey{Caller: "uid:1", Key: "k1"}
	ids, err := svc.Submit(t.Context(), asked(), key)
	again, againErr := svc.Submit(t.Context(), asked(), key)
	other := asked()
	other.HarnessSettings.AllowedCommands = []agents.AllowedCommand{}
	_, conflictErr := svc.Submit(t.Context(), other, key)

	if err != nil || againErr != nil || again != ids || found.reads != 1 ||
		len(temporal.started) != 1 || !errors.Is(conflictErr, agents.ErrIdempotencyConflict) {
		t.Fatalf("%+v/%+v err=%v/%v/%v", ids, again, err, againErr, conflictErr)
	}
}
