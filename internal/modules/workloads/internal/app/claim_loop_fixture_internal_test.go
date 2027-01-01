// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"context"
	"encoding/gob"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/handover"
)

type workerRecords struct {
	Intent  workloads.Intent
	Receipt workloads.Receipt
	Folder  workloads.Folder
	Input   []byte
}

type workerDisk struct {
	noFolders

	dir                  string
	outputDir            string
	boots, stops, causes int
	bootRun              int64 // The run that the last boot names.
	stopWorker           workloads.Claim
	causeError           error
	prepareError         error
	keepError            error
	intentWritten        func()
}

func (d *workerDisk) OpenOutput(
	ctx context.Context, instance workloads.Folder, stream workloads.Stream,
) (io.ReadSeekCloser, error) {
	if d.outputDir == "" {
		return d.noFolders.OpenOutput(ctx, instance, stream)
	}

	folder, err := os.OpenRoot(d.outputDir)
	if err != nil {
		return nil, errors.Join(err)
	}

	defer func() { _ = folder.Close() }()

	file, err := folder.Open(string(stream))
	if err != nil {
		return nil, errors.Join(err)
	}

	return file, nil
}

func (d *workerDisk) Parts(
	_ context.Context, _ workloads.Folder, stream workloads.Stream,
) ([]int64, error) {
	if d.outputDir == "" {
		return nil, nil
	}

	var sizes []int64

	data, err := os.ReadFile(filepath.Clean(filepath.Join(d.outputDir, string(stream)+"-parts")))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err == nil {
		err = gob.NewDecoder(bytes.NewReader(data)).Decode(&sizes)
	}

	return sizes, errors.Join(err)
}

func (d *workerDisk) KeepParts(
	_ context.Context, _ workloads.Folder, stream workloads.Stream, sizes []int64,
) error {
	if d.keepError != nil {
		return d.keepError
	}

	var data bytes.Buffer

	err := gob.NewEncoder(&data).Encode(sizes)
	if err != nil {
		return errors.Join(err)
	}

	return os.WriteFile(filepath.Join(d.outputDir, string(stream)+"-parts"), data.Bytes(), 0o600)
}

func (d *workerDisk) Scan(context.Context) workloads.Folders {
	var found workloads.Folders

	entries, err := os.ReadDir(d.dir)
	if err != nil {
		found.Unread = append(found.Unread, err)

		return found
	}

	for _, entry := range entries {
		record, err := readWorkerRecords(filepath.Join(d.dir, entry.Name()))
		if err != nil {
			found.Unread = append(found.Unread, err)
		} else {
			found.Instances = append(found.Instances, record.Folder)
		}
	}

	return found
}

func readWorkerRecords(path string) (workerRecords, error) {
	var record workerRecords

	data, err := os.ReadFile(filepath.Clean(path))
	if err == nil {
		err = gob.NewDecoder(bytes.NewReader(data)).Decode(&record)
	}

	return record, errors.Join(err)
}

func writeWorkerRecords(record workerRecords) error {
	var data bytes.Buffer

	err := gob.NewEncoder(&data).Encode(record)
	if err != nil {
		return errors.Join(err)
	}

	return os.WriteFile(record.Folder.Dir, data.Bytes(), 0o600)
}

func saveWorkerRecords(t *testing.T, record workerRecords) {
	t.Helper()

	err := writeWorkerRecords(record)
	if err != nil {
		t.Fatal(err)
	}
}

func (d *workerDisk) Prepare(
	_ context.Context,
	_ workloads.Preparation,
	_ workloads.InstanceImage,
	progress func(int64),
) error {
	progress(1)

	return d.prepareError
}

func (d *workerDisk) Intend(_ context.Context, intent workloads.Intent) error {
	var record workerRecords

	record.Intent = intent
	record.Folder.Dir = filepath.Join(d.dir, intent.InstanceID)
	record.Folder.WorkloadID = intent.WorkloadID
	record.Folder.InstanceID, record.Folder.Reservation = intent.InstanceID, intent.Reservation
	record.Folder.Gone, record.Folder.Unclaimed = true, true

	err := writeWorkerRecords(record)
	if err == nil && d.intentWritten != nil {
		d.intentWritten()
	}

	return err
}

func (d *workerDisk) Received(
	_ context.Context,
	instance workloads.Folder,
	answer workloads.ClaimAnswer,
) error {
	record, err := readWorkerRecords(instance.Dir)
	if err != nil {
		return errors.Join(err)
	}

	record.Receipt = answer.Receipt
	record.Folder.StdinContent = answer.Receipt.StdinContent
	record.Folder.Deadline, record.Folder.ExpiresAt = answer.Receipt.Deadline, answer.Receipt.ExpiresAt
	record.Folder.Unclaimed, record.Folder.Claimed, record.Folder.Unbooted = false, true, true

	return writeWorkerRecords(record)
}

func (d *workerDisk) Input(_ context.Context, instance workloads.Folder, data []byte) error {
	record, err := readWorkerRecords(instance.Dir)
	if err != nil {
		return errors.Join(err)
	}

	record.Folder.HasInput, record.Input = true, data

	return writeWorkerRecords(record)
}

func (d *workerDisk) DropInput(_ context.Context, instance workloads.Folder) error {
	record, err := readWorkerRecords(instance.Dir)
	if err != nil {
		return errors.Join(err)
	}

	record.Folder.HasInput, record.Input = false, nil

	return writeWorkerRecords(record)
}

func (d *workerDisk) Boot(
	ctx context.Context,
	instance workloads.Folder,
	run int64,
	room func(context.Context) bool,
	reissue func(context.Context) (handover.Access, error),
) error {
	if !room(ctx) {
		return nil
	}

	d.boots++
	d.bootRun = run

	// As the folders do, right before the supervisor starts.
	_, err := reissue(ctx)
	if err != nil {
		return err
	}

	record, err := readWorkerRecords(instance.Dir)
	if err != nil {
		return errors.Join(err)
	}

	if !record.Folder.Unbooted || len(record.Receipt.Command) == 0 {
		return errWorkerFixture
	}

	record.Folder.Unbooted, record.Folder.Gone, record.Folder.Held = false, false, true
	record.Folder.Marker, record.Folder.StartedAt = true, time.Now()

	return writeWorkerRecords(record)
}

func (d *workerDisk) Cause(
	_ context.Context,
	instance workloads.Folder,
	cause workloads.Cause,
) error {
	d.causes++

	if d.causeError != nil {
		return d.causeError
	}

	record, err := readWorkerRecords(instance.Dir)
	if err != nil {
		return errors.Join(err)
	}

	if record.Folder.Cause == nil {
		record.Folder.Cause = &cause
	}

	return writeWorkerRecords(record)
}

func (d *workerDisk) Stop(
	_ context.Context, instance workloads.Folder, worker workloads.Claim,
) error {
	d.stops++
	d.stopWorker = worker

	record, err := readWorkerRecords(instance.Dir)
	if err != nil {
		return errors.Join(err)
	}

	record.Folder.Held, record.Folder.Gone, record.Folder.FinishedAt = false, true, time.Now()

	return writeWorkerRecords(record)
}

func (d *workerDisk) Answered(_ context.Context, instance workloads.Folder, answer string) error {
	record, err := readWorkerRecords(instance.Dir)
	if err != nil {
		return errors.Join(err)
	}

	record.Folder.Answer = answer

	return writeWorkerRecords(record)
}

const loopInstanceID = "one"

var (
	errWorkerFixture = errors.New("unexpected worker fixture state")
	errLostReply     = errors.New("claim saved, reply lost")
)

type workerServer struct {
	dir     string
	claims  []workloads.Claim
	offer   workloads.Answer
	receipt workloads.Receipt
	ended   workloads.EndReport
	refusal workloads.Refusal
	output  func(workloads.OutputPart, io.Reader) (workloads.OutputAnswer, error)

	input       []byte
	inputErr    error
	inputClaims []workloads.Claim

	// Who a boot asked a token for, and what the server answers.
	reissued   []workloads.Claim
	reissueErr error
}

func (s *workerServer) Reissue(
	_ context.Context, claim workloads.Claim,
) (handover.Access, error) {
	s.reissued = append(s.reissued, claim)

	return handover.Access{}, s.reissueErr
}

func (s *workerServer) Input(_ context.Context, claim workloads.Claim) ([]byte, error) {
	s.inputClaims = append(s.inputClaims, claim)

	return s.input, s.inputErr
}

func (s *workerServer) AppendOutput(
	_ context.Context, part workloads.OutputPart, body io.Reader,
) (workloads.OutputAnswer, error) {
	if s.output == nil {
		return workloads.OutputAnswer{}, errWorkerFixture
	}

	return s.output(part, body)
}

func (*workerServer) Image(
	context.Context, workloads.Claim, string,
) (workloads.ImagePull, error) {
	return workloads.ImagePull{Done: true, Progress: 0, Files: nil}, nil
}

func (*workerServer) ImageFile(
	context.Context, workloads.Claim, string,
) (io.ReadCloser, error) {
	return nil, errors.ErrUnsupported
}

func (*workerServer) Preparation(
	_ context.Context,
	claim workloads.Claim,
) (workloads.Preparation, error) {
	var needs workloads.Preparation

	needs.WorkloadID = "workload-" + claim.InstanceID

	return needs, nil
}

func (s *workerServer) Claim(
	_ context.Context,
	claim workloads.Claim,
) (workloads.ClaimAnswer, error) {
	var answer workloads.ClaimAnswer

	s.claims = append(s.claims, claim)

	record, err := readWorkerRecords(filepath.Join(s.dir, claim.InstanceID))
	if err != nil {
		return answer, err
	}

	if !record.Folder.Unclaimed || record.Intent.Run != 0 ||
		record.Intent.Reservation != claim.Reservation || record.Intent.WorkerID != claim.WorkerID {
		return answer, errWorkerFixture
	}

	if len(s.claims) == 1 {
		return answer, errLostReply
	}

	answer.Receipt = s.receipt

	return answer, nil
}

func (s *workerServer) Refuse(_ context.Context, refusal workloads.Refusal) error {
	s.refusal = refusal

	return nil
}

func (s *workerServer) Report(context.Context, workloads.Report) (workloads.Answer, error) {
	return s.offer, nil
}

func (*workerServer) Outcome(
	context.Context,
	workloads.OutcomeReport,
) error {
	return errWorkerFixture
}

func (s *workerServer) End(_ context.Context, end workloads.EndReport) error {
	s.ended = end

	return nil
}

func workerLoop(disk *workerDisk, server *workerServer) *delivery {
	log := slog.New(slog.DiscardHandler)
	host := serving()
	reporter := host.reporter()
	reporter.Folders, reporter.Sender, reporter.Instances, reporter.Ends = disk, server, server, server
	reporter.Hypervisor = hypervisor{name: "vz", runs: true}
	reporter.Gate = NewGate(Slots{}, FolderSlot{Folders: disk}, reporter.Platform, log)
	reporter.taken = new(taken)
	reporter.self, reporter.adopted = new(atomic.Pointer[workloads.Claim]), new(marks)

	loop := new(delivery)
	loop.Reporter, loop.log = reporter, log

	return loop
}

func workerReport(t *testing.T, loop *delivery, sender workloads.Claim) workloads.Report {
	t.Helper()

	var report workloads.Report

	report.ID, report.Run = sender.WorkerID, sender.Run

	_, err := loop.attempt(t.Context(), loop.log, &report, nil)
	if err != nil {
		t.Fatal(err)
	}

	return report
}

func workerPass(t *testing.T, loop *delivery, sender *workloads.Claim) {
	t.Helper()

	if sender != nil {
		loop.identify(sender.WorkerID, sender.Run)
	}

	loop.pass(t.Context(), sender)
	loop.work.wait()
}

func loopClaim() workloads.Claim {
	var claim workloads.Claim

	claim.WorkerID, claim.Run, claim.InstanceID, claim.Reservation = "worker", 1, loopInstanceID, 7

	return claim
}
