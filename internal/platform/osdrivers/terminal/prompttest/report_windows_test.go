// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package prompttest_test

import (
	"errors"
	"fmt"
	"testing"

	"golang.org/x/sys/windows"

	console "github.com/charmbracelet/x/windows"
)

// sendSecret types at a hidden prompt. It returns a diagnostic to run if the test fails.
func (c *winConsole) sendSecret(t *testing.T, name string, keys []console.InputRecord) func() {
	t.Helper()

	if name != altCase {
		c.send(t, keys)

		return func() {}
	}

	modes := c.modes(t)
	c.send(t, keys)

	pending, err := c.pendingInput()

	return func() {
		t.Logf("%s: active input/output modes %#x, Windows build %d",
			name, modes, windows.RtlGetVersion().BuildNumber)
		logInput(t, "sent", keys, nil)
		logInput(t, "still queued after the write", pending, err)
		c.reportInput(t, modes[0], keys)
	}
}

// pendingInput takes a bounded snapshot without taking any events away from the prompt.
func (c *winConsole) pendingInput() ([]console.InputRecord, error) {
	var (
		records [16]console.InputRecord
		count   uint32
	)

	err := console.PeekConsoleInput(
		console.Handle(c.input.Fd()), &records[0], uint32(len(records)), &count,
	)
	if err != nil {
		return nil, fmt.Errorf("peek at the input queue: %w", err)
	}

	return records[:count], nil
}

func logInput(t *testing.T, label string, records []console.InputRecord, err error) {
	t.Helper()

	if err != nil {
		t.Logf("%s: %v", label, err)

		return
	}

	t.Logf("%s (%d records):", label, len(records))

	for _, record := range records {
		if record.EventType == console.KEY_EVENT {
			key := record.KeyEvent()
			t.Logf("  down=%t repeat=%d key=%#x scan=%#x unit=%#x state=%#x",
				key.KeyDown, key.RepeatCount, key.VirtualKeyCode, key.VirtualScanCode, key.Char,
				key.ControlKeyState)
		} else {
			t.Logf("  event type=%#x data=% x", record.EventType, record.Event)
		}
	}
}

// reportInput records how the host queues the same keys with the observed mode.
// The failed prompt has already ended, so no reader can take these events.
func (c *winConsole) reportInput(t *testing.T, mode uint32, keys []console.InputRecord) {
	t.Helper()

	handle := windows.Handle(c.input.Fd())
	before := c.modes(t)[0]

	check(t, windows.SetConsoleMode(handle, mode))

	defer func() {
		check(t, errors.Join(
			console.FlushConsoleInputBuffer(handle),
			windows.SetConsoleMode(handle, before),
		))
	}()

	check(t, console.FlushConsoleInputBuffer(handle))
	c.send(t, keys)

	records, err := c.pendingInput()
	logInput(t, "queued when replayed after the failure", records, err)
}
