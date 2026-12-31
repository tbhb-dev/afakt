// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminal

import (
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"

	console "github.com/charmbracelet/x/windows"
)

var (
	_           error = windows.Errno(0) // errortype: windows.Errno is compared by value.
	errConsole        = errors.New("console input error")
	errNoDriver       = fmt.Errorf(
		"prompts on Windows aren't supported yet: %w",
		errors.ErrUnsupported,
	)
)

// A console has a name for its input and one for its output. Both need read and write
// access, which the calls that set their modes ask for.
//
// A program can have a console that nobody sees, as an SSH server without a terminal gives
// it, where both names open and no answer ever comes. All three standard handles are pipes
// or files there. At a console that a person sees, at least one of them is the console,
// also with a pipe or 2>nul.
func open() (*os.File, *os.File, error) {
	err := oneConsole(os.Stdin, os.Stdout, os.Stderr)
	if err != nil {
		return nil, nil, fmt.Errorf("find a console that somebody sees: %w", err)
	}

	keyboard, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, fmt.Errorf("open the console's input: %w", err)
	}

	screen, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, errors.Join(
			fmt.Errorf("open the console's output: %w", err),
			keyboard.Close(),
		)
	}

	return keyboard, screen, nil
}

// oneConsole returns nil if one of files is a console.
func oneConsole(files ...*os.File) error {
	var err error

	for _, file := range files {
		err = check(int(file.Fd()))
		if err == nil {
			return nil
		}
	}

	return err
}

func check(terminal int) error {
	var mode uint32

	err := windows.GetConsoleMode(windows.Handle(terminal), &mode)
	if err != nil {
		return fmt.Errorf("check console: %w", err)
	}

	return nil
}

func read(terminal int, wait time.Duration, buf []byte) (int, error) {
	return decode(input{handle: windows.Handle(terminal)}, wait, buf)
}

func keepLines(int) error { return nil }

func obeyEscapes(terminal int) (func() error, error) {
	const wanted = windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING

	var before uint32

	handle := windows.Handle(terminal)

	err := windows.GetConsoleMode(handle, &before)
	if err == nil {
		err = windows.SetConsoleMode(handle, before|wanted)
	}

	if err != nil {
		return func() error { return nil }, fmt.Errorf(
			"turn on the console's escape codes: %w",
			err,
		)
	}

	return func() error { return windows.SetConsoleMode(handle, before) }, nil
}

func childSignal() os.Signal { return nil }

func resizeSignal() os.Signal { return nil }

func checkChild(*os.Process) (bool, error) { return false, errNoDriver }

// input is the queue of a console.
type input struct{ handle windows.Handle }

func (input) now() time.Time { return time.Now() }

func (i input) wait(limit time.Duration) (bool, error) {
	event, err := windows.WaitForSingleObject(i.handle, milliseconds(limit))
	if err != nil {
		return false, fmt.Errorf("wait for console input: %w", err)
	}

	return event == windows.WAIT_OBJECT_0, nil
}

func (i input) queued() (uint32, error) {
	var count uint32

	err := windows.GetNumberOfConsoleInputEvents(i.handle, &count)
	if err != nil {
		return 0, fmt.Errorf("count console input: %w", err)
	}

	return count, nil
}

func (i input) peek() (rune, uint16, error) { return i.first(console.PeekConsoleInput) }

func (i input) drop() error {
	_, _, err := i.first(console.ReadConsoleInput)

	return err
}

// first gets the first event with call, and returns the UTF-16 unit and the repeat count
// of a key press or a release of Alt, or zeros for any other event.
func (i input) first(
	call func(console.Handle, *console.InputRecord, uint32, *uint32) error,
) (rune, uint16, error) {
	var (
		record console.InputRecord
		count  uint32
	)

	err := call(i.handle, &record, 1, &count)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: %w", errConsole, err)
	}

	if count == 0 {
		return 0, 0, errConsole
	}

	key := record.KeyEvent()
	// A character that no key of the layout has, such as one of a paste, can come with
	// the release of Alt, as after Alt and its number on the number pad.
	released := !key.KeyDown && key.VirtualKeyCode != windows.VK_MENU
	if record.EventType != console.KEY_EVENT || released {
		return 0, 0, nil
	}

	return key.Char, key.RepeatCount, nil
}

// milliseconds rounds limit up, and never returns [windows.INFINITE].
func milliseconds(limit time.Duration) uint32 {
	const most = (windows.INFINITE - 1) * time.Millisecond

	return uint32((min(max(limit, 0), most) + time.Millisecond - 1) / time.Millisecond)
}
