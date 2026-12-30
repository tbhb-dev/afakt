// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerreport

// The worker takes the starts that are reserved for it: it prepares each one,
// stores its intent, and claims it. It works from the folders, so no workflow
// takes part.

import (
	"context"
	"errors"
	"slices"
	"sync"

	"go.tbhb.dev/afakt/internal/domain/worker"
)

// Starts is the server's side of a start that the worker takes. A
// [worker.RefusalError] is its last word about a start.
type Starts interface {
	Preparation(ctx context.Context, claim worker.Claim) (worker.Preparation, error)
	Claim(ctx context.Context, claim worker.Claim) (worker.ClaimAnswer, error)
	Refuse(ctx context.Context, refusal worker.Refusal) error
	// Input returns the whole input of a claimed start, checked. A
	// [worker.RefusalError] says that the server no longer has it.
	Input(ctx context.Context, claim worker.Claim) ([]byte, error)
}

// taken is what the worker has of its reservations before they have folders. A
// nil one has nothing.
type taken struct {
	mu        sync.Mutex
	offered   []worker.Offer // Of the last answer.
	preparing map[worker.Offer]*preparing
	refused   map[worker.Offer]bool // Ones that the worker doesn't take.
	held      bool                  // A stop of the server isn't stored yet.
}

// hold says whether a stop isn't stored yet.
func (t *taken) hold(held bool) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.held = held
}

func (t *taken) holds() bool {
	if t == nil {
		return false
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	return t.held
}

type preparing struct {
	cancel   context.CancelFunc
	progress int64
}

// offer takes the reservations of an answer, and cancels the preparations of
// those that it no longer has.
func (t *taken) offer(offers []worker.Offer) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.offered = offers

	for offer, preparation := range t.preparing {
		if !slices.Contains(offers, offer) {
			preparation.cancel()
		}
	}
}

// stop cancels the preparation that a stop names, and never takes its
// reservation again.
func (t *taken) stop(offer worker.Offer) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.refuseLocked(offer)

	if preparation := t.preparing[offer]; preparation != nil {
		preparation.cancel()
	}
}

// open returns the offers that the worker may still take.
func (t *taken) open() []worker.Offer {
	if t == nil {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	return slices.DeleteFunc(slices.Clone(t.offered), func(offer worker.Offer) bool {
		return t.refused[offer]
	})
}

func (t *taken) refuse(offer worker.Offer) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.refuseLocked(offer)
}

func (t *taken) refuseLocked(offer worker.Offer) {
	if t.refused == nil {
		t.refused = make(map[worker.Offer]bool)
	}

	t.refused[offer] = true
}

// begin lists the preparation of an offer, unless it isn't one anymore.
func (t *taken) begin(offer worker.Offer, cancel context.CancelFunc) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.refused[offer] || !slices.Contains(t.offered, offer) {
		return false
	}

	if t.preparing == nil {
		t.preparing = make(map[worker.Offer]*preparing)
	}

	t.preparing[offer] = &preparing{cancel: cancel, progress: 0}

	return true
}

func (t *taken) done(offer worker.Offer) {
	t.mu.Lock()
	defer t.mu.Unlock()

	delete(t.preparing, offer)
}

func (t *taken) progress(offer worker.Offer, done int64) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if preparation := t.preparing[offer]; preparation != nil {
		preparation.progress = max(preparation.progress, done)
	}
}

// entries are the report's entries of the preparations that have no folder yet.
func (t *taken) entries() []worker.StartReport {
	if t == nil {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	list := make([]worker.StartReport, 0, len(t.preparing))

	for offer, preparation := range t.preparing {
		var entry worker.StartReport

		entry.ID, entry.Reservation, entry.Phase = offer.StartID, offer.Reservation,
			worker.Preparing
		entry.Progress = new(preparation.progress)
		list = append(list, entry)
	}

	return list
}

// merge adds to the entries of the folders those of the preparations that no
// folder has. The preparations have to be read before the folders.
func merge(folders, preparations []worker.StartReport) []worker.StartReport {
	for _, preparation := range preparations {
		if !slices.ContainsFunc(folders, func(entry worker.StartReport) bool {
			return entry.ID == preparation.ID
		}) && len(folders) < maxEntries {
			folders = append(folders, preparation)
		}
	}

	return folders
}

// take has each offer prepared that has no folder yet, one at a time.
func (d *delivery) take(ctx context.Context, sender worker.Claim, found worker.Folders) {
	// Unclear is never empty: an unread folder may have a start that takes room.
	if len(found.Unread) > 0 {
		return
	}

offers:
	for _, offer := range d.taken.open() {
		for _, start := range found.Starts {
			own := start.StartID == offer.StartID
			// The intent is there, or another start has the room.
			if own && start.Reservation == offer.Reservation || !own && start.TakesRoom() {
				continue offers
			}
		}

		claim := sender
		claim.StartID, claim.Reservation = offer.StartID, offer.Reservation

		d.work.start(ctx, "prepare", func() error { return d.prepare(ctx, claim) },
			func(err error) {
				d.log.WarnContext(ctx, "start not prepared", "start", offer.StartID, "error", err)
			})

		return
	}
}

// prepare gets what a reserved start needs, and stores the intent to claim it.
// A start that the worker can't take, it refuses.
func (d *delivery) prepare(ctx context.Context, claim worker.Claim) error {
	offer := worker.Offer{StartID: claim.StartID, Reservation: claim.Reservation}
	own, cancel := context.WithCancel(ctx)

	defer cancel()

	if !d.Room.Free(ctx) || !d.taken.begin(offer, cancel) {
		return nil
	}

	defer d.taken.done(offer)

	needs, err := d.Starts.Preparation(own, claim)
	if err == nil {
		err = d.Folders.Prepare(own, needs, func(done int64) { d.taken.progress(offer, done) })
		if err != nil && own.Err() == nil {
			return d.refuse(ctx, claim, err)
		}
	}

	if err == nil && own.Err() == nil {
		// If a launch has the slot by now, nothing gets stored, and the offer comes again.
		_, err = d.Room.Reserve(func() error {
			return d.Folders.Intend(own, worker.Intent{Claim: claim, Preparation: needs})
		})
	}

	if _, last := errors.AsType[worker.RefusalError](err); last {
		d.taken.refuse(offer)

		return nil
	}

	if own.Err() != nil {
		return nil // The reservation was taken back, or the worker stops.
	}

	return err
}

// refuse tells the server why the worker doesn't take a start.
func (d *delivery) refuse(ctx context.Context, claim worker.Claim, cause error) error {
	refusal := worker.Refusal{Claim: claim, Reason: worker.PreparationFailed, Message: ""}
	if unprepared, ok := errors.AsType[worker.PreparationError](cause); ok {
		refusal.Reason = unprepared.Reason
	}

	d.log.WarnContext(ctx, "the worker doesn't take a start",
		"start", claim.StartID, "reason", refusal.Reason, "error", cause)

	err := d.Starts.Refuse(ctx, refusal)
	if _, last := errors.AsType[worker.RefusalError](err); err != nil && !last {
		return errors.Join(err)
	}

	d.taken.refuse(worker.Offer{StartID: claim.StartID, Reservation: claim.Reservation})

	return nil
}

// claim sends the claim of a stored intent, and stores the answer. Without an
// answer, the same claim goes again.
func (d *delivery) claim(ctx context.Context, sender worker.Claim, start worker.Folder) {
	if !start.Unclaimed || start.Answer != "" || d.Starts == nil {
		return
	}

	sender.StartID, sender.Reservation = start.StartID, start.Reservation

	d.work.start(ctx, "claim "+start.Dir, func() error {
		answer, err := d.Starts.Claim(ctx, sender)
		if err != nil {
			return d.refused(ctx, start, err)
		}

		return d.Folders.Received(ctx, start, answer)
	}, func(err error) {
		d.log.WarnContext(ctx, "start not claimed", "start", start.StartID, "error", err)
	})
}
