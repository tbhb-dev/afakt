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
