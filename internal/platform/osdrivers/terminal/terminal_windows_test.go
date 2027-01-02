// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminal_test

import (
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	console "github.com/charmbracelet/x/windows"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/terminal"
)

const childEnv = "AFAKT_WINDOWS_CONSOLE_CHILD"

// The test starts itself again with a console of its own, because CI has none.
func TestConsole(t *testing.T) {
	t.Parallel()

	if os.Getenv(childEnv) != "" {
		readConsole(t)

		return
	}

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	//nolint:gosec // The program that it starts is this test itself.
	cmd := exec.CommandContext(ctx, program, "-test.run=^TestConsole$")

	cmd.Env = append(os.Environ(), childEnv+"=1")
	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.CreationFlags = windows.CREATE_NEW_CONSOLE

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("test in a console of its own: %v\n%s", err, out)
	}
}

func readConsole(t *testing.T) {
	t.Helper()

	input, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = input.Close() }()

	handle := int(input.Fd())

	err = terminal.Check(handle)
	if err != nil {
		t.Fatal(err)
	}

	var focus console.InputRecord

	focus.EventType = console.FOCUS_EVENT

	held := key('h', true)
	held.Event[4] = 3

	for _, test := range []struct {
		events []console.InputRecord
		want   string
	}{
		{nil, ""},
		{[]console.InputRecord{focus}, ""},
		{[]console.InputRecord{held}, "hhh"},
		{[]console.InputRecord{focus, key('z', false), key('a', true), key(0xD83D, true), key(0xDE00, true)}, "a😀"},
		{[]console.InputRecord{key(0xD83D, true)}, "\uFFFD"},
		{[]console.InputRecord{altUp(0), altUp(0xD83D), altUp(0xDE00), altUp(0x20AC)}, "😀€"},
	} {
		if len(test.events) > 0 {
			press(t, input.Fd(), test.events)
		}

		buf := make([]byte, 32)

		count, err := terminal.Read(handle, 150*time.Millisecond, buf)
		if string(buf[:count]) != test.want || err != nil {
			t.Errorf("read %q: %v; want %q", buf[:count], err, test.want)
		}
	}

	openConsole(t, input)
}

// Open needs one standard stream that's a console. With three pipes, it fails although
// the program has a console, as one that an SSH server hides.
func openConsole(t *testing.T, input *os.File) {
	t.Helper()

	output, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}

	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _, _, _ = output.Close(), read.Close(), write.Close() }()

	stdin, stdout, stderr := os.Stdin, os.Stdout, os.Stderr
	defer func() { os.Stdin, os.Stdout, os.Stderr = stdin, stdout, stderr }()

	for name, test := range map[string]struct {
		in, out, err *os.File
		opens        bool
	}{
		"three pipes":               {read, write, write, false},
		"standard input a console":  {input, write, write, true},
		"standard output a console": {read, output, write, true},
		"standard error a console":  {read, write, output, true},
	} {
		os.Stdin, os.Stdout, os.Stderr = test.in, test.out, test.err
		keyboard, screen, err := terminal.Open()
		os.Stdin, os.Stdout, os.Stderr = stdin, stdout, stderr

		if (err == nil) != test.opens {
			t.Errorf("%s: %v", name, err)
		}

		if err == nil {
			_, _ = keyboard.Close(), screen.Close()
		}
	}
}

// key returns the event of a key with a UTF-16 unit, as KEY_EVENT_RECORD lays it out.
func key(unit uint16, down bool) console.InputRecord {
	var event console.InputRecord

	event.EventType = console.KEY_EVENT
	event.Event[4] = 1 // How often the key repeats.

	if down {
		event.Event[0] = 1
	}

	binary.LittleEndian.PutUint16(event.Event[10:], unit)

	return event
}

// altUp returns the release of Alt, which has a character after Alt and its number.
func altUp(unit uint16) console.InputRecord {
	event := key(unit, false)

	binary.LittleEndian.PutUint16(event.Event[6:], windows.VK_MENU)

	return event
}

// press puts events into the queue of a console, as a keyboard does.
func press(t *testing.T, input uintptr, events []console.InputRecord) {
	t.Helper()

	var written uint32

	//nolint:gosec // No library has this call, and it takes only addresses.
	done, _, err := windows.NewLazySystemDLL("kernel32.dll").NewProc("WriteConsoleInputW").Call(
		input, uintptr(unsafe.Pointer(&events[0])), uintptr(len(events)), uintptr(unsafe.Pointer(&written)),
	)
	if done == 0 || int(written) != len(events) {
		t.Fatalf("wrote %d of %d events: %v", written, len(events), err)
	}
}
