// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package prompttest_test types at the prompts of cliprompt on a real Windows console.
// It's below osdrivers, where code for one system goes, and apart from the driver's own
// package, which cliprompt imports.
package prompttest_test

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"

	console "github.com/charmbracelet/x/windows"

	"go.tbhb.dev/afakt/internal/platform/cli"
	"go.tbhb.dev/afakt/internal/platform/cliprompt"
)

const (
	consoleEnv = "AFAKT_PROMPT_CONSOLE"

	// plainOutput is how a plain console window starts: it shows escape codes as text.
	plainOutput = windows.ENABLE_PROCESSED_OUTPUT | windows.ENABLE_WRAP_AT_EOL_OUTPUT
	// terminalOutput is a console that a program before this one set to read them.
	terminalOutput = plainOutput | windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING

	recordSize = 20      // Of an INPUT_RECORD.
	scratch    = 1 << 16 // More than the largest argument.
	countAt    = scratch - 8

	// The console's screen is wide and tall enough that nothing wraps or scrolls.
	columns, lines = 200, 1000

	ctrlHeld = 0x08 // LEFT_CTRL_PRESSED.
	altHeld  = 0x02 // LEFT_ALT_PRESSED.

	pasteCommand  = 0xfff1 // What the Paste item of a console window's menu sends.
	menuCommand   = 0x0111 // WM_COMMAND.
	unicodeText   = 13     // CF_UNICODETEXT.
	movableMemory = 0x0002 // GMEM_MOVEABLE.

	interruptName = "Ctrl+C"

	// The marks that a terminal puts around a paste, and the keys for Ctrl+C and Ctrl+D.
	pasteStart = "\x1b[200~"
	pasteEnd   = "\x1b[201~"
	ctrlC      = 0x03
	ctrlD      = 0x04
	backspace  = 0x08

	hidden   = "Paste it, then press Ctrl+D:"
	question = "Go on?"
	cutOff   = "The paste was cut off. If the rest of it shows up here, delete it and don't press Enter.\n" +
		"Your shell runs any line of it that ends in a line break."
)

// TestPrompts types at the hidden prompts and confirmations of cliprompt, and reads what
// the console shows. It starts itself again with a console of its own, because CI has
// none.
func TestPrompts(t *testing.T) {
	t.Parallel()

	if os.Getenv(consoleEnv) != "" {
		usePrompts(t)

		return
	}

	program, err := os.Executable()
	check(t, err)

	// The time limit is the new process's own.
	cmd := new(exec.Cmd)
	cmd.Path = program
	cmd.Args = []string{program, "-test.run=^TestPrompts$", "-test.v", "-test.timeout=1m"}

	cmd.Env = append(os.Environ(), consoleEnv+"=1")
	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.CreationFlags = windows.CREATE_NEW_CONSOLE

	out, err := cmd.CombinedOutput()
	t.Logf("%s", out)

	if err != nil {
		t.Fatalf("test in a console of its own: %v", err)
	}
}

func usePrompts(t *testing.T) {
	t.Helper()

	screen := newScreen(t)

	screen.secrets(t)
	screen.confirmations(t)
	screen.whileWorking(t)
	screen.afterPanic(t)
	screen.refusals(t)
	screen.colors(t)
	screen.pasteFromWindow(t)
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// winConsole is the console of this process, with a person at it.
type winConsole struct {
	input, output *os.File
	kernel, user  *windows.LazyDLL
	// memory is outside Go's heap, for the calls that take a bare address.
	memory uintptr
}

func newScreen(t *testing.T) *winConsole {
	t.Helper()

	input, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
	check(t, err)

	output, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	check(t, err)

	memory, err := windows.VirtualAlloc(0, scratch, windows.MEM_COMMIT, windows.PAGE_READWRITE)
	check(t, err)

	t.Cleanup(func() {
		_ = windows.VirtualFree(memory, 0, windows.MEM_RELEASE)
		_, _ = input.Close(), output.Close()
	})

	screen := &winConsole{
		input: input, output: output, memory: memory,
		kernel: windows.NewLazySystemDLL("kernel32.dll"),
		user:   windows.NewLazySystemDLL("user32.dll"),
	}
	call(t, screen.kernel, "SetConsoleScreenBufferSize", output.Fd(), lines<<16|columns)

	return screen
}

// call calls a function that returns 0 when it fails.
func call(t *testing.T, dll *windows.LazyDLL, name string, args ...uintptr) uintptr {
	t.Helper()

	result, _, err := dll.NewProc(name).Call(args...)
	if result == 0 {
		t.Fatalf("%s: %v", name, err)
	}

	return result
}

func copyTo(t *testing.T, address uintptr, data []byte) {
	t.Helper()

	check(t, windows.WriteProcessMemory(
		windows.CurrentProcess(), address, &data[0], uintptr(len(data)), nil,
	))
}

// send puts events into the queue of the console, as a keyboard does.
func (c *winConsole) send(t *testing.T, events []console.InputRecord) {
	t.Helper()

	records := make([]byte, 0, len(events)*recordSize)

	for _, event := range events {
		records = binary.LittleEndian.AppendUint16(records, event.EventType)
		records = append(records, 0, 0)
		records = append(records, event.Event[:]...)
	}

	copyTo(t, c.memory, records)
	call(t, c.kernel, "WriteConsoleInputW", c.input.Fd(), c.memory,
		uintptr(len(events)), c.memory+countAt)
}

func (c *winConsole) info(t *testing.T) windows.ConsoleScreenBufferInfo {
	t.Helper()

	var info windows.ConsoleScreenBufferInfo

	check(t, windows.GetConsoleScreenBufferInfo(windows.Handle(c.output.Fd()), &info))

	return info
}

// screen returns what the console shows from the row first to the cursor.
func (c *winConsole) screen(t *testing.T, first int16) string {
	t.Helper()

	info := c.info(t)

	var rows []string

	for row := int(first); row <= int(info.CursorPosition.Y); row++ {
		width := int(info.Size.X)

		call(t, c.kernel, "ReadConsoleOutputCharacterW", c.output.Fd(), c.memory,
			uintptr(width), uintptr(max(row, 0))<<16, c.memory+countAt)

		cells := make([]byte, 2*width)
		check(t, windows.ReadProcessMemory(
			windows.CurrentProcess(), c.memory, &cells[0], uintptr(len(cells)), nil,
		))

		units := make([]uint16, width)
		for i := range units {
			units[i] = binary.LittleEndian.Uint16(cells[2*i:])
		}

		rows = append(rows, strings.TrimRight(string(utf16.Decode(units)), " \x00"))
	}

	return strings.TrimRight(strings.Join(rows, "\n"), "\n")
}

// shows waits until the console shows want.
func (c *winConsole) shows(t *testing.T, first int16, want string) {
	t.Helper()

	for began := time.Now(); !strings.Contains(c.screen(t, first), want); {
		if time.Since(began) > 5*time.Second {
			t.Fatalf("no %q on the screen: %q", want, c.screen(t, first))
		}

		time.Sleep(10 * time.Millisecond)
	}
}

func (c *winConsole) modes(t *testing.T) [2]uint32 {
	t.Helper()

	var modes [2]uint32

	check(t, windows.GetConsoleMode(windows.Handle(c.input.Fd()), &modes[0]))
	check(t, windows.GetConsoleMode(windows.Handle(c.output.Fd()), &modes[1]))

	return modes
}

// visit is one session at the console.
type visit struct {
	screen      *winConsole
	row         int16
	before      [2]uint32
	done        chan error
	interrupted chan struct{}
}

// visit runs ask in a session of its own, at a console with the output mode mode.
func (c *winConsole) visit(
	t *testing.T,
	mode uint32,
	ask func(context.Context, *cliprompt.Session) error,
) *visit {
	t.Helper()

	check(t, windows.SetConsoleMode(windows.Handle(c.output.Fd()), mode))
	check(t, console.FlushConsoleInputBuffer(console.Handle(c.input.Fd())))

	_, err := c.output.WriteString("\n")
	check(t, err)

	open := &visit{
		screen: c, row: c.info(t).CursorPosition.Y, before: c.modes(t),
		done: make(chan error, 1), interrupted: make(chan struct{}, 1),
	}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)

	go func() {
		defer cancel()

		session := cliprompt.New(c.input, c.output, func() { open.interrupted <- struct{}{} })
		err := ask(ctx, session)

		session.Close()

		open.done <- err
	}()

	return open
}

// end waits for the session, checks the console's modes and screen, and returns the
// error of ask.
func (v *visit) end(t *testing.T, name, shown string) error {
	t.Helper()

	var err error

	select {
	case err = <-v.done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: the prompt didn't end, with %q on the screen",
			name, v.screen.screen(t, v.row))
	}

	if after := v.screen.modes(t); after != v.before {
		t.Errorf("%s: the modes are %#x, want %#x", name, after, v.before)
	}

	if got := v.screen.screen(t, v.row); got != shown {
		t.Errorf("%s: the screen shows %q, want %q", name, got, shown)
	}

	return err
}

// record returns the event of one key with its virtual key code, going down or up.
func record(down bool, virtual, unit uint16, held uint32) console.InputRecord {
	var event console.InputRecord

	event.EventType = console.KEY_EVENT
	event.Event[4] = 1 // How often the key repeats.

	if down {
		event.Event[0] = 1
	}

	binary.LittleEndian.PutUint16(event.Event[6:], virtual)
	binary.LittleEndian.PutUint16(event.Event[10:], unit)
	binary.LittleEndian.PutUint32(event.Event[12:], held)

	return event
}

// stroke presses and releases one key.
func stroke(virtual, unit uint16, held uint32) []console.InputRecord {
	return []console.InputRecord{
		record(true, virtual, unit, held),
		record(false, virtual, unit, held),
	}
}

// typed returns the keys that type text.
func typed(text string) []console.InputRecord {
	events := make([]console.InputRecord, 0, 2*len(text))

	for _, unit := range utf16.Encode([]rune(text)) {
		events = append(events, stroke(0, unit, 0)...)
	}

	return events
}

// numbered types text as a console does for characters that the keyboard's layout
// doesn't have: with Alt and the number pad, where the release of Alt has the
// character.
func numbered(text string) []console.InputRecord {
	events := make([]console.InputRecord, 0, 2*len(text))

	for _, unit := range utf16.Encode([]rune(text)) {
		events = append(events,
			record(true, windows.VK_MENU, 0, altHeld), record(false, windows.VK_MENU, unit, 0))
	}

	return events
}

func ctrlCKey() []console.InputRecord { return stroke('C', ctrlC, ctrlHeld) }

// editingKeys types mno with the keys that edit a line in between.
func editingKeys() []console.InputRecord {
	events := append(typed("mx"), stroke(windows.VK_BACK, backspace, 0)...)
	events = append(events, typed("n")...)

	for _, virtual := range []uint16{
		windows.VK_LEFT, windows.VK_UP, windows.VK_DOWN, windows.VK_RIGHT,
		windows.VK_HOME, windows.VK_END, windows.VK_DELETE,
	} {
		events = append(events, stroke(virtual, 0, 0)...)
	}

	events = append(events, stroke(windows.VK_TAB, '\t', 0)...)

	return append(events, typed("o\x04")...)
}

// secretCase is what a person types at a hidden prompt, and what it returns.
type secretCase struct {
	keys  []console.InputRecord
	value string
	want  error
}

func secretCases() map[string]secretCase {
	return map[string]secretCase{
		"typed": {typed("token-1\x04"), "token-1", nil},
		"marked paste, line breaks": {
			typed(pasteStart + "ab\r\ncd\ref\n" + pasteEnd + "\r"),
			"abcdef",
			nil,
		},
		"plain paste, line breaks": {typed("gh\r\nij\r\x04"), "ghij", nil},
		"outside the basic plane":  {typed("k\U0001F600l\x04"), "k\U0001F600l", nil},
		"Alt and the number pad": {
			append(numbered("\U0001F600€"), typed("\x04")...),
			"\U0001F600€",
			nil,
		},
		"arrows and editing keys": {editingKeys(), "mno", nil},
		interruptName: {
			append(typed("pq"), ctrlCKey()...),
			"",
			cliprompt.ErrCanceled,
		},
		"Ctrl+D without any text":   {stroke('D', ctrlD, ctrlHeld), "", cliprompt.ErrCanceled},
		"Backspace of two bytes":    {append(typed("ré"), typed("\x7fs\x04")...), "rs", nil},
		"escape sequences as typed": {typed("t\x1b[A\x1b[D\x1b[3~u\x04"), "tu", nil},
	}
}

// secrets types at hidden prompts, at a plain console and at one that reads escape
// codes already.
func (c *winConsole) secrets(t *testing.T) {
	t.Helper()

	for _, mode := range []uint32{plainOutput, terminalOutput} {
		for name, test := range secretCases() {
			var value cliprompt.SecretValue

			open := c.visit(t, mode, func(ctx context.Context, s *cliprompt.Session) error {
				var err error

				value, err = s.Secret(ctx, hidden)

				return err
			})
			c.shows(t, open.row, hidden)
			c.send(t, test.keys)

			err := open.end(t, name, hidden)
			if string(value) != test.value || !errors.Is(err, test.want) {
				t.Errorf("%s: got %q, %v, want %q, %v",
					name, []byte(value), err, test.value, test.want)
			}
		}
	}
}

func (c *winConsole) confirmations(t *testing.T) {
	t.Helper()

	for name, test := range map[string]struct {
		keys  []console.InputRecord
		shown string
		want  error
	}{
		"yes":            {typed("y"), "y", nil},
		"Enter":          {stroke(windows.VK_RETURN, '\r', 0), "n", nil},
		"pasted answers": {typed(pasteStart + "y\r\n\x04" + pasteEnd + "n"), "n", nil},
		interruptName:    {ctrlCKey(), "", cliprompt.ErrCanceled},
	} {
		yes := false
		open := c.visit(t, plainOutput, func(ctx context.Context, s *cliprompt.Session) error {
			var err error

			yes, err = s.Confirm(ctx, question, false)

			return err
		})
		c.shows(t, open.row, question)
		c.send(t, test.keys)

		shown := strings.TrimRight(question+" [y/N] "+test.shown, " ")

		err := open.end(t, name, shown)
		if yes != (test.shown == "y") || !errors.Is(err, test.want) {
			t.Errorf("%s: got %t, %v", name, yes, err)
		}
	}
}

// A person types while the program works, presses Ctrl+C to interrupt that, and then
// leaves a paste open.
func (c *winConsole) whileWorking(t *testing.T) {
	t.Helper()

	working, interrupted := make(chan struct{}), make(chan struct{})
	open := c.visit(t, plainOutput, func(ctx context.Context, session *cliprompt.Session) error {
		_, err := session.Secret(ctx, hidden)

		close(working)
		<-interrupted

		yes, asked := session.Confirm(ctx, question, true)
		if yes {
			t.Error("the input while working answered the question")
		}

		return errors.Join(err, asked)
	})

	c.shows(t, open.row, hidden)
	c.send(t, typed("token\x04"))
	<-working
	c.send(t, append(typed("zzz"), ctrlCKey()...))

	select {
	case <-open.interrupted:
	case <-time.After(5 * time.Second):
		t.Error("Ctrl+C while working didn't interrupt")
	}

	close(interrupted)
	c.shows(t, open.row, question)
	c.send(t, append(typed(pasteStart+"one\r"), ctrlCKey()...))

	shown := hidden + "\n" + question + " [Y/n]\n" + cutOff

	err := open.end(t, "while working", shown)
	if !errors.Is(err, cliprompt.ErrCanceled) {
		t.Errorf("while working: %v", err)
	}
}

// A panic between two questions passes the session's deferred Close.
func (c *winConsole) afterPanic(t *testing.T) {
	t.Helper()

	var recovered any

	open := c.visit(t, plainOutput, func(ctx context.Context, session *cliprompt.Session) error {
		defer func() { recovered = recover() }()
		defer session.Close()

		_, err := session.Confirm(ctx, question, false)
		check(t, err)

		panic("after the question")
	})

	c.shows(t, open.row, question)
	c.send(t, typed("y"))

	err := open.end(t, "panic", question+" [y/N] y")
	if recovered == nil || err != nil {
		t.Errorf("recovered %v, %v", recovered, err)
	}
}

func (c *winConsole) refusals(t *testing.T) {
	t.Helper()

	input, output, err := os.Pipe()
	check(t, err)

	defer func() { _, _ = input.Close(), output.Close() }()

	for name, streams := range map[string]struct {
		in     io.Reader
		stderr io.Writer
	}{
		"input pipe": {input, c.output},
		"error pipe": {c.input, output},
	} {
		_, err := cliprompt.New(streams.in, streams.stderr, nil).
			Confirm(t.Context(), question, true)
		if !errors.Is(err, cliprompt.ErrInteractiveRequired) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Colors from outside, such as a workload's output, color the text at a plain console too.
// Each stream of a workload has a writer of its own on the one screen.
func (c *winConsole) colors(t *testing.T) {
	t.Helper()

	check(t, windows.SetConsoleMode(windows.Handle(c.output.Fd()), plainOutput))

	_, err := c.output.WriteString("\n")
	check(t, err)

	row, before := c.info(t).CursorPosition.Y, c.modes(t)
	first, second := cli.NewTerminalText(c.output), cli.NewTerminalText(c.output)

	_, err = first.Write([]byte("\x1b[31mred\x1b[0m\n"))
	check(t, err)
	_, err = second.Write([]byte("\x1b[32mgreen\x1b[0m"))
	check(t, err)
	check(t, first.Flush())
	check(t, second.Flush())

	if got := c.screen(t, row); got != "red\ngreen" {
		t.Errorf("colors: the screen shows %q", got)
	}

	if after := c.modes(t); after != before {
		t.Errorf("colors: the modes are %#x, want %#x", after, before)
	}
}

// copyText puts text on the clipboard.
func (c *winConsole) copyText(t *testing.T, text string) {
	t.Helper()

	units := make([]byte, 0, len(text))

	for _, unit := range utf16.Encode([]rune(text + "\x00")) {
		units = binary.LittleEndian.AppendUint16(units, unit)
	}

	held := call(t, c.kernel, "GlobalAlloc", movableMemory, uintptr(len(units)))
	copyTo(t, call(t, c.kernel, "GlobalLock", held), units)

	// Its result of 0 doesn't say that it failed.
	unlocked, _, err := c.kernel.NewProc("GlobalUnlock").Call(held)
	t.Logf("GlobalUnlock: %d, %v", unlocked, err)

	// The clipboard belongs to the thread that opens it.
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	call(t, c.user, "OpenClipboard", call(t, c.kernel, "GetConsoleWindow"))
	defer call(t, c.user, "CloseClipboard")

	call(t, c.user, "EmptyClipboard")
	call(t, c.user, "SetClipboardData", unicodeText, held)
}

// paste pastes as the menu of the console window does.
func (c *winConsole) paste(t *testing.T) {
	t.Helper()

	window := call(t, c.kernel, "GetConsoleWindow")
	// The window's answer says nothing: the text that arrives does.
	answer, _, err := c.user.NewProc("SendMessageW").Call(window, menuCommand, pasteCommand, 0)
	t.Logf("SendMessageW: %d, %v", answer, err)
}

func (c *winConsole) describeWindow(t *testing.T) {
	t.Helper()

	window := call(t, c.kernel, "GetConsoleWindow")
	length := call(t, c.user, "GetClassNameW", window, c.memory, 64)

	name := make([]byte, 2*length+1)
	check(t, windows.ReadProcessMemory(
		windows.CurrentProcess(), c.memory, &name[0], uintptr(len(name)), nil,
	))

	visible, _, _ := c.user.NewProc("IsWindowVisible").Call(window)
	available, _, _ := c.user.NewProc("IsClipboardFormatAvailable").Call(unicodeText)
	t.Logf("window class %q, visible %d, text on the clipboard %d", name, visible, available)
}

// The console itself turns a paste into keys, here of characters that no keyboard
// layout has together.
func (c *winConsole) pasteFromWindow(t *testing.T) {
	t.Helper()

	c.copyText(t, "v\r\nw\U0001F600é€")
	c.describeWindow(t)

	var value cliprompt.SecretValue

	open := c.visit(t, plainOutput, func(ctx context.Context, s *cliprompt.Session) error {
		var err error

		value, err = s.Secret(ctx, hidden)

		return err
	})
	c.shows(t, open.row, hidden)
	c.paste(t)
	c.send(t, typed("\x04"))

	const want = "vw\U0001F600é€"

	err := open.end(t, "paste from the window", hidden)
	if string(value) != want || err != nil {
		t.Errorf("paste from the window: got %q, %v, want %q", []byte(value), err, want)
	}
}
