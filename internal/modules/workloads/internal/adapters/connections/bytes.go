// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package connections

import (
	"context"
	"io"
	"sync"
)

// join passes the bytes of a program and its site on both ways, until both directions have ended, one of them breaks,
// or ctx ends.
func join(ctx context.Context, program Stream, site Conn) {
	shut := sync.OnceFunc(func() {
		_ = program.Close()
		_ = site.Close()
	})
	defer shut()
	defer context.AfterFunc(ctx, shut)()

	var sending sync.WaitGroup

	sending.Go(func() { pass(site, program, shut) })
	pass(program, site, shut)
	sending.Wait()
}

// half is one side of a connection, which can end what it receives.
type half interface {
	io.Writer
	CloseWrite() error
}

// pass copies one direction, and passes its end on.
func pass(into half, from io.Reader, broken func()) {
	_, err := io.Copy(into, from)
	if err == nil {
		err = into.CloseWrite()
	}

	if err != nil {
		broken()
	}
}
