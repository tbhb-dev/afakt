// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package stackdump_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"runtime/pprof"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/adapter/outbound/stackdump"
)

const hidden = "made-up-value-in-a-32-byte-array"

func start() time.Time { return time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC) }

//go:noinline
func holdValue(value [32]byte, ready chan<- byte, end <-chan struct{}) {
	ready <- value[0]

	<-end
	runtime.KeepAlive(value)
}

// The dump says where each goroutine is. It has no argument, label or address.
func TestWriteHasNoValues(t *testing.T) {
	t.Parallel()

	ready, end := make(chan byte), make(chan struct{})
	defer close(end)

	for range 40 { // No other stack here has as many.
		go pprof.Do(t.Context(), pprof.Labels(hidden, hidden), func(context.Context) {
			holdValue([32]byte([]byte(hidden)), ready, end)
		})

		<-ready
	}

	file, err := stackdump.Open(t.TempDir(), start())
	if err != nil {
		t.Fatal(err)
	}

	// The second dump replaces the first one, even if that was longer.
	_, err = file.WriteString(strings.Repeat("old ", 1<<20))

	err = errors.Join(err, stackdump.Write(file, start()), stackdump.Write(file, start()))
	text, readErr := os.ReadFile(file.Name())
	err = errors.Join(err, readErr, file.Close())
	first := regexp.MustCompile(`^\d+ goroutines at 2026-12-24T05:00:00Z\n\n` +
		`40 with this stack:\n(.+\n)*\S+\.holdValue stackdump_test\.go:\d+\n`)

	if err != nil || !first.Match(text) ||
		regexp.MustCompile("0x|old |(?s:goroutines at.*goroutines at)|"+hidden).Match(text) {
		t.Errorf("the dump: %v, %.2000s", err, text)
	}
}

// Whatever is in the folder, Open leaves the four dumps that were written last and every
// other file, deletes the rest, and creates a new one. Newest goes by when they were
// written, and not by their names.
func TestOpenKeepsTheNewest(t *testing.T) {
	t.Parallel()

	const first, other = "server-dump-20261224T050000Z", "server-dump-20261224T050000Z.txt.old"

	names := []string{
		first + ".txt", first + "-2.txt", first + "-3.txt", other,
		"server-dump-20261223T050000Z.txt", "server-dump-20261222T050000Z.txt",
		"server-dump-20261221T050000Z.txt",
	}

	rapid.Check(t, func(run *rapid.T) {
		var kept []string // The one that was written last first.

		folder, err := t.TempDir(), error(nil)

		for age, name := range rapid.Permutation(names).Draw(run, "names") {
			path, when := filepath.Join(folder, name), start().Add(-time.Duration(age)*time.Hour)
			size := rapid.SampledFrom([]int{0, 1, 1}).Draw(run, "size")
			err = errors.Join(err, os.WriteFile(path, make([]byte, size), 0o600),
				os.Chtimes(path, when, when))

			if name != other && size > 0 && len(kept) < 4 {
				kept = append(kept, name)
			}
		}

		dumps := stackdump.Folder(folder)
		file, openErr := stackdump.Open(folder, start().In(time.FixedZone("", 3600)))
		newest := dumps.Newest(t.Context(), time.Time{}) + dumps.Newest(t.Context(), start())

		err = errors.Join(err, openErr, file.Close())
		if err != nil || newest != append(kept, "")[0] {
			run.Fatalf("%v, and the newest of %q is %q", err, kept, newest)
		}

		free := slices.DeleteFunc(append(names[:3:3], first+"-4.txt"),
			func(name string) bool { return slices.Contains(kept, name) })
		want := slices.Sorted(slices.Values(append(kept, other, free[0])))

		left, _ := filepath.Glob(filepath.Join(folder, "*"))
		for index := range left {
			left[index] = filepath.Base(left[index])
		}

		if filepath.Base(file.Name()) != free[0] || !slices.Equal(left, want) {
			run.Fatalf("%s is new, left %q, want %q", file.Name(), left, want)
		}
	})
}
