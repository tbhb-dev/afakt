// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import "go.tbhb.dev/afakt/internal/modules/workloads"

// PlacePart says where a part of a stream goes, for a sender with this [Hold]
// for an output message. stored is the part at the same offset, if there is one,
// and stream is how far the stream is stored. It's done with an answer if there's
// nothing to write: the part is stored already, or the server takes no more of
// the stream. An ended instance takes nothing but a repetition.
func PlacePart(
	part workloads.OutputPart, standing Standing, stored *workloads.StoredPart,
	stream workloads.Output,
) (workloads.OutputAnswer, bool, error) {
	var answer workloads.OutputAnswer

	switch {
	case standing == NotHeld:
		return answer, false, workloads.ErrOutputRefused
	case stored != nil && stored.Size == part.Size && stored.Digest == part.Digest:
		answer.NextOffset = part.Offset + part.Size

		return answer, true, nil
	case stored != nil:
		return answer, false, workloads.ErrOutputConflict
	case standing != Holds:
		return answer, false, workloads.ErrOutputRefused
	case stream.Missing || stream.Sealed:
		answer.NextOffset, answer.Stop = stream.Size, true

		return answer, true, nil
	case part.Offset != stream.Size:
		return answer, false, workloads.ErrOutputConflict
	}

	return answer, false, nil
}

// OutputUsage is what an instance's output already takes.
type OutputUsage struct {
	// Parts counts the stored parts of the part's stream, and Stored the bytes of
	// both streams. Writing is the size of the largest part that's being written
	// to the other stream. Writes to this one are for the same offset as the part,
	// so only one of them can count.
	Parts, Stored, Writing int64
}

// FitsOutput says whether a part at the end of a stream of this size stays within
// the limits of its stream and its instance.
func FitsOutput(part workloads.OutputPart, usage OutputUsage, size int64) bool {
	return part.Size <= MaxOutputPartSize &&
		usage.Parts < MaxOutputStreamParts &&
		size+part.Size <= MaxOutputStreamSize &&
		usage.Stored+usage.Writing+part.Size <= MaxOutputInstanceSize
}

// AdmitPatch says whether a sender with this [Hold] for an output message may
// send the patch with this digest.
func AdmitPatch(digest string, standing Standing, stored *workloads.PatchRef) error {
	switch {
	case standing == NotHeld || (standing != Holds && stored == nil):
		return workloads.ErrPatchRefused
	case stored != nil && stored.Digest != digest:
		return workloads.ErrPatchConflict
	default:
		return nil
	}
}

// PlacePatch says whether a worker's patch upload is already stored or should
// be written, for a sender with this [Hold] for an output message.
func PlacePatch(
	size int64, digest string, standing Standing, stored *workloads.PatchRef,
) (bool, error) {
	err := AdmitPatch(digest, standing, stored)

	switch {
	case err != nil:
		return false, err
	case stored == nil:
		return false, nil
	case stored.Size != size:
		return false, workloads.ErrPatchConflict
	default:
		return true, nil
	}
}
