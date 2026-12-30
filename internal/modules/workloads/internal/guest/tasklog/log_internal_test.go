// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package tasklog

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"testing/synctest"
)

const (
	mib    = 1 << 20
	length = 40*mib + 123 // more than the log holds, over several rotations
)

// pattern is output whose bytes tell their positions.
func pattern() []byte {
	data := make([]byte, length)
	for i := range data {
		data[i] = byte(i % 251)
	}

	return data
}

func create(t *testing.T) (*Log, string) {
	t.Helper()

	dir := t.TempDir()

	log, err := Create(dir, "exec")
	if err != nil || log == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test.
	}

	return log, dir
}

func attach(t *testing.T, log *Log, from uint64) *Reader {
	t.Helper()

	reader, err := log.Attach(from)
	if err != nil || reader == nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test.
	}

	return reader
}

// fill writes the pattern and closes the log.
func fill(t *testing.T, log *Log) {
	t.Helper()

	n, err := log.Writer(Stdout).Write(pattern())
	if err != nil || n != length {
		t.Errorf("write: %d of %d bytes: %v", n, length, err)
	}

	log.Close()
}

type readFunc func([]byte) (int, error)

func (read readFunc) Read(data []byte) (int, error) { return read(data) }

// read reads up to count bytes, or to the end of the log.
func read(t *testing.T, reader *Reader, count int) []byte {
	t.Helper()

	got, err := io.ReadAll(io.LimitReader(readFunc(func(data []byte) (int, error) {
		_, size, err := reader.Read(t.Context(), data)

		return size, err
	}), int64(count)))
	if err != nil {
		t.Error(err)
	}

	return got
}

// onDisk is the size of the log's files.
func onDisk(t *testing.T, dir string) int64 {
	t.Helper()

	var total int64

	for _, name := range []string{"exec.0", "exec.1"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err != nil || info == nil {
			panic(name)
		}

		total += info.Size()
	}

	return total
}

// limit is the most output that the files hold, with room for record headers.
const limit = 16*mib + 1024

func TestAttachedReadersGetEverything(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		log, dir := create(t)
		fast, slow := attach(t, log, 0), attach(t, log, 0)

		go fill(t, log)

		got := make(chan []byte)

		go func() { got <- read(t, fast, length) }()

		synctest.Wait() // The writer waits for the slow reader.

		if held := onDisk(t, dir); held > limit || !log.Blocked() {
			t.Errorf("%d bytes on disk, blocked: %v", held, log.Blocked())
		}

		if !bytes.Equal(read(t, slow, length), pattern()) || !bytes.Equal(<-got, pattern()) {
			t.Error("a reader lost output")
		}

		if log.Blocked() {
			t.Error("the finished writer still waits")
		}
	})
}

func TestOldestOutputGoesWithoutReaders(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		log, dir := create(t)
		reader := attach(t, log, 0)

		go fill(t, log)

		got := read(t, reader, mib)

		synctest.Wait() // The writer waits for the reader,
		reader.Close()
		synctest.Wait() // and with none, it has written everything.

		again := attach(t, log, uint64(len(got)))
		rest := read(t, again, length)
		missed := uint64(length - len(got) - len(rest)) //nolint:gosec // Not negative.

		if len(rest) < 8*mib || onDisk(t, dir) > limit || missed == 0 || again.Missed() != missed ||
			!bytes.HasSuffix(pattern(), rest) {
			t.Error("kept, on disk, missed:", len(rest), onDisk(t, dir), again.Missed())
		}
	})
}

func TestStreamsKeepTheirPositions(t *testing.T) {
	t.Parallel()

	log, _ := create(t)
	_, _ = log.Writer(Stdout).Write([]byte("one two "))
	_, _ = log.Writer(Stderr).Write([]byte("oops"))
	reader := attach(t, log, 4)
	buffer := make([]byte, 64)

	for _, want := range []string{"1 two ", "2 oops"} {
		stream, size, err := reader.Read(t.Context(), buffer)
		if got := fmt.Sprint(stream, " ", string(buffer[:size])); err != nil || got != want {
			t.Error("read", got, err)
		}
	}
}

// The errortype analyzer needs this to know how syscall.Errno is used.
var _ error = syscall.Errno(0)

// A write to a full disk fails, and leaves the log as it was.
func TestFullDisk(t *testing.T) {
	t.Parallel()

	full, err := os.OpenFile("/dev/full", os.O_RDWR, 0)
	if err != nil {
		t.Skip("no /dev/full:", err)
	}

	log, err := Create(t.TempDir(), "exec")

	if err != nil || log == nil {
		t.Fatal(err)

		return // nilaway doesn't see that Fatal ends the test.
	}

	defer func() { _ = full.Close() }()

	file := log.current.file
	log.current.file = full

	written, err := log.Writer(Stdout).Write([]byte("lost"))
	if written != 0 || !errors.Is(err, syscall.ENOSPC) || log.written() != 0 {
		t.Error("write to a full disk:", written, err)
	}

	log.current.file = file

	written, err = log.Writer(Stdout).Write([]byte("kept"))
	if written != 4 || err != nil || log.written() != 4 {
		t.Error("write after it:", written, err)
	}
}
