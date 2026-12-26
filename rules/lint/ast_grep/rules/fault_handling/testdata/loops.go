// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package fixture

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"time"

	"go.tbhb.dev/afakt/internal/support/faults"
)

func endsOnceItWorks(ctx context.Context) {
	for range 3 { // want fault-handling-003
		err := connect(ctx)
		if err == nil {
			break
		}

		time.Sleep(time.Second)
	}
}

func goesOnAfterAFailure(ctx context.Context) {
	for { // want fault-handling-003
		err := connect(ctx)
		if err != nil {
			time.Sleep(time.Second)

			continue
		}

		return
	}
}

func looksInTheClause(ctx context.Context) {
	err := connect(ctx)
	for i := 0; i < 3 && err != nil; i++ { // want fault-handling-003
		time.Sleep(time.Second)

		err = connect(ctx)
	}
}

func waitsForATicker(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()

	for { // want fault-handling-003
		if connect(ctx) == nil {
			break
		}

		<-ticker.C
	}
}

func looksInTheCondition(ctx context.Context) {
	for connect(ctx) != nil { // want fault-handling-003
		time.Sleep(time.Second)
	}
}

func looksInTheConditionWithoutArguments() {
	for request() != nil { // want fault-handling-003
		time.Sleep(time.Second)
	}
}

func selects(ctx context.Context) error {
	for { // want fault-handling-003
		err := connect(ctx)
		if err == nil {
			return nil
		}

		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Second):
		}
	}
}

func looksAtTheKindOfError(ctx context.Context) error {
	for { // want fault-handling-003
		err := connect(ctx)
		if !errors.Is(err, errBusy) {
			return err
		}

		select {
		case <-ctx.Done():
			return err
		case <-time.After(time.Second):
		}
	}
}

func goesOnForOneKindOfError(ctx context.Context) error {
	for { // want fault-handling-003
		err := connect(ctx)
		if busy(err) {
			time.Sleep(time.Second)

			continue
		}

		return err
	}
}

func rangesOverATicker(ctx context.Context, ticker *time.Ticker) {
	for range ticker.C { // want fault-handling-003
		if connect(ctx) == nil {
			return
		}
	}
}

func switches(ctx context.Context) error {
	for { // want fault-handling-003
		err := connect(ctx)

		switch {
		case err == nil:
			return nil
		case busy(err):
			time.Sleep(time.Second)
		default:
			return err
		}
	}
}

func switchesOnTheError(ctx context.Context) {
	for { // want fault-handling-003
		switch connect(ctx) {
		case nil:
			return
		default:
			time.Sleep(time.Second)
		}
	}
}

func endsInTheElse(ctx context.Context) {
	for { // want fault-handling-003
		err := connect(ctx)
		if err != nil {
			report(err)
		} else {
			break
		}

		time.Sleep(time.Second)
	}
}

func asksInTheInitializer(ctx context.Context) error {
	for { // want fault-handling-003
		err := connect(ctx)
		if _, ok := errors.AsType[*busyError](err); ok {
			time.Sleep(time.Second)

			continue
		}

		return err
	}
}

func triesAgainAfterADeadline(ctx context.Context) error {
	for { // want fault-handling-003
		err := connect(ctx)
		if !errors.Is(err, context.DeadlineExceeded) {
			return err
		}

		time.Sleep(time.Second)
	}
}

func endsInALaterIf(ctx context.Context) {
	for { // want fault-handling-003
		time.Sleep(time.Second)

		err := connect(ctx)
		if err != nil {
			continue
		}

		if ready() {
			return
		}
	}
}

func checksWhatItGot(ctx context.Context) {
	for { // want fault-handling-003
		time.Sleep(time.Second)

		err := connect(ctx)
		if err != nil {
			continue
		}

		if !ready() {
			continue
		}

		return
	}
}

func logsThatItIsNotReady(ctx context.Context) {
	for { // want fault-handling-003
		time.Sleep(time.Second)

		err := connect(ctx)
		if err != nil {
			continue
		}

		if !ready() {
			slog.InfoContext(ctx, "not ready yet")

			continue
		}

		return
	}
}

// A log is no work, whichever logger writes it.
func logsThroughTheDefaultThatItIsNotReady(ctx context.Context) {
	for { // want fault-handling-003
		time.Sleep(time.Second)

		err := connect(ctx)
		if err != nil {
			continue
		}

		if !ready() {
			slog.Default().InfoContext(ctx, "not ready yet")

			continue
		}

		return
	}
}

func logsThroughAFieldThatItIsNotReady(ctx context.Context, s *server) {
	for { // want fault-handling-003
		time.Sleep(time.Second)

		err := connect(ctx)
		if err != nil {
			continue
		}

		if !ready() {
			s.Logger.InfoContext(ctx, "not ready yet")

			continue
		}

		return
	}
}

func triesAgainAfterATimeoutButNotACancel(ctx context.Context) error {
	for { // want fault-handling-003
		err := connect(ctx)
		if !errors.Is(err, context.Canceled) && errors.Is(err, context.DeadlineExceeded) {
			time.Sleep(time.Second)

			continue
		}

		return err
	}
}

// It works after each success, and a separate check ends it.
func beatsUntilTheShutdown(ctx context.Context, ticker *time.Ticker) {
	for {
		<-ticker.C

		err := connect(ctx)
		if err != nil {
			continue
		}

		beat()

		if draining() {
			return
		}
	}
}

// The second call can be the one that's tried again, so an assignment isn't work.
func pingsUntilItIsReady(ctx context.Context) {
	for { // want fault-handling-003
		time.Sleep(time.Second)

		err := connect(ctx)
		if err != nil {
			continue
		}

		err = ping(ctx)

		if ready() {
			return
		}
	}
}

// After a success it goes on, so the return below isn't the end of a retry.
func beatsUntilDrained(ctx context.Context, ticker *time.Ticker) {
	for {
		<-ticker.C

		err := connect(ctx)
		if err != nil {
			continue
		}

		if !draining() {
			beat()

			continue
		}

		return
	}
}

// A later error ends this one, and a success goes on.
func beatsUntilItCannotHandle(ctx context.Context, ticker *time.Ticker) error {
	for {
		<-ticker.C

		err := connect(ctx)
		if err != nil {
			continue
		}

		err = handle()
		if err != nil {
			return err
		}
	}
}

func beatsUntilTheContextEnds(ctx context.Context) {
	for {
		time.Sleep(time.Second)

		err := connect(ctx)
		if err != nil {
			continue
		}

		if ctx.Err() != nil {
			return
		}
	}
}

func heartbeat(ctx context.Context) {
	for ctx.Err() == nil {
		beat()
		time.Sleep(time.Second)
	}
}

// Each tick makes one attempt, and a failed one waits for the next tick.
func beatsOncePerTick(ctx context.Context, ticker *time.Ticker) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		err := connect(ctx)
		if err != nil {
			report(err)

			continue
		}

		beat()
	}
}

func beatsOncePerTickInARange(ctx context.Context, ticker *time.Ticker) {
	for range ticker.C {
		err := connect(ctx)
		if errors.Is(err, context.Canceled) {
			return
		}

		if err != nil {
			report(err)

			continue
		}

		beat()
	}
}

func serve(listener net.Listener) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			time.Sleep(time.Second)

			continue
		}

		go handle(conn)
	}
}

func waitsForItsOwnMachine(ctx context.Context, vm machine) {
	for {
		select {
		case <-vm.done:
			return
		case <-time.After(time.Second):
			if connect(ctx) == nil {
				return
			}
		}
	}
}

func retries(ctx context.Context, limits faults.Options) error {
	return faults.Retry(ctx, limits, connect)
}

// The rule can't see this one, because nothing in the loop looks at an error.
func dropsTheError() {
	for range 3 {
		_ = request()

		time.Sleep(time.Second)
	}
}

// The rule can't see this one either. A call without arguments may be ctx.Err().
func looksAtACallWithoutArguments() {
	for range 3 {
		if request() == nil {
			break
		}

		time.Sleep(time.Second)
	}
}
