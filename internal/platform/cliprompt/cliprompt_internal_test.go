// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import (
	"context"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"
	"golang.org/x/term"

	terminaldriver "go.tbhb.dev/afakt/internal/platform/osdrivers/terminal"
)

const (
	pause    = 400 * time.Millisecond // Between two parts of the input.
	question = "Go on?"
	warning  = "The paste was cut off. If the rest of it shows up here, delete it and don't press Enter.\r\n" +
		"Your shell runs any line of it that ends in a line break.\r\n"

	// endContext is a part that ends the context instead of typing.
	endContext = ""
	// The names of the two cases that many tables have.
	interrupt  = "Ctrl+C"
	serverGone = "server gone"
)

// console is a pseudo-terminal with a person at it.
//
// Its trials need a real terminal and real time, because only the system can show
// that a terminal is restored, and what the next program reads. That's the
// exception to go-testing-023. The virtual clock covers the exact times in
// TestDiscardTimes. One deadline bounds each trial.
type console struct {
	keyboard, terminal *os.File
	before             *term.State
	deadline           context.Context //nolint:containedctx // It bounds the whole trial.
	ctx                context.Context //nolint:containedctx // It's what the prompt gets.
	cancel             context.CancelCauseFunc
	running            *sync.WaitGroup
	output             chan string
	screen             string // What the person has seen.
}

// openTerminal returns both ends of a new pseudo-terminal. On macOS, an open can
// fail with errno -6 while others open one too, so it tries again.
func openTerminal(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	keyboard, terminal, err := pty.Open()
	for tries := 0; err != nil && tries < 100; tries++ {
		if errors.Is(err, pty.ErrUnsupported) {
			t.Skip(err)
		}

		keyboard, terminal, err = pty.Open()
	}

	check(t, err)

	return keyboard, terminal
}

func openConsole(t *testing.T) *console {
	t.Helper()

	keyboard, terminal := openTerminal(t)

	before, err := term.GetState(int(terminal.Fd()))
	check(t, err)

	// The context of the test ends before its cleanup.
	deadline, stop := context.WithTimeout(context.WithoutCancel(t.Context()), 10*time.Second)
	ctx, cancel := context.WithCancelCause(deadline)
	person := &console{
		keyboard: keyboard, terminal: terminal, before: before,
		deadline: deadline, ctx: ctx, cancel: cancel,
		running: new(sync.WaitGroup), output: make(chan string, 1000), screen: "",
	}

	person.running.Go(func() {
		buf := make([]byte, 1000)

		for {
			count, err := keyboard.Read(buf)
			if err != nil {
				return
			}

			person.output <- string(buf[:count])
		}
	})

	t.Cleanup(func() {
		defer stop()

		// On macOS, closing the keyboard first would wait for its pending read.
		_, _ = terminal.Close(), keyboard.Close()
		done := make(chan struct{})

		go func() { person.running.Wait(); close(done) }()

		await(t, person, done)
	})

	return person
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// await returns the next value of from, and fails the test at the deadline.
//
//nolint:ireturn // The caller picks the type.
func await[T any](t *testing.T, person *console, from <-chan T) T {
	t.Helper()

	var value T

	select {
	case value = <-from:
	case <-person.deadline.Done():
		t.Fatalf("the trial took too long, with %q on the screen", person.screen)
	}

	return value
}

// sees waits until all of the screen is want.
func (c *console) sees(t *testing.T, want string) {
	t.Helper()

	for len(c.screen) < len(want) {
		c.screen += await(t, c, c.output)
	}

	if c.screen != want {
		t.Fatalf("screen %q, want %q", c.screen, want)
	}
}

// types enters the parts with a pause between them.
func (c *console) types(parts ...string) <-chan error {
	typed := make(chan error, 1)

	c.running.Go(func() {
		var failed error

		for i, part := range parts {
			if i > 0 {
				<-time.After(pause)
			}

			if part == endContext {
				c.cancel(errGone)

				continue
			}

			_, err := c.keyboard.WriteString(part)
			failed = errors.Join(failed, err)
		}

		typed <- failed
	})

	return typed
}

// next returns the next input of a terminal. A read can end early without any.
func (c *console) next(t *testing.T, terminal *os.File) string {
	t.Helper()

	buf := make([]byte, 1000)

	for c.deadline.Err() == nil {
		count, err := terminaldriver.Read(int(terminal.Fd()), time.Second, buf)
		check(t, err)

		if count > 0 {
			return string(buf[:count])
		}
	}

	t.Fatal("nothing to read")

	return ""
}

// reads checks what the next program reads.
func (c *console) reads(t *testing.T, want string) {
	t.Helper()

	if got := c.next(t, c.terminal); got != want {
		t.Fatalf("the next program read %q, want %q", got, want)
	}
}

// asking asks something in a session.
type asking func(context.Context, *Session) error

// asks runs ask in a session of its own, until the end of the session.
func (c *console) asks(ask asking, stderr *os.File) <-chan error {
	done := make(chan error, 1)

	c.running.Go(func() {
		session := New(c.terminal, stderr, func() { c.cancel(errGone) })
		err := ask(c.ctx, session)

		session.Close()

		done <- err
	})

	return done
}

// start runs ask, and returns once the prompt is on the screen.
// before is what's on the screen already.
func (c *console) start(t *testing.T, prompt string, ask asking, before ...string) <-chan error {
	t.Helper()

	done := c.asks(ask, c.terminal)
	c.sees(t, strings.Join(before, "")+"\x1b[?2004h"+prompt)

	return done
}

// restored checks the state of the terminal.
func (c *console) restored(t *testing.T) {
	t.Helper()

	after, err := term.GetState(int(c.terminal.Fd()))
	if err != nil || !reflect.DeepEqual(after, c.before) {
		t.Fatalf("the terminal isn't as before: %v", err)
	}
}

// trial asks something at a new terminal, types the parts, and checks the
// terminal, the whole screen and what the next program reads. It returns how long
// the prompt took from the first part on.
func trial(t *testing.T, prompt, shown string, parts []string, ask asking) (time.Duration, error) {
	t.Helper()

	person := openConsole(t)
	done := person.start(t, prompt, ask)
	began := time.Now()
	typed := person.types(parts...)
	err := await(t, person, done)
	took := time.Since(began)

	check(t, await(t, person, typed))
	person.restored(t)
	check(t, await(t, person, person.types("next\n")))
	person.reads(t, "next\n")
	person.sees(t, "\x1b[?2004h"+prompt+shown+"\r\n\x1b[?2004lnext\r\n")

	return took, err
}

func TestConfirm(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		parts      []string
		defaultYes bool
		shown      string
		want       error
	}{
		"yes":             {[]string{"y"}, false, "y", nil},
		"capital yes":     {[]string{"Y"}, false, "y", nil},
		"no":              {[]string{"n"}, true, "n", nil},
		"capital no":      {[]string{"N"}, true, "n", nil},
		"default yes":     {[]string{"\r"}, true, "y", nil},
		"default no":      {[]string{"\r"}, false, "n", nil},
		"line feed":       {[]string{"\n"}, true, "y", nil},
		"other keys":      {[]string{"q \x1b[Ay"}, false, "y", nil},
		"more text":       {[]string{"yn\rmore\r"}, false, "y", nil},
		"answers pasted":  {[]string{start + "y\r\n\x04" + end + "n"}, true, "n", nil},
		"paste after yes": {[]string{"y" + start + "one\r", "two\r" + end}, false, "y", nil},
		interrupt:         {[]string{"\x03"}, true, "", ErrCanceled},
		"Ctrl+D":          {[]string{"\x04"}, true, "", ErrCanceled},
		"Ctrl+C in paste": {[]string{start + "one\r\x03", "two\r" + end}, true, "", ErrCanceled},
		"Ctrl+C, kitty":   {[]string{"\x1b[99;5u"}, true, "", ErrCanceled},
		"Ctrl+C, xterm":   {[]string{"\x1b[27;5;99~"}, true, "", ErrCanceled},
		"Ctrl+D, kitty":   {[]string{"\x1b[100;5u"}, true, "", ErrCanceled},
		"Ctrl+D, xterm":   {[]string{"\x1b[27;5;100~"}, true, "", ErrCanceled},
		serverGone:        {[]string{start + "one\r", endContext, "two\r" + end}, true, "", errGone},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			yes := false
			prompt := question + map[bool]string{true: " [Y/n] ", false: " [y/N] "}[test.defaultYes]
			ask := func(ctx context.Context, s *Session) error {
				var err error

				yes, err = s.Confirm(ctx, question, test.defaultYes)

				return err
			}

			took, err := trial(t, prompt, test.shown, test.parts, ask)
			if !errors.Is(err, test.want) || yes != (test.shown == "y") {
				t.Errorf("got %t, %v", yes, err)
			}

			if len(test.parts) == 1 && took >= 900*time.Millisecond {
				t.Errorf("took %v", took)
			}
		})
	}
}

// Only y or Y answers Agree with yes. Any other key is no.
func TestAgree(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		parts []string
		shown string
		want  error
	}{
		"yes":            {[]string{"y"}, "y", nil},
		"capital yes":    {[]string{"Y"}, "y", nil},
		"no":             {[]string{"n"}, "n", nil},
		"empty":          {[]string{"\r"}, "n", nil},
		"another key":    {[]string{"q"}, "n", nil},
		"a word with y":  {[]string{"why\r"}, "n", nil},
		"a space first":  {[]string{" y"}, "n", nil},
		"an arrow first": {[]string{"\x1b[Ay"}, "y", nil},
		"answers pasted": {[]string{start + "y\r\n" + end + "n"}, "n", nil},
		interrupt:        {[]string{"\x03"}, "", ErrCanceled},
		"Ctrl+D":         {[]string{"\x04"}, "", ErrCanceled},
		serverGone:       {[]string{endContext}, "", errGone},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			yes := false
			ask := func(ctx context.Context, s *Session) error {
				var err error

				yes, err = s.Agree(ctx, question)

				return err
			}

			_, err := trial(t, question+" [y/N] ", test.shown, test.parts, ask)
			if !errors.Is(err, test.want) || yes != (test.shown == "y") {
				t.Errorf("got %t, %v", yes, err)
			}
		})
	}
}

// What somebody typed before the question shows doesn't answer it.
func TestAgreeDropsTypedAhead(t *testing.T) {
	t.Parallel()

	for name, early := range map[string]string{"a line": "y\r", "a key": "y"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			person := openConsole(t)
			check(t, await(t, person, person.types(early)))

			// The terminal shows it before the question, so it has arrived.
			echoed := strings.ReplaceAll(early, "\r", "\r\n")
			person.sees(t, echoed)

			yes := true
			done := person.start(
				t,
				question+" [y/N] ",
				func(ctx context.Context, s *Session) error {
					var err error

					yes, err = s.Agree(ctx, question)

					return err
				},
				echoed,
			)

			check(t, await(t, person, person.types("n")))
			check(t, await(t, person, done))

			if yes {
				t.Error("what was typed before the question answered it")
			}
		})
	}
}

// FuzzConfirm pastes any text, and then types n.
func FuzzConfirm(f *testing.F) {
	f.Fuzz(func(t *testing.T, pasted string) {
		var typed decoder

		// An ESC could end the paste.
		keys := feed(&typed, start+strings.ReplaceAll(pasted, "\x1b", "")+end+"n")

		for i, pressed := range keys {
			answer, err := confirm(pressed, "y")
			if want := map[bool]string{true: "n"}[i == len(keys)-1]; answer != want || err != nil {
				t.Fatalf("%v answers %q, %v", pressed, answer, err)
			}
		}
	})
}

// The rest of the paste comes only after the limit, so it reaches the next program.
func TestLimit(t *testing.T) {
	t.Parallel()

	person := openConsole(t)
	prompt := question + " [y/N] "
	done := person.start(t, prompt, func(ctx context.Context, s *Session) error {
		_, err := s.Confirm(ctx, question, false)

		return err
	})
	began := time.Now()

	check(t, await(t, person, person.types(start+"one\r\x03")))

	err, took := await(t, person, done), time.Since(began)
	if !errors.Is(err, ErrCanceled) || took < time.Second || took >= 1900*time.Millisecond {
		t.Errorf("took %v: %v", took, err)
	}

	person.restored(t)
	person.sees(t, "\x1b[?2004h"+prompt+"\r\n\x1b[?2004l"+warning)

	<-time.After(2*time.Second - time.Since(began))

	check(t, await(t, person, person.types("two\r"+end)))
	person.reads(t, "two\n")
}

func TestPanic(t *testing.T) {
	t.Parallel()

	var recovered any

	_, err := trial(t, question, "", []string{"x"}, func(ctx context.Context, s *Session) error {
		defer func() { recovered = recover() }()

		return s.run(ctx, question, false, func(key) (bool, error) {
			_, _ = io.WriteString(s.stderr, "\n") // As the message of the panic would.

			panic("handler")
		})
	})
	if recovered != "handler" || err != nil {
		t.Errorf("recovered %v, %v", recovered, err)
	}
}

func TestRefuses(t *testing.T) {
	t.Parallel()

	person := openConsole(t)
	text := strings.NewReader("y")

	input, typed, err := os.Pipe()
	check(t, err)

	defer func() { _ = input.Close() }()

	_, err = typed.WriteString("y")
	check(t, err)
	check(t, await(t, person, person.types("next\n", endContext)))

	for name, test := range map[string]struct {
		ctx    context.Context //nolint:containedctx // Each trial has its own.
		in     io.Reader
		stderr io.Writer
		want   error
	}{
		"input pipe":    {t.Context(), input, person.terminal, ErrInteractiveRequired},
		"input no file": {t.Context(), text, person.terminal, ErrInteractiveRequired},
		"error pipe":    {t.Context(), person.terminal, typed, ErrInteractiveRequired},
		"error no file": {t.Context(), person.terminal, io.Discard, ErrInteractiveRequired},
		"context ended": {person.ctx, person.terminal, person.terminal, errGone},
	} {
		yes, err := New(test.in, test.stderr, nil).Confirm(test.ctx, question, true)
		if yes || !errors.Is(err, test.want) {
			t.Errorf("%s: got %t, %v", name, yes, err)
		}
	}

	_ = typed.Close()

	left, err := io.ReadAll(input)
	if string(left) != "y" || err != nil || text.Len() != 1 {
		t.Errorf("the pipe has %q, the text %d bytes: %v", left, text.Len(), err)
	}

	person.restored(t)
	person.reads(t, "next\n")
	person.sees(t, "next\r\n")
}
