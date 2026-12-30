// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package storetest

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/adapter/outbound/store/records"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

// claimStart gives a waiting start to a worker.
const claimStart = `UPDATE workload_starts SET state='claimed', worker_id=$1, reservation_no=$2,
	reserved_at=created_at, claimed_at=created_at,
	claim_control_no=(SELECT control_no FROM workers WHERE id=$1) WHERE id=$3`

// moveStart puts the open starts into a state with what belongs to it.
func moveStart(
	ctx context.Context, database *sql.DB, state workload.StartState, workerKey string,
) error {
	const (
		change   = "UPDATE workload_starts SET state=$1, "
		reserved = "worker_id=$2, reservation_no=1, reserved_at=created_at, claimed_at="
		open     = " WHERE ended_at IS NULL"
	)

	query, args := change+reserved+"NULL"+open, []any{state, workerKey}

	switch state {
	case workload.StartHeld, workload.StartWaiting:
		query = change + "worker_id=NULL, reservation_no=NULL, reserved_at=NULL, claimed_at=NULL" + open
		args = args[:1]
	case workload.StartClaimed:
		query = change + reserved + "created_at" + open
	case workload.StartReserved, workload.StartWithdrawn, workload.StartEnded:
	}

	_, err := database.ExecContext(ctx, query, args...)

	return errors.Join(err)
}

// ClaimStart gives a start to a worker as a claim would, with the worker's next
// control number. It takes IDs in the database's spelling, like InsertStart.
func ClaimStart(
	ctx context.Context, database *sql.DB, start, workerKey string, reservation int,
) error {
	_, err := database.ExecContext(ctx,
		"UPDATE workers SET control_no=control_no+1 WHERE id=$1", workerKey)
	if err == nil {
		_, err = database.ExecContext(ctx, claimStart, workerKey, reservation, start)
	}

	return errors.Join(err)
}

const statusWorker = workerPrefix + "8"

// addWorker registers a worker and returns its key in the database.
func addWorker(t *testing.T, store records.Store, database *sql.DB) string {
	t.Helper()

	must(t, store.SaveWorkerReport(t.Context(), firstReport(statusWorker, "eight")))

	var key string

	const query = "SELECT id FROM workers WHERE name='eight'"
	must(t, database.QueryRowContext(t.Context(), query).Scan(&key))

	return key
}

type statusCase struct {
	// set is an UPDATE's SET list, with $2 for the worker.
	set  string
	want func(*workload.Start)
}

// The SET lists of the cases, at the hours one to four of a day.
const (
	at1, at2 = "'2026-12-02T01:00:00.000000Z'", "'2026-12-02T02:00:00.000000Z'"
	at3, at4 = "'2026-12-02T03:00:00.000000Z'", "'2026-12-02T04:00:00.000000Z'"
	setHeld  = "worker_id=$2, reservation_no=3, reserved_at=" + at1
	setClaim = setHeld + ", claimed_at=" + at2

	first, second, third, fourth = 1, 2, 3, 4
)

func atHour(number int) time.Time { return time.Date(2026, 12, 2, number, 0, 0, 0, time.UTC) }

func wantReservation(start *workload.Start) {
	const number = 3

	start.WorkerID, start.Reservation, start.ReservedAt = statusWorker, number, atHour(first)
}

func wantClaim(start *workload.Start) {
	wantReservation(start)
	start.State, start.ClaimedAt = workload.StartClaimed, atHour(second)
}

// openCases has each state of a start that hasn't ended, and a claimed start
// with a known outcome.
func openCases() []statusCase {
	return []statusCase{
		{"state='held'", func(s *workload.Start) { s.State = workload.StartHeld }},
		{"state='waiting'", func(*workload.Start) {}},
		{"state='reserved', " + setHeld, func(s *workload.Start) {
			wantReservation(s)
			s.State = workload.StartReserved
		}},
		{
			"state='withdrawn', " + setHeld + ", stop_requested_at=" + at3 +
				", stop_reason='deadline-exceeded'",
			func(s *workload.Start) {
				wantReservation(s)
				s.State, s.StopRequestedAt = workload.StartWithdrawn, atHour(third)
				s.StopReason = "deadline-exceeded"
			},
		},
		{"state='claimed', " + setClaim, wantClaim},
		{
			"state='claimed', " + setClaim + ", outcome='succeeded', exit_code=0",
			func(s *workload.Start) {
				wantClaim(s)
				s.Outcome, s.ExitCode = workload.Succeeded, new(0)
			},
		},
	}
}

// endedCases has an ended start with a worker, and one that ended before it got one.
func endedCases() []statusCase {
	return []statusCase{
		{
			"state='ended', " + setClaim + ", started_at=" + at2 + ", finished_at=" + at3 +
				", ended_at=" + at4 + ", outcome='failed', reason='out-of-memory', exit_code=255",
			func(s *workload.Start) {
				wantClaim(s)
				s.State, s.EndedAt = workload.StartEnded, atHour(fourth)
				s.StartedAt, s.FinishedAt = atHour(second), atHour(third)
				s.Outcome, s.Reason, s.ExitCode = workload.Failed, "out-of-memory", new(
					math.MaxUint8,
				)
			},
		},
		{"state='ended', ended_at=" + at4 + ", outcome='lost'", func(s *workload.Start) {
			s.State, s.EndedAt, s.Outcome = workload.StartEnded, atHour(fourth), workload.StartLost
		}},
	}
}

// StartStatus checks that each state comes back with exactly the fields that
// belong to it, and that the database refuses the ones that don't.
func StartStatus(t *testing.T, store records.Store, database *sql.DB, postgres bool) {
	t.Helper()

	key := databaseKey(t, postgres)
	workerKey := addWorker(t, store, database)

	for index, row := range append(openCases(), endedCases()...) {
		parent := workloadPrefix + string(rune('a'+index))
		identifier := startPrefix + string(rune('a'+index))
		insertStart(t, database, key, parent, identifier)

		want, err := store.ReadWorkload.Start(t.Context(), defaultProject, parent, identifier)
		must(t, err)
		row.want(&want)

		must(
			t,
			setStart(t.Context(), database, row.set, key("workload_start", identifier), workerKey),
		)

		got, err := store.ReadWorkload.Start(t.Context(), defaultProject, parent, identifier)
		must(t, err)

		// The worker's last report is read beside the start, at each read.
		if got.WorkerReportedAt.IsZero() != (got.WorkerID == "") {
			t.Errorf("%s: the worker reported at %s", row.set, got.WorkerReportedAt)
		}

		got.WorkerReportedAt = time.Time{}

		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\ngot  %+v\nwant %+v", row.set, got, want)
		}
	}

	checkStartRefusals(t, database, workerKey, key("workload_start", startPrefix+"b"))
}

func insertStart(
	t *testing.T, database *sql.DB, key func(string, string) string, parent, start string,
) {
	t.Helper()

	must(t, InsertWorkload(t.Context(), database, key("workload", parent),
		key("project", defaultProject), "", "{}"))
	must(t, InsertStart(t.Context(), database, key("workload_start", start),
		key("workload", parent), start, `["true"]`))
}

// setStart updates one start. The statement takes the worker only if it names it.
func setStart(ctx context.Context, database *sql.DB, set, start, workerKey string) error {
	args := []any{start}
	if strings.Contains(set, "$2") {
		args = append(args, workerKey)
	}

	const update = "UPDATE workload_starts SET @set WHERE id=$1"

	_, err := database.ExecContext(ctx, strings.Replace(update, "@set", set, 1), args...)

	return errors.Join(err)
}

// refusedStarts has each rule's counterexample as an UPDATE's SET list, with the
// constraints that may refuse it, without their common start.
func refusedStarts() map[string][]string {
	const (
		now      = "created_at"
		reserved = "worker_id=$2, reservation_no=1, reserved_at=" + now
		claimed  = "state='claimed', " + reserved + ", claimed_at=" + now
		over     = "state='ended', ended_at=" + now
		ended    = over + ", outcome='failed'"
		tooLong  = 64

		claimedAt, stateOutcome, reasonCheck = "claimed_at", "state_outcome", "reason_check"
		stateReserved                        = "state_reservation"
	)

	long := "'" + strings.Repeat("a", tooLong) + "'"

	return map[string][]string{
		"state='claimed', claimed_at=" + now: {stateReserved, claimedAt},
		"state='claimed', " + reserved:       {"state_claimed"},
		reserved:                             {stateReserved},
		"state='reserved'":                   {stateReserved},
		"state='held', " + reserved:          {stateReserved},
		"state='reserved', worker_id=$2": {
			"reservation_check",
			stateReserved,
		},
		ended + ", worker_id=$2":                                {"reservation_check"},
		ended + ", claimed_at=" + now:                           {claimedAt},
		"state='reserved', claimed_at=" + now + ", " + reserved: {claimedAt},
		"state='reserved', worker_id=$2, reserved_at=created_at, reservation_no=0": {
			"reservation_no",
		},
		over:               {stateOutcome},
		"outcome='failed'": {stateOutcome},
		"state='reserved', outcome='failed', " + reserved: {stateOutcome},
		over + ", outcome='succeeded', exit_code=1":       {"succeeded"},
		over + ", outcome='succeeded'":                    {"succeeded"},
		over + ", outcome='done'": {
			"outcome_check",
		},
		ended + ", exit_code=256": {"exit_code"},
		ended + ", exit_code=-1":  {"exit_code"},
		"exit_code=0": {
			"outcome_reason",
		},
		"reason='late'": {
			"outcome_reason",
		},
		ended + ", reason='Late'":  {reasonCheck},
		ended + ", reason='a--b'":  {reasonCheck},
		ended + ", reason='-a'":    {reasonCheck},
		ended + ", reason=''":      {reasonCheck},
		ended + ", reason=" + long: {reasonCheck},
		"stop_requested_at=" + now: {"stop_check"},
		"stop_reason='user'":       {"stop_check"},
		"stop_requested_at=created_at, stop_reason='a b'": {
			"stop_reason_check",
		},
		"started_at=" + now:              {"started_at"},
		claimed + ", finished_at=" + now: {"finished_at"},
	}
}

// checkStartRefusals tries each counterexample on a waiting start.
func checkStartRefusals(t *testing.T, database *sql.DB, workerKey, waiting string) {
	t.Helper()

	for set, names := range refusedStarts() {
		err := setStart(t.Context(), database, set, waiting, workerKey)
		refusedBy := func(name string) bool {
			return strings.Contains(err.Error(), "workload_starts_"+name)
		}

		if err == nil || !slices.ContainsFunc(names, refusedBy) {
			t.Errorf("%s: got %v, want a refusal by %v", set, err, names)
		}
	}
}
