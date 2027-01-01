// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

// The worker takes the instances that are reserved for it: it prepares each one,
// stores its intent, and claims it. It works from the folders, so no workflow
// takes part.

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

const prepareKey = "prepare"

// Instances is the server's side of an instance that the worker takes. A
// [workloads.RefusalError] is its last word about an instance.
type Instances interface {
	Preparation(ctx context.Context, claim workloads.Claim) (workloads.Preparation, error)
	Claim(ctx context.Context, claim workloads.Claim) (workloads.ClaimAnswer, error)
	// Input returns the whole input of a claimed instance. An input that no worker
	// can ever read is [workloads.ErrContentDamaged].
	Input(ctx context.Context, claim workloads.Claim) ([]byte, error)
	Refuse(ctx context.Context, refusal workloads.Refusal) error
	// Image says how far the server is with the private image of a reserved instance, and
	// ImageFile opens one file of it. Each error is a [workloads.ImageError], unless ctx has
	// ended.
	Image(ctx context.Context, claim workloads.Claim, arch string) (workloads.ImagePull, error)
	ImageFile(ctx context.Context, claim workloads.Claim, digest string) (io.ReadCloser, error)
	// Reissue asks for what the supervisor of a claimed instance needs for the
	// workload API. It fails with [workloads.ErrInstanceEnded],
	// [workloads.ErrRunSuperseded] or a [workloads.RefusalError] for an instance that
	// mustn't boot here.
	Reissue(ctx context.Context, claim workloads.Claim) (handover.Access, error)
}

// claimImage is the private image of the instance that a claim names, as the server has it.
type claimImage struct {
	server Instances
	claim  workloads.Claim
}

// Pull asks the server how far it is with the image.
func (i claimImage) Pull(ctx context.Context, arch string) (workloads.ImagePull, error) {
	pull, err := i.server.Image(ctx, i.claim, arch)

	return pull, errors.Join(err)
}

// Open opens a file of the image.
func (i claimImage) Open(ctx context.Context, digest string) (io.ReadCloser, error) {
	file, err := i.server.ImageFile(ctx, i.claim, digest)

	return file, errors.Join(err)
}

// taken is what the worker has of its reservations before they have folders. A
// nil one has nothing.
type taken struct {
	mu        sync.Mutex
	offered   []workloads.Offer // Of the last answer.
	preparing map[workloads.Offer]*preparing
	refused   map[workloads.Offer]bool // Ones that the worker doesn't take.
	held      bool                     // A stop of the server isn't stored yet.
	// grace is that of each instance that somebody has asked to stop. The server
	// repeats a stop until the instance has ended, so a new run learns it again.
	grace map[workloads.Offer]time.Duration
}

// ask keeps that somebody has asked to stop an instance, with this grace.
func (t *taken) ask(offer workloads.Offer, grace time.Duration) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.grace == nil {
		t.grace = make(map[workloads.Offer]time.Duration)
	}

	t.grace[offer] = grace
}

// asked returns the grace of the stop that somebody has asked for, if one has.
func (t *taken) asked(offer workloads.Offer) (time.Duration, bool) {
	if t == nil {
		return 0, false
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	grace, found := t.grace[offer]

	return grace, found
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
func (t *taken) offer(offers []workloads.Offer) {
	if t == nil {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.offered = slices.Clone(offers)
	for i := range t.offered {
		t.offered[i].Number = 0
	}

	for offer := range t.refused {
		if !slices.Contains(t.offered, offer) {
			delete(t.refused, offer)
		}
	}

	for offer, preparation := range t.preparing {
		if !slices.Contains(t.offered, offer) {
			preparation.cancel()
		}
	}
}

// stop cancels the preparation that a stop names, and never takes its
// reservation again.
func (t *taken) stop(offer workloads.Offer) {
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
func (t *taken) open() []workloads.Offer {
	if t == nil {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	return slices.DeleteFunc(slices.Clone(t.offered), func(offer workloads.Offer) bool {
		return t.refused[offer]
	})
}

func (t *taken) refuse(offer workloads.Offer) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.refuseLocked(offer)
}

func (t *taken) refuseLocked(offer workloads.Offer) {
	if t.refused == nil {
		t.refused = make(map[workloads.Offer]bool)
	}

	t.refused[offer] = true
}

// begin lists the preparation of an offer, unless it isn't one anymore.
func (t *taken) begin(offer workloads.Offer, cancel context.CancelFunc) bool {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.held || t.refused[offer] || !slices.Contains(t.offered, offer) {
		return false
	}

	if t.preparing == nil {
		t.preparing = make(map[workloads.Offer]*preparing)
	}

	t.preparing[offer] = &preparing{cancel: cancel, progress: 0}

	return true
}

func (t *taken) done(offer workloads.Offer) {
	t.mu.Lock()
	defer t.mu.Unlock()

	delete(t.preparing, offer)
}

func (t *taken) progress(offer workloads.Offer, done int64) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if preparation := t.preparing[offer]; preparation != nil {
		preparation.progress = max(preparation.progress, done)
	}
}

// entries are the report's entries of the preparations that have no folder yet.
func (t *taken) entries() []workloads.InstanceReport {
	if t == nil {
		return nil
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	list := make([]workloads.InstanceReport, 0, len(t.preparing))

	for offer, preparation := range t.preparing {
		var entry workloads.InstanceReport

		entry.ID, entry.Reservation, entry.Phase = offer.InstanceID, offer.Reservation,
			workloads.PhasePreparing
		entry.Progress = new(preparation.progress)
		list = append(list, entry)
	}

	return list
}

// merge adds to the entries of the folders those of the preparations that no
// folder has. The preparations have to be read before the folders.
func merge(folders, preparations []workloads.InstanceReport) []workloads.InstanceReport {
	for _, preparation := range preparations {
		if !slices.ContainsFunc(folders, func(entry workloads.InstanceReport) bool {
			return entry.ID == preparation.ID && entry.Reservation == preparation.Reservation
		}) && len(folders) < maxEntries {
			folders = append(folders, preparation)
		}
	}

	return folders
}

// take has each offer prepared that has no folder yet, one at a time.
func (d *delivery) take(ctx context.Context, sender workloads.Claim, found workloads.Folders) {
	// Unclear is never empty: an unread folder may have an instance that takes room.
	if len(found.Unread) > 0 || !d.Hypervisor.RunsWorkloads() {
		return
	}

offers:
	for _, offer := range d.taken.open() {
		for _, instance := range found.Instances {
			own := instance.InstanceID == offer.InstanceID
			// The intent is there, or another instance has the room.
			if own && instance.Reservation == offer.Reservation || !own && instance.TakesRoom() {
				continue offers
			}
		}

		claim := sender
		claim.InstanceID, claim.Reservation = offer.InstanceID, offer.Reservation

		d.work.start(ctx, prepareKey, func() error { return d.prepare(ctx, claim) },
			func(err error) {
				d.log.WarnContext(ctx, "instance not prepared", "instance", offer.InstanceID, "error", err)
			})

		return
	}
}

// prepare gets what a reserved instance needs, and stores the intent to claim it.
// An instance that the worker can't take, it refuses.
func (d *delivery) prepare(ctx context.Context, claim workloads.Claim) error {
	offer := workloads.Offer{
		InstanceID:  claim.InstanceID,
		Reservation: claim.Reservation,
		Number:      0,
	}
	own, cancel := context.WithCancel(ctx)

	defer cancel()

	if !d.Gate.Free(ctx) || !d.taken.begin(offer, cancel) {
		return nil
	}

	defer d.taken.done(offer)

	needs, err := d.Instances.Preparation(own, claim)
	if err == nil {
		err = d.Folders.Prepare(own, needs, claimImage{d.Instances, claim},
			func(done int64) { d.taken.progress(offer, done) })
		if err != nil && own.Err() == nil {
			return d.refuse(ctx, claim, err)
		}
	}

	if err == nil {
		// A stop or withdrawal waits for the intent write or cancels it first.
		d.taken.mu.Lock()
		intent := workloads.Intent{Claim: claim, Preparation: needs}
		intent.Run = 0
		err = d.Gate.Reserve(own, d.Folders, intent)
		d.taken.mu.Unlock()
	}

	if _, last := errors.AsType[workloads.RefusalError](err); last {
		d.taken.refuse(offer)

		return nil
	}

	if own.Err() != nil {
		return nil // The reservation was taken back, or the worker stops.
	}

	return err
}

// refuse tells the server why the worker doesn't take an instance.
func (d *delivery) refuse(ctx context.Context, claim workloads.Claim, cause error) error {
	refusal := workloads.Refusal{Claim: claim, Reason: domain.PreparationFailed, Message: ""}
	if unprepared, ok := errors.AsType[workloads.PreparationError](cause); ok {
		refusal.Reason = unprepared.Reason
	}

	// A person sees these words, and only afakt's own are in an error about an image.
	if failed, ok := errors.AsType[*workloads.ImageError](cause); ok {
		refusal.Message = domain.CleanText(failed.Reason)
	}

	for _, known := range []workloads.Error{workloads.ErrNoScope, workloads.ErrNoBreakaway} {
		if errors.Is(cause, known) {
			refusal.Message = known.Error()

			break
		}
	}

	d.log.WarnContext(ctx, "the worker doesn't take an instance",
		"instance", claim.InstanceID, "reason", refusal.Reason, "error", cause)

	err := d.Instances.Refuse(ctx, refusal)
	if _, last := errors.AsType[workloads.RefusalError](err); err != nil && !last {
		return errors.Join(err)
	}

	d.taken.refuse(
		workloads.Offer{InstanceID: claim.InstanceID, Reservation: claim.Reservation, Number: 0},
	)

	return nil
}

// claim sends the claim of a stored intent, and stores the answer. Without an
// answer, the same claim goes again.
func (d *delivery) claim(ctx context.Context, sender workloads.Claim, instance workloads.Folder) {
	if !instance.Unclaimed || instance.Answer != "" || d.Instances == nil ||
		d.work.running(prepareKey) {
		return
	}

	sender.InstanceID, sender.Reservation = instance.InstanceID, instance.Reservation

	d.work.start(ctx, "claim "+instance.Dir, func() error {
		answer, err := d.Instances.Claim(ctx, sender)
		if err != nil {
			return d.refused(ctx, instance, err)
		}

		return d.Folders.Received(ctx, instance, answer)
	}, func(err error) {
		d.log.WarnContext(
			ctx,
			"instance not claimed",
			"instance",
			instance.InstanceID,
			"error",
			err,
		)
	})
}
