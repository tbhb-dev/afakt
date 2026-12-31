// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workloads

// Output is how far one output stream of an instance is stored. A stream that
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
	InstanceID, WorkerID string
	// Run is the current one of the worker's program.
	Run, Reservation int64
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

// OutputQuery asks for the bytes of one stream of an instance from Offset.
type OutputQuery struct {
	ProjectID, WorkloadID, InstanceID string
	Stream                            Stream
	Offset, Size                      int64
}

// StoredPart is a stored part of a stream and the object that has its bytes.
type StoredPart struct {
	Offset, Size           int64
	Digest                 string
	ObjectName, ObjectNUID string
}

// MaxOutputReadSize is the most output that one read returns.
const MaxOutputReadSize = 1 << 20

// OutputSlice is what one read of a stream returns.
type OutputSlice struct {
	Data []byte
	// End is the offset after the last byte of Data.
	End   int64
	State StreamState
}
