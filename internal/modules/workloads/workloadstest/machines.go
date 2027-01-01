// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package workloadstest runs a worker's own module with virtual machines that a test
// controls, and joins it to a server as a person does. A test of a server and a
// worker needs no hypervisor with it.
package workloadstest

import (
	"bytes"
	"context"
	"io"
	"maps"
	"slices"
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

// Machines stands in for the workload folders of a worker, with their disks and
// virtual machines. It outlives the worker's program, as supervisors do, so a
// worker that starts again with it finds what it had.
type Machines struct {
	mu        sync.Mutex
	instances map[string]*machine // By the instance's ID.
	tokens    []string            // Each token that a boot got for its supervisor.
}

// machine is one instance: its records, its disk and its virtual machine.
type machine struct {
	intent            workloads.Intent
	receipt           *workloads.Receipt
	ended             bool // The claim's answer was that the instance had ended.
	booted, running   bool
	stopped           bool // Somebody has stopped the machine.
	exit              *int
	started, finished time.Time
	answer            string
	cause             *workloads.Cause
	output            map[workloads.Stream][]byte
	parts             map[workloads.Stream][]int64
}

// NewMachines has none yet.
func NewMachines() *Machines {
	return &Machines{mu: sync.Mutex{}, instances: map[string]*machine{}, tokens: nil}
}

// Running returns the instances whose virtual machine runs.
func (m *Machines) Running() []string {
	return m.having(func(one *machine) bool { return one.running })
}

// Disks returns the instances whose disks are on the computer. Nothing deletes one.
func (m *Machines) Disks() []string {
	return m.having(func(*machine) bool { return true })
}

// Answer is the server's last word about an instance, or empty.
func (m *Machines) Answer(instanceID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	if one := m.instances[instanceID]; one != nil {
		return one.answer
	}

	return ""
}

// Write adds to what the main process of a running instance has written.
func (m *Machines) Write(instanceID, text string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if one := m.instances[instanceID]; one != nil {
		one.output[workloads.Stdout] = append(one.output[workloads.Stdout], text...)
	}
}

// Exit ends the main process of a running instance, and its virtual machine.
func (m *Machines) Exit(instanceID string, code int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if one := m.instances[instanceID]; one != nil {
		one.running, one.exit, one.finished = false, &code, time.Now()
	}
}

// Scan says what each folder has.
func (m *Machines) Scan(context.Context) workloads.Folders {
	m.mu.Lock()
	defer m.mu.Unlock()

	var found workloads.Folders

	for _, id := range slices.Sorted(maps.Keys(m.instances)) {
		if one := m.instances[id]; one != nil {
			found.Instances = append(found.Instances, one.folder())
		}
	}

	return found
}

func (one *machine) folder() workloads.Folder {
	var folder workloads.Folder

	folder.Dir, folder.InstanceID = one.intent.InstanceID, one.intent.InstanceID
	folder.WorkloadID, folder.Reservation = one.intent.WorkloadID, one.intent.Reservation
	folder.Held, folder.Gone, folder.Marker = one.running, !one.running, one.booted
	folder.StartedAt, folder.FinishedAt, folder.ExitCode = one.started, one.finished, one.exit
	folder.Answer, folder.Cause = one.answer, one.cause
	folder.Unclaimed = one.receipt == nil && !one.ended
	folder.Claimed, folder.Unbooted = one.receipt != nil, one.receipt != nil && !one.booted

	if one.receipt != nil {
		folder.Deadline, folder.ExpiresAt = one.receipt.Deadline, one.receipt.ExpiresAt
	}

	return folder
}

// Clean has nothing to delete.
func (*Machines) Clean(context.Context, workloads.Folder) error { return nil }

// Answered keeps the server's last word.
func (m *Machines) Answered(_ context.Context, instance workloads.Folder, answer string) error {
	return m.change(instance, func(one *machine) { one.answer = answer })
}

// Cause keeps the first reason to end an instance.
func (m *Machines) Cause(
	_ context.Context, instance workloads.Folder, cause workloads.Cause,
) error {
	return m.change(instance, func(one *machine) {
		if one.cause == nil {
			one.cause = &cause
		}
	})
}

// Adopt takes over the virtual machine of an instance.
func (m *Machines) Adopt(_ context.Context, instance workloads.Folder, _ int64) error {
	return m.change(instance, func(*machine) {})
}

// Stop ends the virtual machine. Its disk stays.
func (m *Machines) Stop(_ context.Context, instance workloads.Folder, _ int64) error {
	return m.change(instance, func(one *machine) {
		if one.running {
			one.running, one.stopped, one.finished = false, true, time.Now()
		}
	})
}

// OpenOutput reads what a stream has so far.
func (m *Machines) OpenOutput(
	_ context.Context, instance workloads.Folder, stream workloads.Stream,
) (io.ReadSeekCloser, error) {
	var data []byte

	err := m.change(instance, func(one *machine) { data = slices.Clone(one.output[stream]) })

	return nopCloser{bytes.NewReader(data)}, err
}

type nopCloser struct{ *bytes.Reader }

func (nopCloser) Close() error { return nil }

// Patch has no record of a patch.
func (*Machines) Patch(context.Context, workloads.Folder) (workloads.KeptPatch, error) {
	return workloads.KeptPatch{}, nil
}

// Parts returns the sizes of the parts of a stream that are set out.
func (m *Machines) Parts(
	_ context.Context, instance workloads.Folder, stream workloads.Stream,
) ([]int64, error) {
	var sizes []int64

	err := m.change(instance, func(one *machine) { sizes = slices.Clone(one.parts[stream]) })

	return sizes, err
}

// KeepParts keeps those sizes.
func (m *Machines) KeepParts(
	_ context.Context, instance workloads.Folder, stream workloads.Stream, sizes []int64,
) error {
	return m.change(instance, func(one *machine) { one.parts[stream] = slices.Clone(sizes) })
}

// Prepare needs no image.
func (*Machines) Prepare(
	context.Context, workloads.Preparation, workloads.InstanceImage, func(int64),
) error {
	return nil
}

// Intend makes the folder of an instance, with its disk.
func (m *Machines) Intend(_ context.Context, intent workloads.Intent) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	made := new(machine)
	made.intent = intent
	made.output = make(map[workloads.Stream][]byte)
	made.parts = make(map[workloads.Stream][]int64)
	m.instances[intent.InstanceID] = made

	return nil
}

// Received keeps the answer to a claim.
func (m *Machines) Received(
	_ context.Context, instance workloads.Folder, answer workloads.ClaimAnswer,
) error {
	return m.change(instance, func(one *machine) {
		if answer.Ended != nil {
			one.ended = true

			return
		}

		one.receipt = &answer.Receipt
	})
}

// Input keeps nothing.
func (*Machines) Input(context.Context, workloads.Folder, []byte) error { return nil }

// DropInput has nothing to delete.
func (*Machines) DropInput(context.Context, workloads.Folder) error { return nil }

// Tokens are the ones that boots got for their supervisors, for a test to search
// records for.
func (m *Machines) Tokens() []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	return slices.Clone(m.tokens)
}

// Boot starts the virtual machine of a claimed instance, once. As the folders of a
// worker do before they start a supervisor, it asks for the supervisor's token first.
func (m *Machines) Boot(
	ctx context.Context, instance workloads.Folder, _ int64, room func(context.Context) bool,
	reissue func(context.Context) (handover.Access, error),
) error {
	if !room(ctx) {
		return nil
	}

	given, err := reissue(ctx)
	if err != nil {
		return err
	}

	m.mu.Lock()
	m.tokens = append(m.tokens, given.Token.Reveal())
	m.mu.Unlock()

	return m.change(instance, func(one *machine) {
		if one.receipt != nil && !one.booted && one.cause == nil {
			one.booted, one.running, one.started = true, true, time.Now()
		}
	})
}

func (m *Machines) having(has func(*machine) bool) []string {
	m.mu.Lock()
	defer m.mu.Unlock()

	var found []string

	for _, id := range slices.Sorted(maps.Keys(m.instances)) {
		if one := m.instances[id]; one != nil && has(one) {
			found = append(found, id)
		}
	}

	return found
}

// change does something with the machine of a folder.
func (m *Machines) change(instance workloads.Folder, do func(*machine)) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if one := m.instances[instance.InstanceID]; one != nil {
		do(one)
	}

	return nil
}
