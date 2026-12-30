// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

var errOutputOffset = errors.New("unexpected offset in output acknowledgment")

// sendOutput sends retained output before the end seals the streams. A retry
// uses the same offsets and digests because the supervisor has stopped writing.
func (d *delivery) sendOutput(
	ctx context.Context, claim workloads.Claim, start workloads.Folder, result *workloads.Result,
) error {
	buffer := make([]byte, domain.MaxOutputPartSize)

	for _, stream := range []workloads.Stream{workloads.Stdout, workloads.Stderr} {
		output, err := d.sendStream(ctx, claim, start, stream, buffer)
		if err != nil {
			return fmt.Errorf("send %s: %w", stream, err)
		}

		output.Missing = output.Missing || (start.Marker && result.ExitCode == nil)
		if stream == workloads.Stdout {
			result.Stdout = output
		} else {
			result.Stderr = output
		}
	}

	return nil
}

func (d *delivery) sendStream(
	ctx context.Context, claim workloads.Claim, start workloads.Folder,
	stream workloads.Stream, buffer []byte,
) (workloads.ResultStream, error) {
	var result workloads.ResultStream

	file, err := d.Folders.OpenOutput(ctx, start, stream)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		result.Missing = start.Marker || start.RecordedEnd()

		return result, nil
	case err != nil:
		return result, errors.Join(err)
	}

	defer func() { _ = file.Close() }()

	part := workloads.OutputPart{
		StartID: claim.StartID, WorkerID: claim.WorkerID, Run: claim.Run,
		Reservation: claim.Reservation, Stream: stream, Offset: 0, Size: 0, Digest: "",
	}

	return d.sendParts(ctx, part, file, buffer)
}

func (d *delivery) sendParts(
	ctx context.Context, part workloads.OutputPart, file io.Reader, buffer []byte,
) (workloads.ResultStream, error) {
	var result workloads.ResultStream

	for ctx.Err() == nil {
		count, readErr := io.ReadFull(file, buffer)
		switch {
		case errors.Is(readErr, io.EOF):
			return result, nil
		case readErr != nil && !errors.Is(readErr, io.ErrUnexpectedEOF):
			return result, errors.Join(readErr)
		}

		data := buffer[:count]
		part.Size, part.Digest = int64(count), domain.Digest(data)

		answer, err := d.Ends.AppendOutput(ctx, part, bytes.NewReader(data))
		switch {
		case errors.Is(err, workloads.ErrOutputRefused), err == nil && answer.Stop:
			// The server may already have taken an end whose reply was lost.
			result.Size, result.Missing = part.Offset+part.Size, true

			return result, nil
		case err != nil:
			return result, errors.Join(err)
		case answer.NextOffset != part.Offset+part.Size:
			return result, fmt.Errorf("%w: %d after part at %d with size %d",
				errOutputOffset, answer.NextOffset, part.Offset, part.Size)
		}

		part.Offset, result.Size = answer.NextOffset, answer.NextOffset
	}

	return result, errors.Join(ctx.Err())
}
