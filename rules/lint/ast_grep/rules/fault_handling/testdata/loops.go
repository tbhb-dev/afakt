// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package fixture

import (
	"context"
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

func heartbeat(ctx context.Context) {
	for ctx.Err() == nil {
		beat()
		time.Sleep(time.Second)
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
