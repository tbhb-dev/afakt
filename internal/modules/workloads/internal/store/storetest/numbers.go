// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/idbytes"
	"go.tbhb.dev/afakt/internal/platform/typeid"
)

// Numbering checks the numbers that the instances of a workload get.
func Numbering(t *testing.T, first, second *Server, database *sql.DB, postgres bool) {
	t.Helper()

	fixture := reservations{
		lifecycle: &lifecycle{newContentFixture(t, first, database, postgres)}, second: second,
	}

	checkOneNumberEach(t, fixture)
	checkNumbersAtOnce(t, fixture)
	checkNumberWaits(t, fixture)
	checkAnyLife(t, fixture)
}

// nextInstance is a new waiting instance of the workload.
func nextInstance(workload string) workloads.Instance {
	var instance workloads.Instance

	now := time.Now()
	instance.ID = typeid.New("workload_instance", now, idbytes.New())
	instance.WorkloadID, instance.ProjectID = workload, defaultProject
	instance.RequestNamespace, instance.RequestKey = workloads.InternalRequests, instance.ID
	instance.RequestDigest, instance.Command = digest, `["true"]`
	instance.CreatedAt, instance.Age = now, now

	return instance
}

// next creates the next instance of the workload, as the server does.
func (l *lifecycle) next(ctx context.Context, t *testing.T, workload string) string {
	t.Helper()

	instance := nextInstance(workload)
	must(t, l.records.CreateInstance(ctx, instance, domain.Digest(nil)))
	l.parents[instance.ID] = workload

	return instance.ID
}

// reopen makes a finished workload active again. No rule of the server does that,
// because every workload is a one-off one. It stands in for a workload that gets a
// further instance, so that a check can claim that instance.
func (l *lifecycle) reopen(ctx context.Context, t *testing.T, workload string) {
	t.Helper()

	_, err := l.database.ExecContext(ctx, "UPDATE workloads SET phase=$2 WHERE id=$1",
		l.key("workload", workload), string(workloads.WorkloadActive))
	must(t, err)
}

// numbers are those of the workload's instances, in order.
func (l reservations) numbers(t *testing.T, workload string) []int64 {
	t.Helper()

	rows, err := l.database.QueryContext(t.Context(),
		"SELECT number FROM workload_instances WHERE workload_id=$1 ORDER BY number",
		l.key("workload", workload))
	must(t, err)

	defer func() { must(t, rows.Close()) }()

	var numbers []int64

	for rows.Next() {
		var number int64

		must(t, rows.Scan(&number))
		numbers = append(numbers, number)
	}

	must(t, rows.Err())

	return numbers
}

func upTo(last int) []int64 {
	numbers := make([]int64, last)
	for index := range numbers {
		numbers[index] = int64(index) + 1
	}

	return numbers
}

// The database refuses a number that a workload has used, also for an instance that
// has ended, and one below 1. Saving an instance leaves its number alone.
func checkOneNumberEach(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	first := fixture.instance(ctx, t)
	workload := fixture.parents[first]
	_, err := fixture.stop(ctx, first, time.Second)
	must(t, err)

	second := fixture.next(ctx, t, workload)

	err = fixture.records.CreateInstance(ctx, nextInstance(workload), domain.Digest(nil))
	if err == nil {
		t.Error("a workload got a second open instance")
	}

	change := func(number int) error {
		_, err := fixture.database.ExecContext(ctx,
			"UPDATE workload_instances SET number=$2 WHERE id=$1",
			fixture.key("workload_instance", second), number)

		return errors.Join(err)
	}
	taken := "workload_instances.workload_id, workload_instances.number"

	if fixture.key("workload", workload) != workload {
		taken = "workload_instances_workload_id_number_key"
	}

	checkRefusal(t, change(1), taken)
	checkRefusal(t, change(0), "workload_instances_number_check")

	must(t, fixture.records.InTx(ctx, func(ctx context.Context) error {
		instance, err := fixture.records.LockInstance(ctx, second)
		if err != nil {
			return err
		}

		instance.Number = 1

		return fixture.records.SaveInstance(ctx, instance)
	}))

	if got := fixture.numbers(t, workload); !slices.Equal(got, upTo(nextNumber)) {
		t.Errorf("got the numbers %v", got)
	}

	missing := nextInstance(workloadPrefix + "z")
	err = fixture.records.CreateInstance(ctx, missing, domain.Digest(nil))
	wantError(t, err, workloads.ErrWorkloadNotFound)
}

// endOpen ends the workload's open instance, if it has one.
func endOpen(ctx context.Context, server *Server, workload string) error {
	var open string

	err := server.InTx(ctx, func(ctx context.Context) error {
		_, err := server.LockWorkload(ctx, workload)
		if err != nil {
			return err
		}

		instance, found, err := server.LockOpenInstance(ctx, workload)
		if found {
			open = instance.ID
		}

		return err
	})
	if err != nil || open == "" {
		return err
	}

	_, err = server.StopInstance(ctx, defaultProject, workload, open, time.Second)

	return err
}

// replace ends the workload's open instance and creates the next one, in
// transactions of their own.
func replace(ctx context.Context, server *Server, workload string) error {
	for {
		err := endOpen(ctx, server, workload)
		if err != nil {
			return err
		}

		err = server.CreateInstance(ctx, nextInstance(workload), domain.Digest(nil))
		// Only the instance of another caller can be in the way.
		if _, taken := server.database.For("workloads").UniqueViolation(err); !taken {
			return err
		}
	}
}

// Many callers on two servers end and start instances of one workload. No two get
// one number, and none is left out.
func checkNumbersAtOnce(t *testing.T, fixture reservations) {
	t.Helper()

	const callers, rounds = 8, 5

	ctx := t.Context()
	workload := fixture.parents[fixture.instance(ctx, t)]
	done := make(chan error, callers)

	for caller := range callers {
		server := []*Server{fixture.records, fixture.second}[caller%2]

		go func() {
			var err error

			for round := 0; round < rounds && err == nil; round++ {
				err = replace(ctx, server, workload)
			}

			done <- err
		}()
	}

	for range callers {
		must(t, <-done)
	}

	if got := fixture.numbers(t, workload); !slices.Equal(got, upTo(callers*rounds+1)) {
		t.Errorf("got the numbers %v", got)
	}
}

// The number is given with the workload locked: a caller waits for one that
// replaces instances, and then gets the number after that one's.
func checkNumberWaits(t *testing.T, fixture reservations) {
	t.Helper()

	ctx := t.Context()
	first := fixture.instance(ctx, t)
	workload := fixture.parents[first]
	done := make(chan error, 1)

	must(t, fixture.records.InTx(ctx, func(inside context.Context) error {
		// The next number is taken and free again before the transaction commits.
		_, err := fixture.stop(inside, first, time.Second)
		must(t, err)

		second := fixture.next(inside, t, workload)
		_, err = fixture.stop(inside, second, time.Second)
		must(t, err)

		go func() {
			done <- fixture.second.CreateInstance(ctx, nextInstance(workload), domain.Digest(nil))
		}()

		select {
		case err := <-done:
			t.Errorf("the creation didn't wait for the workload: %v", err)

			done <- err
		case <-time.After(reach):
		}

		return nil
	}))

	must(t, <-done)

	if got := fixture.numbers(t, workload); !slices.Equal(got, upTo(third)) {
		t.Errorf("got the numbers %v", got)
	}
}

// life is one workload in the property, with every instance that it has had.
type life struct {
	fixture   reservations
	member    *testWorker
	workload  string
	instances []string
}

// check asks for every number that the workload has had, and one more. Only the
// last one can be current, and only while its instance is claimed.
func (l *life) check(run *rapid.T, claimed bool) {
	for index := range len(l.instances) + 1 {
		number := int64(index) + 1

		got, err := l.fixture.records.Current(run.Context(), l.workload, number)
		if !claimed || index != len(l.instances)-1 {
			expect(run, "an old number", err, workloads.ErrInstanceNotCurrent)

			continue
		}

		expect(run, "the current number", err, nil)
		expectSame(run, "instance", got.ID == l.instances[index], got.ID, l.instances[index])

		vouched, err := l.fixture.vouch(run.Context(), l.member, got.ID)
		expect(run, "vouch", err, nil)
		expectSame(run, "number", vouched.Number == number, vouched.Number, number)
	}
}

// live takes the newest instance to its end, with a claim first or without one,
// and creates the next one.
func (l *life) live(t *testing.T, run *rapid.T, claim bool) {
	t.Helper()

	ctx := run.Context()
	instance := l.instances[len(l.instances)-1]

	l.check(run, false)

	if claim {
		l.fixture.reserve(ctx, t, instance, l.member, claimNumber)
		l.check(run, false)
		_, err := l.fixture.records.Claim(ctx, l.member.claim(instance))
		expect(run, "claim", err, nil)
		l.check(run, true)
		l.fixture.confirmEnd(ctx, t, l.member, instance)
	} else {
		_, err := l.fixture.stop(ctx, instance, time.Second)
		expect(run, "stop", err, nil)
	}

	l.check(run, false)
	l.fixture.reopen(ctx, t, l.workload)
	l.instances = append(l.instances, l.fixture.next(ctx, t, l.workload))
}

// However the instances of a workload live, their numbers count up from 1, and
// only that of a claimed instance that hasn't ended is current.
func checkAnyLife(t *testing.T, fixture reservations) {
	t.Helper()

	const most = 4

	rapid.Check(t, func(run *rapid.T) {
		claims := rapid.SliceOfN(rapid.Bool(), 1, most).Draw(run, "claims")
		// A worker of its own has no instance that an earlier case left open.
		member := fixture.worker(t)
		first := fixture.instance(run.Context(), t)
		current := &life{
			fixture: fixture, member: member, workload: fixture.parents[first],
			instances: []string{first},
		}

		for _, claim := range claims {
			current.live(t, run, claim)
		}

		got := fixture.numbers(t, current.workload)
		expectSame(run, "numbers", slices.Equal(got, upTo(len(current.instances))),
			got, len(current.instances))
	})
}
