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
	"sync"
	"time"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

var (
	errOutputOffset = errors.New("unexpected offset in output acknowledgment")
	errOutputShort  = errors.New("the output is shorter than a part that was set out")
)

// progress is how far one output stream of an instance is sent. Only the holder of the
// instance's turn uses it.
type progress struct {
	acked   int       // The parts that the server has taken in this run.
	cut     time.Time // When the last short part was cut.
	stopped bool      // The server takes no more of the stream.
}

// progresses keeps the progress of each stream. Its zero value is empty.
type progresses struct {
	mu      sync.Mutex
	streams map[string]*progress
}

func (p *progresses) of(instance workloads.Folder, stream workloads.Stream) *progress {
	p.mu.Lock()
	defer p.mu.Unlock()

	key := instance.InstanceID + " " + string(stream)

	if p.streams == nil {
		p.streams = make(map[string]*progress)
	}

	if p.streams[key] == nil {
		p.streams[key] = new(progress)
	}

	return p.streams[key]
}

// liveOutput sends what a running command has written, so that it can be read
// before the command ends.
func (d *delivery) liveOutput(
	ctx context.Context, claim workloads.Claim, instance workloads.Folder,
) error {
	buffer := make([]byte, domain.MaxOutputPartSize)

	for _, stream := range []workloads.Stream{workloads.Stdout, workloads.Stderr} {
		if d.sent.of(instance, stream).stopped {
			continue
		}

		_, err := d.sendStream(ctx, claim, instance, stream, buffer, false)
		if err != nil {
			return fmt.Errorf("send %s: %w", stream, err)
		}
	}

	return nil
}

// sendOutput sends the rest of the output before the end seals the streams. A
// retry uses the same offsets and digests, because the sizes of the parts last.
func (d *delivery) sendOutput(
	ctx context.Context, claim workloads.Claim, instance workloads.Folder, result *workloads.Result,
) error {
	buffer := make([]byte, domain.MaxOutputPartSize)

	for _, stream := range []workloads.Stream{workloads.Stdout, workloads.Stderr} {
		output, err := d.sendStream(ctx, claim, instance, stream, buffer, true)
		if err != nil {
			return fmt.Errorf("send %s: %w", stream, err)
		}

		// The result has no exit code after a stop, so the folder's record says
		// whether a command that may have run ended with all its output.
		output.Missing = output.Missing || (instance.Marker && instance.ExitCode == nil)

		if stream == workloads.Stdout {
			result.Stdout = output
		} else {
			result.Stderr = output
		}
	}

	return nil
}

// sending is one stream of an instance on its way to the server.
type sending struct {
	part  workloads.OutputPart
	file  io.ReadSeeker
	sizes []int64
	limit int64 // The most bytes of the stream that go.
}

// open reads what's already set out of a stream, and how much of it may go. Both
// streams of an instance share a limit.
func (d *delivery) open(
	ctx context.Context, instance workloads.Folder, stream workloads.Stream, file io.ReadSeeker,
) (sending, error) {
	var out sending

	other := workloads.Stderr
	if stream == workloads.Stderr {
		other = workloads.Stdout
	}

	sizes, err := d.Folders.Parts(ctx, instance, stream)
	if err != nil {
		return out, errors.Join(err)
	}

	taken, err := d.Folders.Parts(ctx, instance, other)
	if err != nil {
		return out, errors.Join(err)
	}

	out.file, out.sizes = file, sizes
	out.limit = min(domain.MaxOutputStreamSize, domain.MaxOutputInstanceSize-total(taken))

	return out, nil
}

// sendStream sends the parts of a stream that the server hasn't taken. While the
// command runs, final is false, and a part that isn't full waits until it's due.
func (d *delivery) sendStream(
	ctx context.Context, claim workloads.Claim, instance workloads.Folder,
	stream workloads.Stream, buffer []byte, final bool,
) (workloads.ResultStream, error) {
	var result workloads.ResultStream

	file, err := d.Folders.OpenOutput(ctx, instance, stream)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		result.Missing = instance.Marker || instance.RecordedEnd()

		return result, nil
	case err != nil:
		return result, errors.Join(err)
	}

	defer func() { _ = file.Close() }()

	out, err := d.open(ctx, instance, stream, file)
	if err != nil {
		return result, err
	}

	out.part = workloads.OutputPart{
		InstanceID: claim.InstanceID, WorkerID: claim.WorkerID, Run: claim.Run,
		Reservation: claim.Reservation, Stream: stream, Offset: 0, Size: 0, Digest: "",
	}

	result, err = d.sendParts(ctx, instance, &out, buffer, final)
	if err != nil || result.Missing || !final || result.Size < out.limit {
		return result, err
	}

	result.Missing, err = omitted(file, result.Size, buffer[:1])

	return result, err
}

// omitted tells a complete stream that ends at the limit from one with a tail
// that doesn't go.
func omitted(file io.ReadSeeker, limit int64, probe []byte) (bool, error) {
	_, err := file.Seek(limit, io.SeekStart)
	if err == nil {
		_, err = io.ReadFull(file, probe)
	}

	if errors.Is(err, io.EOF) {
		return false, nil
	}

	return err == nil, errors.Join(err)
}

func (d *delivery) sendParts(
	ctx context.Context, instance workloads.Folder, out *sending, buffer []byte, final bool,
) (workloads.ResultStream, error) {
	var result workloads.ResultStream

	done := d.sent.of(instance, out.part.Stream)
	result.Size = total(out.sizes[:min(done.acked, len(out.sizes))])

	for ctx.Err() == nil {
		data, err := d.nextPart(ctx, instance, out, buffer, done, final)
		switch {
		case errors.Is(err, errOutputShort):
			// The rest of the file is gone.
			result.Missing = true

			return result, nil
		case err != nil || len(data) == 0:
			return result, err
		}

		part := out.part
		part.Offset, part.Size, part.Digest = result.Size, int64(len(data)), domain.Digest(data)

		answer, err := d.Ends.AppendOutput(ctx, part, bytes.NewReader(data))
		switch {
		case errors.Is(err, workloads.ErrOutputRefused), err == nil && answer.Stop:
			// The server may already have taken an end whose reply was lost.
			done.stopped = true
			result.Size, result.Missing = part.Offset+part.Size, true

			return result, nil
		case err != nil:
			return result, errors.Join(err)
		case answer.NextOffset != part.Offset+part.Size:
			return result, fmt.Errorf("%w: %d after part at %d with size %d",
				errOutputOffset, answer.NextOffset, part.Offset, part.Size)
		}

		done.acked++
		result.Size = answer.NextOffset
	}

	return result, errors.Join(ctx.Err())
}

// nextPart returns the bytes of the first part that the server hasn't taken: one
// that was set out before, or a new one. It returns no bytes if no part is due.
func (d *delivery) nextPart(
	ctx context.Context, instance workloads.Folder, out *sending, buffer []byte,
	done *progress, final bool,
) ([]byte, error) {
	if done.acked >= len(out.sizes) {
		return d.newPart(ctx, instance, out, buffer, done, final)
	}

	size := out.sizes[done.acked]

	count, err := readAt(out.file, total(out.sizes[:done.acked]), buffer[:size])
	if err == nil && int64(count) < size {
		err = errOutputShort
	}

	return buffer[:count], err
}

// newPart cuts the part after those that were set out, and stores its size before
// it returns its bytes.
func (d *delivery) newPart(
	ctx context.Context, instance workloads.Folder, out *sending, buffer []byte,
	done *progress, final bool,
) ([]byte, error) {
	offset := total(out.sizes)
	size := max(0, min(int64(len(buffer)), out.limit-offset))

	count, err := readAt(out.file, offset, buffer[:size])
	if err != nil || count == 0 {
		return nil, err
	}

	if count < len(buffer) && !done.cuts(shortParts(out.sizes), final) {
		return nil, nil
	}

	out.sizes = append(out.sizes, int64(count))

	err = d.Folders.KeepParts(ctx, instance, out.part.Stream, out.sizes)
	if err != nil {
		return nil, errors.Join(err)
	}

	return buffer[:count], nil
}

// readAt reads what the file has from offset, at most as much as into takes. The
// end of the file is no error.
func readAt(file io.ReadSeeker, offset int64, into []byte) (int, error) {
	_, err := file.Seek(offset, io.SeekStart)
	if err != nil {
		return 0, errors.Join(err)
	}

	count, err := io.ReadFull(file, into)
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return count, nil
	}

	return count, errors.Join(err)
}

// cuts says whether a part that isn't full goes now, and notes when one does.
func (p *progress) cuts(sent int, final bool) bool {
	if !final && !domain.ShortOutputPartDue(sent, time.Since(p.cut)) {
		return false
	}

	p.cut = time.Now()

	return true
}

func total(sizes []int64) int64 {
	var sum int64

	for _, size := range sizes {
		sum += size
	}

	return sum
}

func shortParts(sizes []int64) int {
	count := 0

	for _, size := range sizes {
		if size < domain.MaxOutputPartSize {
			count++
		}
	}

	return count
}
