// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package terminal waits for and reads console key events on Windows.
package terminal

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe" //nolint:depguard // Calls Windows ReadConsoleInputW with struct pointers.

	"golang.org/x/sys/windows"
)

const pairWait = 50 * time.Millisecond

var (
	_          error = windows.Errno(0) // errortype: windows.Errno is compared by value.
	errConsole       = errors.New("console input error")
)

//nolint:gochecknoglobals // kernel32.dll handle and per-handle pending UTF-16 lead.
var (
	kernel32         = windows.NewLazySystemDLL("kernel32.dll")
	readConsoleInput = kernel32.NewProc("ReadConsoleInputW")
	pendingMu        sync.Mutex
	pending          = map[windows.Handle]uint16{}
)

// inputRecord matches Windows INPUT_RECORD (20 bytes) with KEY_EVENT_RECORD.
type inputRecord struct {
	eventType, pad   uint16
	keyDown          int32
	repeat, vk, scan uint16
	char             uint16
	state            uint32
}

type console struct {
	wait   func(time.Duration) (bool, error)
	events func() (uint32, error)
	next   func() (inputRecord, error)
	now    func() time.Time
}

// Check succeeds if terminal is a Windows console handle.
func Check(terminal int) error {
	var mode uint32

	err := windows.GetConsoleMode(windows.Handle(terminal), &mode)
	if err != nil {
		return fmt.Errorf("check console: %w", err)
	}

	return nil
}

// Read waits for console input on terminal for up to wait, then reads queued
// key-down records with ReadConsoleInputW and writes their UTF-8 bytes to buf.
func Read(terminal int, wait time.Duration, buf []byte) (int, error) {
	h := windows.Handle(terminal)
	pendingMu.Lock()
	lead := pending[h]
	delete(pending, h)
	pendingMu.Unlock()

	n, err := console{
		wait: func(d time.Duration) (bool, error) {
			ev, err := windows.WaitForSingleObject(h, waitMillis(d))
			return ev == windows.WAIT_OBJECT_0, err //nolint:wrapcheck // Caller returns console wait error.
		},
		events: func() (uint32, error) {
			var n uint32
			//nolint:wrapcheck // Caller returns console error.
			return n, windows.GetNumberOfConsoleInputEvents(h, &n)
		},
		next: func() (inputRecord, error) {
			rec, n := inputRecord{}, uint32(0)
			//nolint:gosec // Windows expects INPUT_RECORD and count pointers.
			r1, _, err := readConsoleInput.Call(
				uintptr(h), uintptr(unsafe.Pointer(&rec)), 1, uintptr(unsafe.Pointer(&n)),
			)
			if uint32(r1) == 0 || n == 0 {
				return inputRecord{}, fmt.Errorf("%w: %w", errConsole, err)
			}
			return rec, nil
		},
		now: time.Now,
	}.read(wait, buf, &lead)
	if lead != 0 {
		pendingMu.Lock()
		pending[h] = lead
		pendingMu.Unlock()
	}

	return n, err
}

func waitMillis(d time.Duration) uint32 {
	if d <= 0 {
		return 0
	}

	if d >= math.MaxUint32*time.Millisecond {
		return math.MaxUint32 - 1
	}

	return uint32((d + time.Millisecond - 1) / time.Millisecond)
}

func (c console) read(wait time.Duration, buf []byte, saved *uint16) (n int, err error) {
	if len(buf) < utf8.UTFMax {
		return 0, errConsole
	}
	defer func() {
		if err != nil {
			clear(buf[:n])
			n = 0
		}
	}()
	left, lead, deadline, waited := 0, uint16(0), time.Time{}, false
	put := func(r rune) { n += utf8.EncodeRune(buf[n:], r) }
	if code := *saved; code != 0 {
		*saved = 0
		if code < 0xD800 || code > 0xDBFF {
			return utf8.EncodeRune(buf, rune(code)), nil
		}
		lead, deadline = code, c.now().Add(pairWait)
	}
	for {
		for left == 0 {
			if waited && lead == 0 {
				return n, nil
			}
			waited = true
			delay := wait
			if lead != 0 {
				delay = deadline.Sub(c.now())
			}
			ready := delay > 0
			if ready {
				ready, err = c.wait(delay)
			}
			if err != nil || !ready {
				if err == nil && lead != 0 {
					put(utf8.RuneError)
				}
				return n, err
			}
			cnt, evErr := c.events()
			if evErr != nil {
				return n, evErr
			}
			left = int(cnt)
		}
		if lead == 0 && len(buf)-n < utf8.UTFMax {
			return n, nil
		}
		rec, nextErr := c.next()
		if nextErr != nil {
			return n, nextErr
		}
		left--
		if rec.eventType != windows.KEY_EVENT || rec.keyDown == 0 || rec.char == 0 {
			continue
		}
		code := rec.char
		if lead != 0 {
			if code >= 0xDC00 && code <= 0xDFFF {
				put(utf16.DecodeRune(rune(lead), rune(code)))
				lead = 0
				continue
			}
			put(utf8.RuneError)
			lead = 0
			if len(buf)-n < utf8.UTFMax {
				*saved = code
				return n, nil
			}
		}
		if code >= 0xD800 && code <= 0xDBFF {
			lead, deadline = code, c.now().Add(pairWait)
		} else {
			put(rune(code))
		}
	}
}
