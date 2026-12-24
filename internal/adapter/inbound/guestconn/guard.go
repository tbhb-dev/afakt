// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn

import (
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"time"
)

// ErrLimit reports a guest that sent more than a Guard allows.
var ErrLimit = errors.New("guest exceeded a connection limit")

// Limits on what the guest sends. The per-second ones apply to a fixed window
// that starts with the first frame after the last window ended.
const (
	maxFramesPerSecond  = 4096 // every frame but DATA with a payload and paid window updates
	maxHeaderFragments  = 8
	maxHeaderBlockBytes = 32 << 10
	maxFrameBytes       = 16 << 10

	// Go's client sends a window update for every 4 KiB that it reads, one for
	// the stream and one for the connection. So each of this many bytes that
	// the host sends pays for one WINDOW_UPDATE that doesn't count.
	bytesPerWindowUpdate = 2 << 10
	// The most bytes that are still unpaid for: a 9 MiB connection window.
	maxUnacknowledgedBytes = 9 << 20
)

// The kinds of frame that have a limit of their own.
var perSecond = map[byte]struct { //nolint:gochecknoglobals // a table that nothing changes
	limit int
	name  string
}{
	frameHeaders:  {512, "HEADERS"},     // stream starts and trailers
	frameReset:    {1056, "RST_STREAM"}, // four times the measured peak of 264
	frameSettings: {16, "SETTINGS"},
	framePing:     {32, "PING"}, // but for one right after each reset
}

// HTTP/2 framing, from RFC 9113.
const (
	prefaceBytes     = len("PRI * HTTP/2.0\r\n\r\nSM\r\n\r\n")
	frameHeaderBytes = 9

	frameData         = 0x0
	frameHeaders      = 0x1
	frameReset        = 0x3
	frameSettings     = 0x4
	framePing         = 0x6
	frameWindowUpdate = 0x8
	frameContinuation = 0x9

	flagAck    = 0x1
	flagPadded = 0x8
)

// Guard limits the HTTP/2 frames that a guest sends on one connection. It reads
// each frame header on the way to the HTTP/2 server, passes the bytes through,
// and closes the connection when the guest passes a limit.
//
// Go's HTTP/2 server alone keeps answering some floods for seconds.
type Guard struct {
	net.Conn

	tripped atomic.Pointer[error]
	sent    atomic.Int64 // bytes written to the guest

	// The fields below belong to Read, which has one caller at a time.

	preface int                    // preface bytes still to come
	header  [frameHeaderBytes]byte // the next frame's header, as far as it has arrived
	have    int                    // bytes of header
	payload int                    // payload bytes of this frame still to come
	padded  bool                   // the next payload byte is a DATA frame's padding length
	reset   bool                   // the last frame was a RST_STREAM

	windowStart           time.Time
	frames                int
	kinds                 [framePing + 1]int // frames of each kind in perSecond
	fragments, blockBytes int                // the newest header block
	paid                  int64              // bytes of sent that window updates have used up
}

// NewGuard guards a connection from a guest that speaks HTTP/2 as the client.
// The connection must be at its start, before the client preface.
func NewGuard(conn net.Conn) *Guard {
	//nolint:exhaustruct_v5 // the rest starts at zero
	return &Guard{Conn: conn, preface: prefaceBytes}
}

// Err returns the limit that the guest passed, which wraps ErrLimit, or nil.
func (g *Guard) Err() error {
	if err := g.tripped.Load(); err != nil {
		return *err
	}

	return nil
}

// Read reads from the guest. Once the guest passes a limit, it closes the
// connection and returns only that error.
func (g *Guard) Read(buf []byte) (int, error) {
	err := g.Err()
	if err != nil {
		return 0, err
	}

	read, err := g.Conn.Read(buf)

	limit := g.inspect(buf[:read])
	if limit != nil {
		g.tripped.Store(&limit)
		_ = g.Close() // the limit is the error to report

		return 0, limit
	}

	return read, err //nolint:wrapcheck // a Conn passes io.EOF and timeouts through unchanged
}

// Write writes to the guest, and notes how much it can acknowledge.
func (g *Guard) Write(p []byte) (int, error) {
	g.sent.Add(int64(len(p))) // before the guest can answer

	return g.Conn.Write(p) //nolint:wrapcheck // a Conn passes timeouts through unchanged
}

// acknowledges reports whether data that the host sent accounts for one more
// WINDOW_UPDATE. Without that, a download would pass the limit on frames.
func (g *Guard) acknowledges() bool {
	sent := g.sent.Load()

	g.paid = max(g.paid, sent-maxUnacknowledgedBytes)
	if sent-g.paid < bytesPerWindowUpdate {
		return false
	}

	g.paid += bytesPerWindowUpdate

	return true
}

// inspect follows the frames in data, which can start and end anywhere in one.
//
//nolint:gocognit // one loop over the parts of the stream reads best whole
func (g *Guard) inspect(data []byte) error {
	for len(data) > 0 {
		var used int

		switch {
		case g.preface > 0:
			used = min(g.preface, len(data))
			g.preface -= used
		case g.payload > 0:
			// A DATA frame that is all padding carries no payload.
			if g.padded && g.payload <= 1+int(data[0]) {
				err := g.countFrame()
				if err != nil {
					return err
				}
			}

			used = min(g.payload, len(data))
			g.payload -= used
			g.padded = false
		default:
			used = copy(g.header[g.have:], data)

			g.have += used
			if g.have == frameHeaderBytes {
				g.have = 0

				err := g.frame()
				if err != nil {
					return err
				}
			}
		}

		data = data[used:]
	}

	return nil
}

// frame applies the limits to the frame whose header has just arrived.
//
//nolint:cyclop,gocognit // one branch for each kind of frame
func (g *Guard) frame() error {
	length := int(g.header[0])<<16 | int(g.header[1])<<8 | int(g.header[2])

	kind, flags := g.header[3], g.header[4]

	if length > maxFrameBytes {
		return fmt.Errorf("%w: frame of %d bytes", ErrLimit, length)
	}

	g.payload = length

	if now := time.Now(); now.Sub(g.windowStart) >= time.Second {
		g.windowStart = now
		g.frames, g.kinds = 0, [len(g.kinds)]int{}
	}

	afterReset := g.reset
	g.reset = kind == frameReset

	// Flow control bounds a payload, so only an empty DATA frame counts.
	if kind == frameData && length > 0 {
		g.padded = flags&flagPadded != 0

		return nil
	}

	if kind == frameWindowUpdate && g.acknowledges() {
		return nil
	}

	if kind == frameHeaders {
		g.fragments, g.blockBytes = 0, 0
	}

	if kind == frameHeaders || kind == frameContinuation {
		err := g.fragment(length)
		if err != nil {
			return err
		}
	}

	// Go's client writes a PING right after some resets, to learn whether the
	// host still answers. The limit on resets bounds those.
	if own, ok := perSecond[kind]; ok && (kind != framePing || !afterReset || flags&flagAck != 0) {
		err := count(&g.kinds[kind], own.limit, own.name)
		if err != nil {
			return err
		}
	}

	return g.countFrame()
}

// fragment adds one HEADERS or CONTINUATION frame to the header block. A block
// that never ends passes one of these limits.
func (g *Guard) fragment(length int) error {
	g.blockBytes += length
	if g.blockBytes > maxHeaderBlockBytes {
		return fmt.Errorf("%w: header block over %d bytes", ErrLimit, maxHeaderBlockBytes)
	}

	return count(&g.fragments, maxHeaderFragments, "header block fragment")
}

func (g *Guard) countFrame() error {
	return count(&g.frames, maxFramesPerSecond, "counted")
}

func count(n *int, limit int, what string) error {
	*n++
	if *n > limit {
		return fmt.Errorf("%w: more than %d %s frames", ErrLimit, limit, what)
	}

	return nil
}
