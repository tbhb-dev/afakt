// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

// Output is how far one output stream of a start is stored. A stream that
// nothing has arrived for is the zero value.
type Output struct {
	// Size is up to where the stream is complete.
	Size int64
	// Expected is the size that the stream has in the end, once that's known.
	Expected *int64
	// Missing says that a part is gone for good. It never becomes false again.
	Missing bool
	// Sealed says that no more of the stream arrives.
	Sealed bool
}

// StreamState says what became of one output stream.
type StreamState string

// A sealed stream is complete, empty or missing something. Another one is still open.
const (
	StreamOpen     StreamState = "open"
	StreamComplete StreamState = "complete"
	StreamEmpty    StreamState = "empty"
	StreamMissing  StreamState = "missing"
)

// State returns what became of the stream. A sealed stream that doesn't have its
// expected size misses something.
func (o Output) State() StreamState {
	whole := o.Expected != nil && o.Size == *o.Expected

	switch {
	case o.Missing || o.Sealed && !whole:
		return StreamMissing
	case !o.Sealed:
		return StreamOpen
	case o.Size == 0:
		return StreamEmpty
	default:
		return StreamComplete
	}
}

// OutputPart is one part of an output stream, as a worker sends it, with the claim
// that lets the worker send it.
type OutputPart struct {
	StartID, WorkerID string
	// Run is the current one of the worker's program.
	Run, Reservation uint64
	Stream           Stream
	// Offset is where the part's first byte goes in the stream.
	Offset, Size int64
	Digest       string
}

// OutputAnswer says what a worker sends next.
type OutputAnswer struct {
	// NextOffset is where the stream goes on after this part.
	NextOffset int64
	// Stop says that the server takes no more of this stream.
	Stop bool
}

// The errors of an output part.
const (
	// ErrOutputRefused means that the sender doesn't hold this start's claim.
	ErrOutputRefused Error = "output-not-accepted"
	// ErrOutputConflict means that the offset leaves a gap, or has other bytes.
	ErrOutputConflict Error = "output-conflict"
)

// OutputQuery asks for the bytes of one stream of a start from Offset.
type OutputQuery struct {
	ProjectID, WorkloadID, StartID string
	Stream                         Stream
	Offset, Size                   int64
}

// StoredPart is a stored part of a stream and the object that has its bytes.
type StoredPart struct {
	Offset, Size           int64
	Digest                 string
	ObjectName, ObjectNUID string
}

// OutputSlice is what one read of a stream returns.
type OutputSlice struct {
	Data []byte
	// End is the offset after the last byte of Data.
	End   int64
	State StreamState
}

// ErrOutputOffset means that a read starts behind what's stored of the stream.
const ErrOutputOffset Error = "output-offset-past-end"
