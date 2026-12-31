// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package dns

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"
)

const (
	// maxQuery is the most bytes of a query that goes to the host, which refuses a longer one.
	maxQuery = 4096
	// headerSize is the fixed part of a DNS message, which every query and answer has.
	headerSize = 12
	// maxPending is the most queries that wait for the host at once.
	maxPending = 256
	// askLimit is how long a query waits for the host. The host answers within 4 seconds, and the usual C
	// library gives up after 5.
	askLimit = 4500 * time.Millisecond
)

var (
	errQuery = errors.New("not a query that the host takes")
	errBusy  = errors.New("too many queries wait for the host")
)

// Relay passes the queries of the guest's programs to the host, which answers each on one stream. On the stream,
// each query has an ID of the relay's own, because two programs can use the same one. It's safe for concurrent
// use.
type Relay struct {
	limit   time.Duration
	queries chan []byte // what the host hasn't taken yet

	mu      sync.Mutex
	last    uint16
	pending map[uint16]chan []byte
}

// NewRelay returns a Relay.
func NewRelay() *Relay {
	//nolint:exhaustruct_v5 // The mutex starts unlocked, and the first ID is 1.
	return &Relay{
		limit:   askLimit,
		queries: make(chan []byte, maxPending),
		pending: map[uint16]chan []byte{},
	}
}

// Ask has the host answer a query, and returns the host's whole answer with the query's ID. It waits for at most
// 4.5 seconds.
func (r *Relay) Ask(ctx context.Context, query []byte) ([]byte, error) {
	if len(query) < headerSize || len(query) > maxQuery {
		return nil, errQuery
	}

	sent := bytes.Clone(query)

	number, answered, err := r.reserve()
	if err != nil {
		return nil, err
	}

	defer r.release(number)

	binary.BigEndian.PutUint16(sent, number)

	select {
	case r.queries <- sent:
	default:
		return nil, errBusy
	}

	ctx, cancel := context.WithTimeout(ctx, r.limit)
	defer cancel()

	select {
	case answer := <-answered:
		copy(answer, query[:2])

		return answer, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the host's answer: %w", context.Cause(ctx))
	}
}

// NextLookup waits for a query that the host hasn't taken yet.
func (r *Relay) NextLookup(ctx context.Context) ([]byte, error) {
	select {
	case query := <-r.queries:
		return query, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for a query: %w", context.Cause(ctx))
	}
}

// AnswerLookup hands the host's answer to the query that waits for it. Without one, it does nothing.
func (r *Relay) AnswerLookup(answer []byte) {
	if len(answer) < headerSize {
		return
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	number := binary.BigEndian.Uint16(answer)

	if waiting, ok := r.pending[number]; ok {
		delete(r.pending, number) // A second answer finds nothing.

		waiting <- answer // It has room for the one.
	}
}

func (r *Relay) reserve() (uint16, <-chan []byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.pending) >= maxPending {
		return 0, nil, errBusy
	}

	// The count goes on, so that a late answer doesn't find a new query under its ID for a long time.
	r.last++
	for r.pending[r.last] != nil {
		r.last++
	}

	answered := make(chan []byte, 1)
	r.pending[r.last] = answered

	return r.last, answered, nil
}

func (r *Relay) release(number uint16) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.pending, number)
}
