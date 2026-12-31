// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package signals catches the signals that ask a program to end, or to say what it's
// doing.
package signals

import (
	"context"
	"os"
	"os/signal"
	"syscall"
)

// A Signal asks a program to end.
type Signal string

// Interrupt is a Ctrl-C, and Terminate is a SIGTERM.
const (
	Interrupt Signal = "INT"
	Terminate Signal = "TERM"
)

// Driver catches the signals of the system that a program is built for.
type Driver struct{}

// Interrupts gets each Ctrl-C and SIGTERM until the caller calls what it returns. On
// Windows, SIGTERM arrives when the console closes. The channel has room for two, because
// the second one means more than the first. A third signal, which means no more than the
// second, goes nowhere. The channel never closes, and nothing arrives after the stop.
func (Driver) Interrupts() (<-chan Signal, func()) {
	const firstAndSecond = 2

	caught := make(chan os.Signal, firstAndSecond)
	named, relayed := make(chan Signal, firstAndSecond), make(chan struct{})

	signal.Notify(caught, os.Interrupt, syscall.SIGTERM)

	go func() {
		defer close(relayed)

		for sig := range caught {
			select {
			case named <- name(sig):
			default:
			}
		}
	}()

	return named, func() {
		signal.Stop(caught) // It also waits until nothing more can arrive.
		close(caught)
		<-relayed
	}
}

func name(sig os.Signal) Signal {
	if sig == syscall.SIGTERM {
		return Terminate
	}

	return Interrupt
}

// TerminateMeansGone says whether a [Terminate] means that the person's terminal
// is gone, as on Windows, where it arrives when the console closes.
func (Driver) TerminateMeansGone() bool { return terminateMeansGone }

// Hangup returns ctx, also canceled by SIGHUP. The last result is false if SIGHUP can't
// cancel it, because the caller of the program ignores it, as nohup does, or because the
// system doesn't have it.
func (Driver) Hangup(ctx context.Context) (context.Context, context.CancelFunc, bool) {
	return hangup(ctx)
}

// Gone returns a channel that closes at a SIGHUP, for a caller without a context
// of its own, and what ends the watch. The channel is nil if SIGHUP can't close
// it, as [Driver.Hangup] says.
func (d Driver) Gone() (<-chan struct{}, func()) {
	hung, stop, catches := d.Hangup(context.Background())
	if !catches {
		return nil, stop
	}

	return hung.Done(), stop
}

// Quit gets SIGQUIT, which otherwise ends the program, until the caller calls what it
// returns. That also closes the channel. On Windows, nothing ever arrives.
func (Driver) Quit() (<-chan os.Signal, func()) { return quit() }
