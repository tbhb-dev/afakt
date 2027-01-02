// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"errors"
	"fmt"
	"io"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// StoreOutput stores one part of an output stream. The answer says where the
// stream goes on, or that the worker has to stop sending it.
func (s *ContentService) StoreOutput(
	ctx context.Context, part workloads.OutputPart, body io.Reader,
) (workloads.OutputAnswer, error) {
	var none workloads.OutputAnswer

	data, err := io.ReadAll(io.LimitReader(body, domain.MaxOutputPartSize+1))

	switch {
	case err != nil || len(data) == 0:
		return none, workloads.ErrContentSize
	// A part beyond the limit has only been read up to there.
	case len(data) <= domain.MaxOutputPartSize && domain.Digest(data) != part.Digest:
		return none, workloads.ErrContentDigest
	}

	part.Size = int64(len(data))

	content, err := s.describe(ctx, data)
	if err != nil {
		return none, err
	}

	content.InstanceID, content.Stream = part.InstanceID, part.Stream

	answer, done, err := s.admit(ctx, part, content)
	if err != nil || done {
		return answer, err
	}

	nuid, err := s.write(ctx, content, data)
	if err == nil {
		answer, err = s.commit(ctx, part, content.ID, nuid)
	}

	if err != nil {
		return none, s.release(ctx, content, err)
	}

	return answer, nil
}

// admit checks a part and, in the same transaction, records the content that it's
// about to be written to. It returns true with the answer if there's nothing to
// write: the part is stored already, or the server takes no more of the stream. A
// part beyond a limit marks its stream as missing.
func (s *ContentService) admit(
	ctx context.Context, part workloads.OutputPart, content workloads.Content,
) (workloads.OutputAnswer, bool, error) {
	var (
		answer workloads.OutputAnswer
		done   bool
	)

	err := s.records.InTx(ctx, func(ctx context.Context) error {
		var (
			stream workloads.Output
			err    error
		)

		answer, done, stream, err = s.place(ctx, part)
		if err != nil || done {
			return err
		}

		usage, err := s.records.OutputUsage(ctx, part, content.CreatedAt)
		if err != nil {
			return errors.Join(err)
		}

		if !domain.FitsOutput(part, usage, stream.Size) {
			answer, done = workloads.OutputAnswer{NextOffset: stream.Size, Stop: true}, true

			return errors.Join(s.records.MarkOutputMissing(ctx, part.InstanceID, part.Stream))
		}

		return errors.Join(s.records.BeginContent(ctx, content))
	})

	return answer, done, errors.Join(err)
}

// commit makes a part's content available, appends the part and moves the
// stream's end, all in one transaction.
func (s *ContentService) commit(
	ctx context.Context, part workloads.OutputPart, contentID, nuid string,
) (workloads.OutputAnswer, error) {
	var answer workloads.OutputAnswer

	now := s.now()

	err := s.records.InTx(ctx, func(ctx context.Context) error {
		var (
			done bool
			err  error
		)

		answer, done, _, err = s.place(ctx, part)

		switch {
		case err != nil:
			return err
		// Another request stored the part meanwhile, or the stream ended.
		case done:
			return errors.Join(s.records.DiscardContent(ctx, contentID, now))
		}

		err = s.records.CompleteContent(ctx, contentID, nuid, now)
		if err != nil {
			return errors.Join(err)
		}

		answer = workloads.OutputAnswer{NextOffset: part.Offset + part.Size, Stop: false}

		err = s.records.AppendPart(ctx, part, contentID)
		if err != nil {
			return errors.Join(err)
		}

		// Whatever else was being written to this stream was for the same offset,
		// so it can't be stored anymore, and doesn't count against a limit.
		return errors.Join(s.records.DiscardStreamContent(ctx, part.InstanceID, part.Stream, now))
	})

	return answer, errors.Join(err)
}

// place locks the instance of a part and says where the part goes, with its stream.
func (s *ContentService) place(ctx context.Context, part workloads.OutputPart) (
	workloads.OutputAnswer, bool, workloads.Output, error,
) {
	var (
		none   workloads.OutputAnswer
		stream workloads.Output
		worker domain.WorkerRow
		stored *workloads.StoredPart
	)

	instance, err := s.records.LockInstance(ctx, part.InstanceID)
	if err == nil && instance.WorkerID != part.WorkerID {
		err = workloads.ErrWorkloadNotFound
	}

	if err == nil {
		worker, err = s.records.ReadWorkerRow(ctx, part.WorkerID)
	}

	if err == nil {
		stored, err = s.records.OutputPart(ctx, part)
	}

	if err != nil {
		return none, false, stream, errors.Join(err)
	}

	stream = instance.Stdout
	if part.Stream == workloads.Stderr {
		stream = instance.Stderr
	}

	claim := workloads.Claim{
		InstanceID: part.InstanceID, WorkerID: part.WorkerID,
		Run: part.Run, Reservation: part.Reservation,
	}
	answer, done, err := domain.PlacePart(
		part, domain.Hold(domain.OutputMessage, instance, worker, claim), stored, stream,
	)

	return answer, done, stream, errors.Join(err)
}

// ReadOutput returns the bytes of a stream from the query's offset, at most as
// many as it asks for. It checks the size and digest of every part that it takes
// bytes from. A part that's damaged or gone is an error, never a shorter answer.
func (s *ContentService) ReadOutput(
	ctx context.Context, query workloads.OutputQuery,
) (workloads.OutputSlice, error) {
	var none workloads.OutputSlice

	output, parts, err := s.records.OutputParts(ctx, query)
	if err != nil {
		return none, err
	}

	if query.Offset > output.Size {
		return none, workloads.ErrOutputOffset
	}

	end := min(query.Offset+query.Size, output.Size)
	data := make([]byte, 0, end-query.Offset)
	next := query.Offset

	for _, part := range parts {
		// Each part has to go on where the bytes so far end.
		if next >= end || part.Offset > next {
			break
		}

		stored, err := s.readPart(ctx, part)
		if err != nil {
			return none, fmt.Errorf("read the part at %d: %w", part.Offset, err)
		}

		upTo := min(end, part.Offset+part.Size)
		data = append(data, stored[next-part.Offset:upTo-part.Offset]...)
		next = upTo
	}

	if next != end {
		return none, fmt.Errorf("no part at %d: %w", next, workloads.ErrContentDamaged)
	}

	return workloads.OutputSlice{Data: data, End: end, State: output.State()}, nil
}

// readPart returns a part's bytes once they have its size and digest.
func (s *ContentService) readPart(ctx context.Context, part workloads.StoredPart) ([]byte, error) {
	data, err := s.objects.Get(ctx, part.ObjectName, part.ObjectNUID, part.Size)
	if err != nil {
		return nil, errors.Join(err)
	}

	if int64(len(data)) != part.Size || domain.Digest(data) != part.Digest {
		return nil, workloads.ErrContentDamaged
	}

	return data, nil
}

// AdmitPatch says whether a worker may send a patch, before its bytes arrive. It
// fails as [ContentService.StorePatch] does for a sender that doesn't hold the
// instance, and for another digest than the stored one. StorePatch asks again.
func (s *ContentService) AdmitPatch(ctx context.Context, upload workloads.PatchUpload) error {
	return errors.Join(s.records.InTx(ctx, func(ctx context.Context) error {
		_, err := s.placePatch(ctx, upload, domain.PatchSizeUnsent)

		return err
	}))
}

// StorePatch stores the workspace patch of a claimed instance. A repeat with
// the same digest succeeds without writing a second object.
func (s *ContentService) StorePatch(
	ctx context.Context, upload workloads.PatchUpload, body io.Reader,
) error {
	content, data, err := s.preparePatch(ctx, upload.Digest, body)
	if err != nil {
		return err
	}

	var done bool

	err = s.records.InTx(ctx, func(ctx context.Context) error {
		var txErr error

		done, txErr = s.placePatch(ctx, upload, content.Size)
		if txErr != nil || done {
			return txErr
		}

		return errors.Join(s.records.BeginContent(ctx, content))
	})
	if err != nil || done {
		return errors.Join(err)
	}

	err = s.commitPatch(ctx, upload, content, data)
	if err != nil {
		return s.release(ctx, content, err)
	}

	return nil
}

func (s *ContentService) preparePatch(
	ctx context.Context, digest string, body io.Reader,
) (workloads.Content, []byte, error) {
	var none workloads.Content

	data, err := io.ReadAll(io.LimitReader(body, workloads.MaxPatchSize+1))

	switch {
	case len(data) > workloads.MaxPatchSize:
		return none, nil, workloads.ErrContentTooLarge
	case err != nil:
		return none, nil, workloads.ErrContentSize
	case domain.Digest(data) != digest:
		return none, nil, workloads.ErrContentDigest
	}

	content, err := s.describe(ctx, data)
	content.Kind = workloads.PatchContent

	return content, data, err
}

func (s *ContentService) commitPatch(
	ctx context.Context, upload workloads.PatchUpload, content workloads.Content, data []byte,
) error {
	nuid, err := s.write(ctx, content, data)
	if err != nil {
		return err
	}

	now := s.now()

	return errors.Join(s.records.InTx(ctx, func(ctx context.Context) error {
		done, err := s.placePatch(ctx, upload, content.Size)
		switch {
		case err != nil:
			return err
		case done:
			return errors.Join(s.records.DiscardContent(ctx, content.ID, now))
		}

		err = s.records.CompleteContent(ctx, content.ID, nuid, now)
		if err == nil {
			err = s.records.SavePatch(ctx, upload.InstanceID, content)
		}

		return errors.Join(err)
	}))
}

func (s *ContentService) placePatch(
	ctx context.Context, upload workloads.PatchUpload, size int64,
) (bool, error) {
	var worker domain.WorkerRow

	var stored *workloads.PatchRef

	instance, err := s.records.LockInstance(ctx, upload.InstanceID)
	if err == nil && instance.WorkerID != upload.WorkerID {
		err = workloads.ErrWorkloadNotFound
	}

	if err == nil {
		worker, err = s.records.ReadWorkerRow(ctx, upload.WorkerID)
	}

	if err == nil {
		stored, err = s.records.PatchRef(ctx, upload.InstanceID)
	}

	if err != nil {
		return false, errors.Join(err)
	}

	done, err := domain.PlacePatch(size, upload.Digest,
		domain.Hold(domain.OutputMessage, instance, worker, upload.Claim), stored)

	return done, errors.Join(err)
}

// ReadPatch returns the stored patch of an instance of the project's workload, once it
// has its recorded size and digest.
func (s *ContentService) ReadPatch(
	ctx context.Context, workloadID, instanceID string,
) ([]byte, error) {
	patch, err := s.records.StoredPatch(ctx, s.project, workloadID, instanceID)
	if err != nil {
		return nil, errors.Join(err)
	}

	return s.readPart(ctx, workloads.StoredPart{
		Offset: 0, Size: patch.Size, Digest: patch.Digest,
		ObjectName: patch.ObjectName, ObjectNUID: patch.ObjectNUID,
	})
}
