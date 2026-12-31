// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package terminal waits for input at a terminal, sets up its lines, and watches a
// program that uses it.
package terminal

import (
	"os"
	"time"
)

// Open opens the terminal that the program runs at, to read a person's answer and to
// show them the question. It's theirs also while the program's input and output are
// files or pipes. It returns the file of the keyboard and then the one of the screen,
// and fails for a program without a terminal. On Windows, it also fails if none of the
// program's standard input, output and error is a console, because nobody may see the
// console that such a program has. Close both, which can be the same file.
func Open() (*os.File, *os.File, error) { return open() }

// Check returns an error if [Read] can't wait for fd. On Linux and macOS, fd can be too
// high for select. On Windows, it has to be a console.
func Check(fd int) error { return check(fd) }

// Read waits for input at fd for a limited time and reads once. With a wait of 0, it takes
// what's there and returns at once. It returns 0 bytes when none came or a signal arrived,
// and [io.EOF] at the end of the input. Call [Check] first.
//
// On Windows, it reads the characters of the queued key presses and releases of Alt, in
// UTF-8, each as often as its repeat count says, but at most len(buf)/[utf8.UTFMax]
// times. What doesn't fit stays in the queue. buf needs room for [utf8.UTFMax] bytes. If
// only the first half of a surrogate pair is there, Read waits a moment longer for the
// second one. After an error, buf can hold a part of the input.
func Read(fd int, wait time.Duration, buf []byte) (int, error) { return read(fd, wait, buf) }

// KeepLines makes a line feed return to the left edge again, which raw mode turns off.
// So a program can write its lines as usual while the terminal hides what someone types.
// Raw input doesn't change the output on Windows, so it does nothing there.
func KeepLines(fd int) error { return keepLines(fd) }

// ObeyEscapes makes the terminal at fd act on escape codes, and returns a function that
// puts back what it changed. The function is never nil. A Windows console can show the
// codes as text until a program asks. Terminals on Linux and macOS always act on them,
// so it changes nothing there.
func ObeyEscapes(fd int) (func() error, error) { return obeyEscapes(fd) }

// ChildSignal returns the signal for a child that stops or exits, or nil on Windows.
func ChildSignal() os.Signal { return childSignal() }

// ResizeSignal returns the signal that follows a change of the window's size, or nil on
// Windows.
func ResizeSignal() os.Signal { return resizeSignal() }

// CheckChild checks child without collecting an exit, and continues it if it's stopped.
// It returns true once the child has finished. Windows doesn't support it yet.
func CheckChild(child *os.Process) (bool, error) { return checkChild(child) }
