// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package capture

import (
	"context"
	"errors"
	"sync"
	"time"
)

const (
	// maxOpen is the host's own limit on the tunnels of a guest.
	maxOpen = 64
	// maxPerSecond keeps far below the 512 HEADERS frames in a second at which
	// the host ends a session. Its fixed window can see two seconds of these.
	maxPerSecond = 64
)

// ErrLimit is a connection over the limits of Limit.
var ErrLimit = errors.New("too many connections")

// Limit returns dial with the limits of one guest: at most 64 connections open
// at a time, and at most 64 new ones in any second. It refuses any more at once
// with ErrLimit. A connection counts until its Close.
func Limit(dial DialFunc) DialFunc {
	limits := new(limiter)

	return func(ctx context.Context, name string, port uint16) (Conn, error) {
		if !limits.admit() {
			return nil, ErrLimit
		}

		conn, err := dial(ctx, name, port)
		if err != nil {
			limits.release()

			return nil, err
		}

		return &limited{Conn: conn, release: sync.OnceFunc(limits.release)}, nil
	}
}

type limiter struct {
	mu   sync.Mutex
	open int
	// recent has the times of the last dials, the oldest one at next.
	recent [maxPerSecond]time.Time
	next   int
}

// admit counts one more dial, unless it would pass a limit.
func (l *limiter) admit() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	if l.open >= maxOpen || now.Sub(l.recent[l.next]) < time.Second {
		return false
	}

	l.open++
	l.recent[l.next] = now
	l.next = (l.next + 1) % len(l.recent)

	return true
}

func (l *limiter) release() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.open--
}

// limited is an open connection, which counts until its first Close.
type limited struct {
	Conn

	release func()
}

// Close closes the connection and frees its place.
func (l *limited) Close() error {
	defer l.release()

	return l.Conn.Close() //nolint:wrapcheck // a Conn passes its errors through unchanged
}
