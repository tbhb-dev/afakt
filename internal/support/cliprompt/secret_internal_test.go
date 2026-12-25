// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package cliprompt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const hidden = "Paste it, then press Ctrl+D:"

func TestSecret(t *testing.T) {
	t.Parallel()

	full := strings.Repeat("0123456789abcdef", 2048) // 32 KiB.

	for name, test := range map[string]struct {
		parts []string
		value string
		want  error
	}{
		"marks, Enter":         {[]string{start + "a\rb\r\nc" + end + "\r"}, "abc", nil},
		"marks, line feed":     {[]string{start + "de" + end + "\n"}, "de", nil},
		"no marks":             {[]string{"f\rg\r\nh\r\x04"}, "fgh", nil},
		"marks, Ctrl+D":        {[]string{start + "i\rj" + end + "\x04"}, "ij", nil},
		"two pastes":           {[]string{start + "k" + end + start + "l\rm" + end + "\r"}, "klm", nil},
		"Ctrl+D in paste":      {[]string{start + "n\x04", "o\r" + end}, "n", nil},
		"pause in marks":       {[]string{start + "p\r", "q" + end + "\r"}, "pq", nil},
		"pause without marks":  {[]string{"r\r", "s\x04"}, "rs", nil},
		"pause in start mark":  {[]string{start[:4], start[4:] + "t\ru" + end + "\r"}, "tu", nil},
		"pause in end mark":    {[]string{start + "v\rw" + end[:3], end[3:] + "\r"}, "vw", nil},
		"full":                 {[]string{start + full + end + "\r"}, full, nil},
		"full and line breaks": {[]string{start + full[:9] + "\r\n" + full[9:] + "\r" + end + "\r"}, full, nil},
		"too long":             {[]string{start + full + "x" + end + "\r"}, "", ErrTooLong},
		"too long, Backspace":  {[]string{start + full + "x" + end + "\x7f\x7f\r"}, "", ErrTooLong},
		"128 KiB":              {[]string{strings.Repeat(full, 4) + "\x04"}, "", ErrTooLong},
		"Backspace first":      {[]string{"\x7f\bA\x04"}, "A", nil},
		"Backspace":            {[]string{"Bx\x7fC\x04"}, "BC", nil},
		"Backspace, two bytes": {[]string{"Dé\bE\x04"}, "DE", nil},
		"DEL in paste":         {[]string{start + "F\x7f\bG" + end + "\r"}, "FG", nil},
		"sequences":            {[]string{"\x1b[A\x1bOB\x1b]11;rgb:1/2/3\x1b\\H\x04"}, "H", nil},
		"ESC before paste":     {[]string{"\x1b" + start + "I" + end + "\r"}, "I", nil},
		"Ctrl+C":               {[]string{"J\x03"}, "", ErrCanceled},
		"Ctrl+C in paste":      {[]string{start + "K\r\x03", "L\r" + end}, "", ErrCanceled},
		"Ctrl+D alone":         {[]string{"\x04"}, "", ErrCanceled},
		"Ctrl+C, kitty":        {[]string{"O\x1b[99;5u"}, "", ErrCanceled},
		"Ctrl+C, xterm":        {[]string{"P\x1b[27;5;99~"}, "", ErrCanceled},
		"Ctrl+D, kitty":        {[]string{"Q\x1b[100;5u"}, "Q", nil},
		"Ctrl+D, xterm":        {[]string{"R\x1b[27;5;100~"}, "R", nil},
		"Ctrl+D alone, kitty":  {[]string{"\x1b[100;5u"}, "", ErrCanceled},
		"Ctrl+D alone, xterm":  {[]string{"\x1b[27;5;100~"}, "", ErrCanceled},
		"server gone":          {[]string{start + "M\r", endContext, "N\r" + end}, "", errGone},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var value SecretValue

			ask := func(ctx context.Context, s *Session) error {
				var err error

				value, err = s.Secret(ctx, hidden)

				return err
			}

			_, err := trial(t, hidden, "", test.parts, ask)
			if string(value) != test.value || !errors.Is(err, test.want) ||
				(value == nil) != (err != nil) {
				t.Errorf("got %d bytes, %.20q: %v", len(value), []byte(value), err)
			}
		})
	}
}

// A person goes on typing and pasting while the program works, until Ctrl+C ends that and
// it asks again. Nothing of it shows, answers the question, or reaches the next program.
//
// Only a real terminal shows that, so there are 20 sequences and not 1,000.
func TestInputWhileWorking(t *testing.T) {
	t.Parallel()

	pieces := rapid.SliceOfN(rapid.SampledFrom([]string{
		start, end, start + "one\rtwo\r" + end, "three\rfour\r", "y", "\r", "\x04", "\x1a", "\x1c", "\x1b[",
	}), 1, 4)

	for seed := range 20 {
		parts := slices.Concat([]string{start + "token" + end + "\r"}, pieces.Example(seed),
			[]string{"\x03y\r", "z", "z", "z", "n"}) // Dropping the rest can take a second.

		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()

			_, err := trial(t, hidden, "\r\n"+question+" [Y/n] n", parts,
				func(ctx context.Context, s *Session) error {
					value, err := s.Secret(ctx, hidden)
					<-ctx.Done()

					yes, asked := s.Confirm(context.WithoutCancel(ctx), question, true)
					if string(value) != "token" || yes {
						t.Errorf("%q: got %q, %t", parts, []byte(value), yes)
					}

					return errors.Join(err, asked)
				})
			if err != nil {
				t.Errorf("%q: %v", parts, err)
			}
		})
	}
}

// secretOf returns what a hidden prompt has to give for pasted text.
func secretOf(pasted string) ([]byte, error) {
	var want []byte

	for _, char := range []byte(pasted) {
		if char >= ' ' {
			want = append(want, char)
		}
	}

	switch {
	case len(want) == 0:
		return nil, ErrCanceled
	case len(want) > 32<<10:
		return nil, ErrTooLong
	}

	return want, nil
}

// FuzzSecret pastes any text with marks and presses Enter, and without marks and
// presses Ctrl+D. Only that last key ends the input.
func FuzzSecret(f *testing.F) {
	f.Fuzz(func(t *testing.T, pasted string) {
		// These end the paste or the input, or remove a character.
		pasted = strings.NewReplacer("\x1b", "", "\x04", "", "\b", "", "\x7f", "").Replace(pasted)
		want, wantErr := secretOf(pasted)

		for _, input := range []string{start + pasted + end + "\r", pasted + "\x04"} {
			var typed decoder

			secret, keys := newEntry(), feed(&typed, input)

			for i, pressed := range keys {
				done, err := secret.take(pressed)
				if done != (i == len(keys)-1) || done && !errors.Is(err, wantErr) {
					t.Fatalf("%q: key %d ends it: %t, %v", input, i, done, err)
				}
			}

			value, _ := secret.result(wantErr)
			if !bytes.Equal(value, want) {
				t.Fatalf("%q: got %q, want %q", input, []byte(value), want)
			}
		}
	})
}

// The person closes the window before the answer. Only a real terminal shows that
// its end reaches the prompt as an error.
func TestWindowCloses(t *testing.T) {
	t.Parallel()

	for input, ask := range map[string]asking{
		"y": func(ctx context.Context, s *Session) error {
			yes, err := s.Confirm(ctx, hidden, true)
			if yes {
				t.Error("the answer is yes")
			}

			return err
		},
		"token\x04": func(ctx context.Context, s *Session) error {
			value, err := s.Secret(ctx, hidden)
			if value != nil {
				t.Error("got a value")
			}

			return err
		},
	} {
		person := openConsole(t)

		window, stderr := openTerminal(t)

		defer func() { _ = stderr.Close() }()

		done := person.asks(ask, stderr)

		for screen := ""; !strings.Contains(screen, hidden); {
			screen += person.next(t, window)
		}

		check(t, window.Close())
		check(t, await(t, person, person.types(input)))

		if await(t, person, done) == nil {
			t.Errorf("%q: no error", input)
		}

		person.restored(t)
	}
}

func enter(typed *entry, text string) {
	for _, char := range []byte(text) {
		_, _ = typed.take(key{char: char, inPaste: false, pasted: false})
	}
}

func TestBackspaceClears(t *testing.T) {
	t.Parallel()

	typed := newEntry()
	memory := typed.value[:cap(typed.value)]

	enter(typed, "oné\x7f")

	if got := string(memory[:5]); got != "on\x00\x00\x00" {
		t.Errorf("the memory has %q", got)
	}

	value, err := typed.result(nil)
	if err != nil || len(value) == 0 || &value[0] != &memory[0] || string(value) != "on" {
		t.Errorf("got %q, or a copy: %v", []byte(value), err)
	}
}

func TestErrorClears(t *testing.T) {
	t.Parallel()

	typed := newEntry()
	memory := typed.value[:cap(typed.value)]

	enter(typed, strings.Repeat("x", 32<<10))

	if len(memory) != 32<<10 || bytes.IndexByte(memory, 0) >= 0 {
		t.Fatalf("the value left its memory of %d bytes", len(memory))
	}

	typed.value = typed.value[:3]

	value, err := typed.result(errGone)
	if value != nil || !errors.Is(err, errGone) {
		t.Errorf("got %d bytes: %v", len(value), err)
	}

	if !bytes.Equal(memory, make([]byte, 32<<10)) {
		t.Error("the memory isn't clear")
	}
}

func TestSecretIsMasked(t *testing.T) {
	t.Parallel()

	const want = "[hidden input]"

	shows := map[string]func(any) string{
		"JSON": func(value any) string {
			out, err := json.Marshal(value)
			check(t, err)

			return string(out)
		},
		"slog": func(value any) string {
			var out strings.Builder

			slog.New(slog.NewTextHandler(&out, nil)).Info("sign-in", "value", value)

			return out.String()
		},
	}

	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d"} {
		shows[verb] = func(value any) string { return fmt.Sprintf(verb, value) }
	}

	// So long that the middle of a log line belongs to it.
	value := SecretValue(strings.Repeat("0123456789", 30))

	for name, show := range shows {
		bare := show([]byte(value))
		middle := bare[len(bare)/2 : len(bare)/2+24]

		for _, shown := range []any{value, struct{ Token SecretValue }{value}} {
			if out := show(shown); !strings.Contains(out, want) || strings.Contains(out, middle) {
				t.Errorf("%s shows %s", name, out)
			}
		}
	}

	logged := value.LogValue()
	if logged.Kind() != slog.KindString || logged.String() != want ||
		value.String() != want || value.GoString() != want {
		t.Errorf("a method shows %v, %s or %#v", logged, value.String(), value.GoString())
	}
}
