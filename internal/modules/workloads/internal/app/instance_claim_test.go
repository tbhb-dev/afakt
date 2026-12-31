// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app_test

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/app"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

const (
	projectID = "project"
	jobType   = "job"
)

// oneInstance is a worker w in run 2 with the reserved instance s of the workload a,
// and another worker x.
func oneInstance() *memory {
	store := newMemory()
	store.addWorker("w", 2)
	store.addWorker("x", 2)
	store.reserve("a", "s", "w")

	return store
}

func holder() workloads.Claim {
	return workloads.Claim{InstanceID: "s", WorkerID: "w", Run: 2, Reservation: 1}
}

func claims(store *memory) app.Claims { return app.NewClaims(app.Deps{Store: store}) }

func exited(code int) workloads.Result {
	var result workloads.Result

	result.ExitCode = &code
	result.StartedAt, result.FinishedAt = time.Unix(1, 0), time.Unix(2, 0)

	return result
}

// A claim gives the instance to its worker, moves its workload on, and every
// repetition gets the same receipt.
func TestClaim(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		store := oneInstance()
		instance := store.instances["s"]
		instance.ActiveDeadline = time.Hour
		instance.Command = `["claude","--print"]`
		parent := store.workloads["a"]
		parent.Spec = `{"llmProfile":"claude-code:primary"}`
		store.workloads["a"] = parent
		store.instances["s"] = instance

		want := workloads.Receipt{
			Control:    1,
			Run:        2,
			ClaimedAt:  time.Now(),
			Deadline:   time.Now().Add(time.Hour),
			ExpiresAt:  time.Time{},
			Stopped:    false,
			Command:    []string{"claude", "--print"},
			LLMProfile: "claude-code:primary",
			Workspace:  nil,

			StdinContent: nil,
		}
		wantReceipt(t, store, want)

		parent = store.workloads["a"]
		if parent.State != workloads.WorkloadProvisioning || parent.WorkerID != "w" ||
			!parent.FirstClaimedAt.Equal(time.Now()) {
			t.Errorf("the workload is %+v", parent)
		}

		time.Sleep(time.Minute)
		wantReceipt(t, store, want)
		assertInOrder(t, store)
	})
}

// Safety: a later claim of a workload doesn't extend its time to live.
func TestClaimKeepsExpiry(t *testing.T) {
	t.Parallel()

	store := oneInstance()
	parent := store.workloads["a"]
	first := time.Now().Add(-time.Hour)
	parent.TTL, parent.FirstClaimedAt = 24*time.Hour, first
	store.workloads["a"] = parent

	got, err := claims(store).Claim(t.Context(), holder())
	if err != nil || !got.Receipt.ExpiresAt.Equal(first.Add(24*time.Hour)) {
		t.Errorf("first claimed at %s, expires at %s: %v", first, got.Receipt.ExpiresAt, err)
	}
}

// wantReceipt claims the instance, which has to give this receipt.
func wantReceipt(t *testing.T, store *memory, want workloads.Receipt) {
	t.Helper()

	got, err := claims(store).Claim(t.Context(), holder())
	if err != nil || got.Ended != nil || !reflect.DeepEqual(got.Receipt, want) {
		t.Errorf("claimed %+v, %v, want %+v", got, err, want)
	}
}

func assertInOrder(t *testing.T, store *memory) {
	t.Helper()

	if len(store.broken) != 0 {
		t.Error(store.broken)
	}
}

// A repeated claim has the stop that has come since, and after the end it gets
// the disposition.
func TestClaimRepeated(t *testing.T) {
	t.Parallel()

	store := oneInstance()
	ctx := t.Context()

	first, err := claims(store).Claim(ctx, holder())
	if err != nil {
		t.Fatal(err)
	}

	err = reportService(store).StopInstance(ctx, projectID, "a", "s", time.Second)
	if err != nil {
		t.Fatal(err)
	}

	want := first.Receipt
	want.Stopped = true
	wantReceipt(t, store, want)

	end := workloads.EndReport{Claim: holder(), Result: exited(0), CreationMarker: true}

	err = claims(store).ConfirmEnd(ctx, end)
	if err != nil {
		t.Fatal(err)
	}

	ended, err := claims(store).Claim(ctx, holder())
	if err != nil || ended.Ended == nil ||
		*ended.Ended != (workloads.Disposition{Outcome: workloads.ResultSucceeded, Reason: ""}) {
		t.Errorf("after the end %+v, %v", ended, err)
	}

	assertInOrder(t, store)
}

// refused is a claim that the server takes nothing from.
type refused struct {
	name   string
	change func(*memory, *workloads.Claim)
	want   error
}

// senderRefusals are claims of a sender that doesn't hold the instance.
func senderRefusals() []refused {
	return []refused{
		{
			"an unknown worker",
			func(_ *memory, c *workloads.Claim) { c.WorkerID = "y" },
			workloads.ErrClaimRefused,
		},
		{
			"another worker",
			func(_ *memory, c *workloads.Claim) { c.WorkerID = "x" },
			workloads.ErrWorkloadNotFound,
		},
		{
			"an older run",
			func(_ *memory, c *workloads.Claim) { c.Run = 1 },
			workloads.ErrRunSuperseded,
		},
		{
			"an unsaved run",
			func(_ *memory, c *workloads.Claim) { c.Run = 3 },
			workloads.ErrClaimRefused,
		},
		{
			"another reservation",
			func(_ *memory, c *workloads.Claim) { c.Reservation = 2 },
			workloads.ErrClaimRefused,
		},
		{
			"an unknown instance",
			func(_ *memory, c *workloads.Claim) { c.InstanceID = "t" },
			workloads.ErrWorkloadNotFound,
		},
	}
}

// stateRefusals are claims that the state of the server or of its store refuses.
func stateRefusals() []refused {
	edit := func(store *memory, change func(*workloads.WorkloadRecord)) {
		record := store.workloads["a"]
		change(&record)
		store.workloads["a"] = record
	}

	return []refused{
		{"a removed worker", func(m *memory, _ *workloads.Claim) {
			row := m.rows["w"]
			row.Removed = true
			m.rows["w"] = row
		}, workloads.ErrClaimRefused},
		{"a terminating workload", func(m *memory, _ *workloads.Claim) {
			edit(m, func(r *workloads.WorkloadRecord) { r.State = workloads.WorkloadTerminating })
		}, workloads.ErrClaimRefused},
		{"a requested termination", func(m *memory, _ *workloads.Claim) {
			edit(
				m,
				func(r *workloads.WorkloadRecord) { r.TerminationRequestedAt = time.Unix(1, 0) },
			)
		}, workloads.ErrClaimRefused},
		{
			"a database that fails",
			func(m *memory, _ *workloads.Claim) { m.fail = callSaveInstance },
			errDown,
		},
		{
			"a locked worker that fails",
			func(m *memory, _ *workloads.Claim) { m.fail = callLockWorker },
			errDown,
		},
		{
			"a locked instance that fails",
			func(m *memory, _ *workloads.Claim) { m.fail = callLockInstance },
			errDown,
		},
		{
			"numbers that fail",
			func(m *memory, _ *workloads.Claim) { m.fail = "NextControl" },
			errDown,
		},
	}
}

// Safety: only the holder of a reservation claims it, and a refused or failed
// claim writes nothing.
func TestClaimRefused(t *testing.T) {
	t.Parallel()

	for _, test := range slices.Concat(senderRefusals(), stateRefusals()) {
		store, claim := oneInstance(), holder()
		test.change(store, &claim)
		instance, parent := store.instances["s"], store.workloads["a"]

		var none workloads.Receipt

		answer, err := claims(store).Claim(t.Context(), claim)
		if !errors.Is(err, test.want) || answer.Ended != nil ||
			!reflect.DeepEqual(answer.Receipt, none) {
			t.Errorf("%s: %+v, %v", test.name, answer, err)
		}

		if !reflect.DeepEqual(store.instances["s"], instance) || store.workloads["a"] != parent ||
			store.rows["w"].Control != 0 {
			t.Errorf("%s: wrote %+v", test.name, store.instances["s"])
		}
	}
}

// A refusal withdraws a reservation and delays the next try. A repeated one
// changes nothing.
func TestRefuse(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		got := refuseTwice(t, "disk-full")
		if got.State != workloads.InstanceWithdrawn || got.Refusals != 1 ||
			!got.RetryAfter.Equal(time.Now().Add(time.Minute)) || got.Outcome != "" {
			t.Errorf("got %+v", got.Instance)
		}
	})
}

// A reason that no worker can get past ends the instance as failed.
func TestRefuseForGood(t *testing.T) {
	t.Parallel()

	got := refuseTwice(t, "image-invalid")
	if got.State != workloads.InstanceEnded || got.Outcome != workloads.OutcomeFailed ||
		got.Reason != "image-invalid" || got.Refusals != 0 {
		t.Errorf("got %+v", got.Instance)
	}
}

// refuseTwice refuses the instance, and repeats that, which changes nothing.
func refuseTwice(t *testing.T, reason string) domain.InstanceRecord {
	t.Helper()

	store := oneInstance()
	refusal := workloads.Refusal{Claim: holder(), Reason: reason, Message: " no\nroom "}

	err := claims(store).Refuse(t.Context(), refusal)
	got := store.instance("s")

	if err != nil || got.RefusedBy != "w-name" || got.RefusalReason != reason ||
		got.RefusalMessage != "no room" {
		t.Fatalf("%s: %v, %+v", reason, err, got.Instance)
	}

	err = claims(store).Refuse(t.Context(), refusal)
	if err != nil || !reflect.DeepEqual(store.instance("s"), got) {
		t.Errorf("%s: repeated %v, %+v", reason, err, store.instance("s").Instance)
	}

	return got
}

func TestRefuseClaimed(t *testing.T) {
	t.Parallel()

	store := oneInstance()

	_, err := claims(store).Claim(t.Context(), holder())
	if err != nil {
		t.Fatal(err)
	}

	err = claims(store).Refuse(t.Context(),
		workloads.Refusal{Claim: holder(), Reason: "x", Message: ""})
	if !errors.Is(err, workloads.ErrClaimRefused) {
		t.Errorf("a claimed instance: %v", err)
	}
}

// A preparation gets what an instance needs only for its holder, and only once the
// image has a digest.
func TestPreparation(t *testing.T) {
	t.Parallel()

	store := oneInstance()
	_, err := claims(store).Preparation(t.Context(), holder())

	if !errors.Is(err, workloads.ErrImageNotResolved) {
		t.Errorf("without a digest: %v", err)
	}

	want := workloads.Preparation{
		WorkloadID:     "a",
		Image:          "i",
		ImageDigest:    "d",
		VCPUs:          2,
		Memory:         "8GiB",
		ModelAccount:   false,
		WorkspaceBytes: 0,
		ScratchBytes:   0,
	}

	var none workloads.Preparation

	store.needs["s"] = want

	got, err := claims(store).Preparation(t.Context(), holder())
	if err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}

	other := holder()
	other.WorkerID = "x"

	got, err = claims(store).Preparation(t.Context(), other)
	if !errors.Is(err, workloads.ErrWorkloadNotFound) || got != none {
		t.Errorf("another worker got %+v, %v", got, err)
	}

	other.InstanceID = "t"

	_, err = claims(store).Preparation(t.Context(), other)
	if !errors.Is(err, workloads.ErrWorkloadNotFound) {
		t.Errorf("an unknown instance: %v", err)
	}
}

// lifecycle drives one instance with messages of the right and of wrong senders.
type lifecycle struct {
	store   *memory
	claims  app.Claims
	reports *app.ReportService
	// The end of the instance and its outcome, once it has them.
	ended    *workloads.Instance
	outcome  workloads.Outcome
	sequence int
}

func drawSender(run *rapid.T) (workloads.Claim, bool) {
	claim := holder()
	if rapid.IntRange(0, 2).Draw(run, "wrong") != 0 {
		return claim, true
	}

	switch rapid.SampledFrom([]string{"worker", "run", "reservation"}).Draw(run, "what") {
	case "worker":
		claim.WorkerID = "x"
	case "run":
		claim.Run = rapid.SampledFrom([]int64{1, 3}).Draw(run, "run")
	default:
		claim.Reservation = 2
	}

	return claim, false
}

// send sends one message, and fails the test if a sender that doesn't hold the
// instance changes it.
func (l *lifecycle) send(run *rapid.T, message func(workloads.Claim) error) {
	claim, holds := drawSender(run)
	before := l.store.instance("s")
	err := message(claim)

	if !holds && !reflect.DeepEqual(l.store.instance("s"), before) {
		run.Fatalf("%+v changed the instance: %v", claim, err)
	}

	if err != nil && !errors.Is(err, workloads.ErrClaimRefused) &&
		!errors.Is(err, workloads.ErrWorkloadNotFound) &&
		!errors.Is(err, workloads.ErrRunSuperseded) {
		run.Fatal(err)
	}
}

// check holds the safety properties of an instance after each step.
func (l *lifecycle) check(run *rapid.T) {
	instance := l.store.instance("s")

	if l.ended != nil && !reflect.DeepEqual(*l.ended, instance.Instance) {
		run.Fatalf("an ended instance changed from %+v to %+v", *l.ended, instance.Instance)
	}

	if l.outcome != "" && instance.Outcome != l.outcome {
		run.Fatalf("the outcome changed from %s to %s", l.outcome, instance.Outcome)
	}

	l.outcome = instance.Outcome

	if instance.State == workloads.InstanceEnded {
		checkEnded(run, instance.Instance)
		l.ended = &instance.Instance
	}

	if len(l.store.broken) != 0 {
		run.Fatal(l.store.broken)
	}
}

// checkEnded expects an outcome and two sealed streams of an ended instance.
func checkEnded(run *rapid.T, instance workloads.Instance) {
	if instance.Outcome == "" || instance.EndedAt.IsZero() || !instance.Stdout.Sealed ||
		!instance.Stderr.Sealed {
		run.Fatalf("ended without its outcome or with an open stream: %+v", instance)
	}

	missing := instance.Stdout.State() == workloads.StreamMissing ||
		instance.Stderr.State() == workloads.StreamMissing
	if missing != instance.OutputMissing {
		run.Fatalf("the mark of missing output is wrong: %+v", instance)
	}
}

func (l *lifecycle) steps(ctx context.Context) map[string]func(*rapid.T) {
	steps := map[string]func(*rapid.T){
		"claim": func(run *rapid.T) {
			l.send(run, func(c workloads.Claim) error {
				_, err := l.claims.Claim(ctx, c)

				return err
			})
		},
		"refuse": func(run *rapid.T) {
			reason := rapid.SampledFrom([]string{"disk-full", "image-invalid"}).Draw(run, "reason")
			l.send(run, func(c workloads.Claim) error {
				return l.claims.Refuse(
					ctx,
					workloads.Refusal{Claim: c, Reason: reason, Message: ""},
				)
			})
		},
		"outcome": func(run *rapid.T) {
			result := exited(rapid.IntRange(0, 1).Draw(run, "code"))
			result.Stdout.Size = int64(rapid.IntRange(0, 1).Draw(run, "size"))
			l.send(run, func(c workloads.Claim) error {
				return l.claims.RecordOutcome(
					ctx,
					workloads.OutcomeReport{Claim: c, Result: result},
				)
			})
		},
		endStep: func(run *rapid.T) {
			result := exited(rapid.IntRange(0, 1).Draw(run, "code"))
			l.send(run, func(c workloads.Claim) error {
				return l.claims.ConfirmEnd(ctx,
					workloads.EndReport{Claim: c, Result: result, CreationMarker: true})
			})
		},
		"": l.check,
	}
	maps.Copy(steps, l.others(ctx))

	return steps
}

// others are what happens to an instance besides the messages of its sender.
func (l *lifecycle) others(ctx context.Context) map[string]func(*rapid.T) {
	return map[string]func(*rapid.T){
		"stop": func(run *rapid.T) {
			err := l.reports.StopInstance(ctx, projectID, "a", "s", time.Second)
			if err != nil {
				run.Fatal(err)
			}
		},
		"report": func(run *rapid.T) {
			var report workloads.Report

			l.sequence++
			report.ID, report.Run, report.Sequence = "w", 2, l.sequence
			control := l.store.rows["w"].Control
			report.Complete, report.Control = rapid.Bool().Draw(run, "complete"), &control

			if rapid.Bool().Draw(run, "listed") {
				report.Instances = []workloads.InstanceReport{{
					ID: "s", Reservation: 1, Phase: workloads.PhaseRunning,
					StartedAt: time.Unix(3, 0), Progress: nil,
				}}
			}

			_, err := l.reports.Report(ctx, report)
			if err != nil {
				run.Fatal(err)
			}
		},
	}
}

// Safety, over any order of messages, stops and reports: only the holder of a
// instance changes it, the first outcome stays, an ended instance never changes, and
// every end seals both output streams and has an outcome. No use case locks out
// of order or outside a transaction.
func TestInstanceLifecycle(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		store := oneInstance()
		life := &lifecycle{
			store: store, claims: claims(store),
			reports: app.NewReportService(app.Deps{Store: store}, "test"),
			ended:   nil, outcome: "", sequence: 1,
		}

		run.Repeat(life.steps(context.Background()))
	})
}

// A malformed stored payload cannot commit a claim whose receipt cannot be sent.
func TestClaimRejectsUnreadableReceipt(t *testing.T) {
	t.Parallel()

	for _, payload := range []struct {
		command string
		spec    workloads.StoredSpec
	}{
		{`"private-command"`, "{}"},
		{"[]", `{"llmProfile":["private-profile"]}`},
	} {
		store := oneInstance()
		instance, record := store.instances["s"], store.workloads["a"]
		instance.Command, record.Spec = payload.command, payload.spec
		store.instances["s"], store.workloads["a"] = instance, record

		_, err := claims(store).Claim(t.Context(), holder())
		if err == nil || strings.Contains(err.Error(), "private-") ||
			store.instance(
				"s",
			).State != workloads.InstanceReserved || store.rows["w"].Control != 0 {
			t.Fatalf("a bad receipt changed the reservation or exposed its contents: %v", err)
		}
	}
}
