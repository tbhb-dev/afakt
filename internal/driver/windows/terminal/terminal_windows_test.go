// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package terminal

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"

	"golang.org/x/sys/windows"
	"pgregory.net/rapid"
)

const (
	childEnv       = "AFAKT_WINDOWS_CONSOLE_CHILD"
	focusEventType = 0x0010
)

var (
	errFakeRead       = errors.New("fake console failure")
	writeConsoleInput = kernel32.NewProc("WriteConsoleInputW")
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func keyDown(c uint16) inputRecord {
	return inputRecord{eventType: windows.KEY_EVENT, keyDown: 1, repeat: 1, char: c}
}

func fakeAPI(recs []inputRecord, batches []int, fail int) (console, *int, *[]time.Duration) {
	pos, bidx, left, calls, now, waits := 0, 0, 0, 0, time.Time{}, []time.Duration(nil)
	return console{
		wait: func(d time.Duration) (bool, error) {
			waits = append(waits, d)
			if pos < len(recs) {
				return true, nil
			}
			now = now.Add(d)
			return false, nil
		},
		events: func() (uint32, error) {
			n := len(recs) - pos
			if bidx < len(batches) {
				n, bidx = min(n, batches[bidx]), bidx+1
			}
			left = n
			return uint32(n), nil
		},
		next: func() (inputRecord, error) {
			if left <= 0 {
				return inputRecord{}, errConsole
			}
			if calls++; calls == fail {
				return inputRecord{}, errFakeRead
			}
			left, pos = left-1, pos+1
			return recs[pos-1], nil
		},
		now: func() time.Time { return now },
	}, &pos, &waits
}

func TestDecodeProperties(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		recs, units := []inputRecord(nil), []uint16(nil)
		for _, c := range rapid.SliceOfN(rapid.Uint16(), 0, 40).Draw(rt, "u") {
			switch c % 5 {
			case 0:
				recs = append(recs, inputRecord{eventType: windows.KEY_EVENT, char: 'x'})
			case 1:
				recs = append(recs, inputRecord{eventType: focusEventType})
			case 2:
				hi, lo := 0xD800+(c&0x3FF), 0xDC00+(c&0x3FF)
				recs, units = append(recs, keyDown(hi), keyDown(lo)), append(units, hi, lo)
			default:
				recs = append(recs, keyDown(c))
				if c != 0 {
					units = append(units, c)
				}
			}
		}
		buf, pend := make([]byte, rapid.IntRange(utf8.UTFMax, 24).Draw(rt, "buf")), uint16(0)
		api, pos, _ := fakeAPI(recs, rapid.SliceOfN(rapid.IntRange(1, 6), 1, 8).Draw(rt, "b"), 0)
		var got bytes.Buffer
		for *pos < len(recs) || pend != 0 {
			n, err := api.read(20*time.Millisecond, buf, &pend)
			if err != nil {
				rt.Fatalf("read: %v", err)
			}
			got.Write(buf[:n])
		}
		if want := string(utf16.Decode(units)); got.String() != want {
			rt.Fatalf("got %q, want %q", got.String(), want)
		}
	})
}

func TestErrorsAndSurrogates(t *testing.T) {
	t.Parallel()
	recs, buf, pend := []inputRecord(nil), make([]byte, 32), uint16(0)
	for _, r := range "XYZ9Q!" {
		recs = append(recs, keyDown(uint16(r)))
	}
	api, _, _ := fakeAPI(recs, nil, 4)
	n, err := api.read(time.Second, buf, &pend)
	if n != 0 || !errors.Is(err, errFakeRead) || !bytes.Equal(buf, make([]byte, 32)) ||
		strings.ContainsAny(err.Error(), "XYZ9Q!") {
		t.Fatalf("read() = (%d, %v), buf=%q", n, err, buf)
	}
	split := []inputRecord{keyDown(0xD83D), {eventType: focusEventType}, keyDown(0xDE00)}
	api, _, _ = fakeAPI(split, []int{1, 1, 1}, 0)
	if n, err = api.read(200*time.Millisecond, buf, &pend); err != nil || string(buf[:n]) != "😀" {
		t.Fatalf("split pair: %q (%v)", buf[:n], err)
	}
	if Check(-1) == nil || waitMillis(-time.Second) != 0 ||
		waitMillis(500*time.Microsecond) != 1 || waitMillis(1<<63-1) != 1<<32-2 {
		t.Fatal("Check or waitMillis failed")
	}
}

func TestConsoleLiveness(t *testing.T) {
	t.Parallel()
	buf := make([]byte, 32)
	focus := inputRecord{eventType: focusEventType}
	up := inputRecord{eventType: windows.KEY_EVENT, char: 'z'}
	cases := []struct {
		name  string
		waits []time.Duration
		recs  []inputRecord
		want  string
	}{
		{"focus only", []time.Duration{150 * time.Millisecond}, []inputRecord{focus}, ""},
		{"no input", []time.Duration{100 * time.Millisecond}, nil, ""},
		{"mixed input", []time.Duration{150 * time.Millisecond}, []inputRecord{focus, up, keyDown('a'), keyDown(0xD83D), keyDown(0xDE00)}, "a😀"},
		{"lone high", []time.Duration{150 * time.Millisecond, pairWait}, []inputRecord{keyDown(0xD83D)}, "\uFFFD"},
	}
	if os.Getenv(childEnv) != "1" {
		for _, tc := range cases {
			api, _, waits := fakeAPI(tc.recs, nil, 0)
			var saved uint16
			n, err := api.read(tc.waits[0], buf, &saved)
			if err != nil || string(buf[:n]) != tc.want || !slices.Equal(*waits, tc.waits) {
				t.Fatalf("%s: read() = (%q, %v), waits = %v, want %q and %v", tc.name, buf[:n], err, *waits, tc.want, tc.waits)
			}
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		exe, err := os.Executable()
		must(t, err)
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestConsoleLiveness$")
		cmd.Env = append(os.Environ(), childEnv+"=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE}
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("console child: %v\n%s", err, out)
		}
		return
	}
	name, err := windows.UTF16PtrFromString("CONIN$")
	must(t, err)
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	must(t, err)
	defer func() { _ = windows.CloseHandle(h) }()
	must(t, Check(int(h)))
	for _, tc := range cases {
		if len(tc.recs) > 0 {
			var w uint32
			r1, _, callErr := writeConsoleInput.Call(
				uintptr(h), uintptr(unsafe.Pointer(&tc.recs[0])),
				uintptr(len(tc.recs)), uintptr(unsafe.Pointer(&w)),
			)
			if uint32(r1) == 0 || int(w) != len(tc.recs) {
				t.Fatalf("WriteConsoleInputW wrote %d/%d: %v", w, len(tc.recs), callErr)
			}
		}
		n, readErr := Read(int(h), tc.waits[0], buf)
		if readErr != nil || string(buf[:n]) != tc.want {
			t.Fatalf("%s: Read() = (%q, %v), want %q", tc.name, buf[:n], readErr, tc.want)
		}
	}
}
