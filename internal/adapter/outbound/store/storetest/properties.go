// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/domain/port"
	"go.tbhb.dev/afakt/internal/domain/secret"
	"go.tbhb.dev/afakt/internal/domain/typeid"
	"go.tbhb.dev/afakt/internal/domain/workload"
	"go.tbhb.dev/afakt/internal/support/idbytes"
)

// PropertyStore has the calls that Properties compares with its models.
type PropertyStore interface {
	WorkloadStore
	OutboxStore
	port.SecretStore
}

type actions = map[string]func(*rapid.T)

// Properties draws calls and compares each answer with a model in memory. Both
// databases have to match the same models, so they give the same answers. The
// database is new, and both stores reach it.
func Properties(t *testing.T, store, writer PropertyStore, database *sql.DB, postgres bool) {
	t.Helper()

	shared := world{stores: []PropertyStore{store, writer}, database: database, postgres: postgres}
	workspace := workload.NewWorkspaceID(time.Now(), idbytes.New())
	key, err := typeid.UUID("workspace", workspace)
	must(t, err)

	if !postgres {
		key = workspace
	}

	execute(t, database, `INSERT INTO workspaces (id,project_id,disk_key_id,spec_document)
		SELECT $1,id,'key','{}' FROM projects`, key)

	for name, start := range map[string]func() actions{
		"secrets":   func() actions { return secretActions(shared) },
		"workloads": func() actions { return workloadActions(shared, "", workspace) },
		"outbox":    func() actions { return outboxActions(shared) },
	} {
		t.Run(name, func(t *testing.T) {
			rapid.Check(t, func(run *rapid.T) {
				_, err := database.ExecContext(run.Context(),
					"DELETE FROM outbox_messages; DELETE FROM workloads; DELETE FROM secrets")
				expect(run, "clear", err, nil)
				run.Repeat(start())
			})
		})
	}
}

// world is one database, and the stores that reach it.
type world struct {
	stores   []PropertyStore
	database *sql.DB
	postgres bool
}

// store draws who makes the next call.
//
//nolint:ireturn // The models call the contract.
func (w world) store(run *rapid.T) PropertyStore { return *pick(run, "store", w.stores) }

// pick draws one of the items, or another action if there are none yet.
func pick[T any](run *rapid.T, label string, items []T) *T {
	if len(items) == 0 {
		run.Skip("nothing to pick yet")
	}

	return &items[rapid.IntRange(0, len(items)-1).Draw(run, label)]
}

// pickRead draws what the caller read: the last item three times in four, and
// otherwise any.
func pickRead[T any](run *rapid.T, history []T) *T {
	if len(history) > 0 && rapid.SampledFrom([]bool{true, true, true, false}).Draw(run, "current") {
		return last(history)
	}

	return pick(run, "read", history)
}

func last[T any](items []T) *T { return &items[len(items)-1] }

// expect compares errors.
func expect(run *rapid.T, call string, got, want error) {
	expectSame(run, call, errors.Is(got, want), got, want)
}

// expectSame fails with a message that stays the same, because rapid shrinks a case
// only while it does. What varies goes to the log.
func expectSame(run *rapid.T, call string, same bool, got, want any) {
	if !same {
		run.Logf("%s: got %+v, want %+v", call, got, want)
		run.Fatalf("%s: wrong answer", call)
	}
}

// secretModel has each secret as it was after each write.
type secretModel struct {
	world

	secrets [][]secret.Secret
}

// A write with an old version or revision changes nothing, a deleted secret
// never comes back, and each read shows exactly the writes that succeeded.
func secretActions(shared world) actions {
	model := secretModel{world: shared, secrets: nil}

	return actions{
		"insert": model.insert, "read": model.read, "list": model.list,
		"move": model.move, "set state": model.setState,
	}
}

// live returns the secrets that aren't deleted.
func (m *secretModel) live() []secret.Secret {
	var live []secret.Secret

	for _, history := range m.secrets {
		if last(history).State != secret.Deleted {
			live = append(live, *last(history))
		}
	}

	return live
}

func (m *secretModel) insert(run *rapid.T) {
	var record secret.Secret

	record.ID, record.ProjectID = secret.NewID(time.Now(), idbytes.New()), defaultProject
	record.Name = rapid.SampledFrom([]string{"a", "a-b", "ab", "a0"}).Draw(run, "name")
	record.Type, record.Revision = secret.CodexLogin, 1
	record.Value = secretValue(run, 1, secret.Unchecked, secret.Ready)

	var want error

	taken := func(other secret.Secret) bool { return other.Name == record.Name }
	if slices.ContainsFunc(m.live(), taken) {
		want = secret.ErrNameTaken
	} else {
		m.secrets = append(m.secrets, []secret.Secret{record})
	}

	expect(run, "insert", m.store(run).InsertSecret(run.Context(), record), want)
}

func (m *secretModel) read(run *rapid.T) {
	want := *last(*pick(run, "secret", m.secrets))
	got, err := m.store(run).ReadSecret(run.Context(), want.ID)
	expect(run, "read", err, nil)
	expectSame(run, "read", sameSecret(got, want), got, want)
}

// The names come in the order of their bytes, whatever the database's collation:
// en_US.UTF-8 has a0 before a-b.
func (m *secretModel) list(run *rapid.T) {
	want := m.live()
	got, err := m.store(run).ListSecrets(run.Context())
	expect(run, "list", err, nil)

	slices.SortFunc(want, func(a, b secret.Secret) int { return strings.Compare(a.Name, b.Name) })
	expectSame(run, "list", slices.EqualFunc(got, want, sameSecret), got, want)
}

func (m *secretModel) move(run *rapid.T) {
	history := pick(run, "secret", m.secrets)
	next, from := *last(*history), pickRead(run, *history).Version
	version := from + rapid.SampledFrom([]uint64{1, 2, 0}).Draw(run, "newer by")
	value := secretValue(run, version, secret.Ready, secret.Unchecked, secret.Missing)

	var want error

	switch {
	case version == from || value.State == secret.Missing:
		want = secret.ErrTransition
	case next.State == secret.Deleted || next.Version != from:
		want = secret.ErrStale
	default:
		next.Value, next.StateReason, next.Revision = value, "", next.Revision+1
		*history = append(*history, next)
	}

	expect(run, "move", m.store(run).MoveSecretVersion(run.Context(), next.ID, from, value), want)
}

func (m *secretModel) setState(run *rapid.T) {
	history := pick(run, "secret", m.secrets)
	next, read := *last(*history), *pickRead(run, *history)
	state := rapid.SampledFrom([]secret.State{
		secret.Ready, secret.NeedsRotation, secret.Missing, secret.Deleted, secret.Unchecked,
	}).Draw(run, "state")
	reason := rapid.SampledFrom([]string{"", "cleanup-pending"}).Draw(run, "reason")
	want := secret.CheckTransition(read.State, state)

	switch {
	case want != nil:
	case next.Revision != read.Revision:
		want = secret.ErrStale
	default:
		next.State, next.StateReason, next.Revision = state, reason, next.Revision+1
		*history = append(*history, next)
	}

	expect(run, "set state", m.store(run).SetSecretState(run.Context(), read, state, reason), want)
}

func secretValue(run *rapid.T, version uint64, states ...secret.State) secret.Value {
	var value secret.Value

	value.Version, value.Expiry = version, secret.ExpiryUnknown
	value.State = rapid.SampledFrom(states).Draw(run, "state")

	if rapid.Bool().Draw(run, "expires") {
		value.ExpiresAt = time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)
		value.Expiry = secret.ExpiryExact
	}

	return value
}

// workloadModel has each workload as it was after each write.
type workloadModel struct {
	world

	workspaces []string
	workloads  [][]workload.Resource
}

// An old owner or state changes nothing, a workload that ended never changes
// again, and a workspace has one live workload at most.
func workloadActions(shared world, workspaces ...string) actions {
	model := workloadModel{world: shared, workspaces: workspaces, workloads: nil}

	return actions{"insert": model.insert, "read": model.read, "update": model.update}
}

func (m *workloadModel) insert(run *rapid.T) {
	record := newResource(*pick(run, "workspace", m.workspaces))
	taken := slices.ContainsFunc(m.workloads, func(other []workload.Resource) bool {
		live := last(other).Workload

		return live.WorkspaceID != "" && live.WorkspaceID == record.Workload.WorkspaceID &&
			!ended(live)
	})

	err := m.store(run).InsertWorkload(run.Context(), record)
	expectSame(run, "insert", (err != nil) == taken, err, taken)

	if !taken {
		m.workloads = append(m.workloads, []workload.Resource{record})
	}
}

func (m *workloadModel) read(run *rapid.T) {
	want := *last(*pick(run, "workload", m.workloads))
	got, err := m.store(run).ReadWorkload(run.Context(), want.Workload.ID)
	expect(run, "read", err, nil)
	expectSame(run, "read", reflect.DeepEqual(got, want), got, want)
}

func (m *workloadModel) update(run *rapid.T) {
	history := pick(run, "workload", m.workloads)
	record, read := *last(*history), pickRead(run, *history).Workload
	now, next, generation := &record.Workload, read.State, read.Generation+1

	var want error

	// One in four is an adoption: the same state with the next generation.
	if !rapid.SampledFrom([]bool{false, false, false, true}).Draw(run, "adopts") {
		// Rapid draws the first states most often.
		states := append([]workload.State{workload.Lost}, workload.States()...)
		next = rapid.SampledFrom(states).Draw(run, "next")
		generation = read.Generation + rapid.SampledFrom([]uint64{0, 1, 2}).Draw(run, "generations")
	}

	if next != read.State || generation == read.Generation {
		_, want = read.Transition(next, generation)
	}

	current := now.State == read.State && now.Generation == read.Generation

	switch {
	case want != nil:
	case !current || ended(*now) || generation > now.Generation+1:
		want = workload.ErrStaleGeneration
	default:
		now.State, now.Generation, record.Revision = next, generation, record.Revision+1
		*history = append(*history, record)
	}

	err := m.store(run).
		UpdateWorkloadState(run.Context(), read.Owner(), read.State, next, generation)
	expect(run, "update", err, want)
}

func ended(record workload.Workload) bool {
	return record.State == workload.WorkloadTerminated || record.State == workload.Lost
}

func newResource(workspace string) workload.Resource {
	var spec workload.WorkloadSpec

	spec.ImageRef, spec.Labels = "image", map[string]string{"b": "<é>", "a": ""}

	return workload.Resource{
		Workload: workload.NewWorkload(
			workload.NewID(time.Now(), idbytes.New()),
			workspace,
			spec,
			1,
		),
		ProjectID: defaultProject,
		Type:      "agent",
		Revision:  1,
	}
}

// modelMessage is a message with its claims, and the second in which it was
// written or last claimed.
type modelMessage struct {
	workload.OutboxMessage

	claims    []workload.OutboxClaim
	touched   int
	published bool
}

// held reports whether the last claim still keeps others away.
func (m *modelMessage) held(clock int) bool { return len(m.claims) > 0 && clock-m.touched < 60 }

// outboxModel has a clock that counts the seconds of each wait.
type outboxModel struct {
	world

	messages []*modelMessage
	clock    int
}

// A message exists exactly if its change does, and it's offered to one publisher at
// a time, the longest-waiting first, until one marks it within a minute of its claim.
func outboxActions(shared world) actions {
	model := outboxModel{world: shared, messages: nil, clock: 0}

	return actions{
		"write": model.write, "claim": model.claim, "finish": model.finish, "wait": model.wait,
	}
}

func (m *outboxModel) write(run *rapid.T) {
	var message modelMessage

	record := newResource("")
	message.ID, message.touched = typeid.New("outbox_message", time.Now(), idbytes.New()), m.clock
	message.Subject = "afakt.events.project.workload." + record.Workload.ID
	message.EventDocument = `{"text":"<é>", "revision":1}`

	fault := rapid.SampledFrom([]string{"", "change", "message"}).Draw(run, "fault")
	if fault == "message" {
		message.Subject = "*"
	}

	change := func(writes records.OutboxTx) error {
		expect(run, "insert the change", writes.InsertWorkload(run.Context(), record), nil)

		if fault == "change" {
			return workload.ErrStopped
		}

		return nil
	}
	err := m.store(run).WithOutbox(run.Context(), message.OutboxMessage, change)
	expectSame(run, "write", (err == nil) == (fault == ""), err, fault)

	_, err = m.store(run).ReadWorkload(run.Context(), record.Workload.ID)
	expectSame(run, "read the change", (err == nil) == (fault == ""), err, fault)

	if fault == "" {
		m.messages = append(m.messages, &message)
	}
}

func (m *outboxModel) claim(run *rapid.T) {
	waiting := slices.DeleteFunc(slices.Clone(m.messages), func(message *modelMessage) bool {
		return message.published || message.held(m.clock)
	})
	limit := rapid.SampledFrom([]int{1, 2, 3}).Draw(run, "limit")
	got, err := m.store(run).ClaimOutbox(run.Context(), limit)
	expect(run, "claim", err, nil)

	count := min(limit, len(waiting))
	expectSame(run, "claim", len(got) == count, got, count)

	latest := 0

	for _, claim := range got {
		index := slices.IndexFunc(waiting, func(o *modelMessage) bool { return o.ID == claim.ID })
		expectSame(run, "claim", index >= 0, claim, "a message that waits")

		message := waiting[index]
		same := sameJSON(claim.EventDocument, message.EventDocument)
		expectSame(run, "claim", same && claim.Subject == message.Subject, claim, message)

		waiting = slices.Delete(waiting, index, index+1)
		latest = max(latest, message.touched)
		message.claims, message.touched = append(message.claims, claim), m.clock
	}

	for _, message := range waiting {
		expectSame(run, "claim the longest-waiting", message.touched >= latest, got, message)
	}
}

func (m *outboxModel) finish(run *rapid.T) {
	message := *pick(run, "message", m.messages)
	claim, want := *pickRead(run, message.claims), workload.ErrOutboxClaimLost

	if !message.published && message.held(m.clock) && claim == *last(message.claims) {
		want, message.published = nil, true
	}

	expect(run, "finish", m.store(run).FinishOutbox(run.Context(), claim), want)
}

// Two of the short waits end 18 seconds before a claim does, so that a slow
// machine doesn't matter. The time of a claim is its token, so that moves, too.
func (m *outboxModel) wait(run *rapid.T) {
	seconds := rapid.SampledFrom([]int{21, 61}).Draw(run, "seconds")
	shift := fmt.Sprintf("-%d seconds", seconds)
	expect(run, "wait", ageOutbox(run.Context(), m.database, m.postgres, shift), nil)

	m.clock += seconds

	for _, message := range m.messages {
		if len(message.claims) > 0 {
			err := renewToken(run.Context(), m.database, last(message.claims))
			expect(run, "move the token", err, nil)
		}
	}
}

// sameJSON compares values, because PostgreSQL keeps neither spaces nor order.
func sameJSON(first, second string) bool {
	var one, two any

	err := errors.Join(json.Unmarshal([]byte(first), &one), json.Unmarshal([]byte(second), &two))

	return err == nil && reflect.DeepEqual(one, two)
}
