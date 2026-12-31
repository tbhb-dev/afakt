// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"context"
	"errors"
	"net"

	"go.tbhb.dev/afakt/internal/guestclient"
)

var errNoGuest = errors.New("the guest made no connection")

// signIn takes the guest's connections, one at a time, until the TLS handshake of one completes. The guest shows no
// certificate, so this is how the host knows it: that connection is the only one of the boot, also if its session then
// fails, and signIn closes guests. While a handshake runs, no other connection gets a byte. One whose handshake fails,
// or takes too long, costs no boot: the guest dials again, and the supervisor passes each connection on until guests
// ends.
func signIn(
	ctx context.Context, guests net.Listener, identity guestclient.Identity,
) (*guestclient.Session, error) {
	stop := func() { _ = guests.Close() }

	defer context.AfterFunc(ctx, stop)()
	defer stop()

	failed := errNoGuest

	for {
		conn, err := guests.Accept()
		if err != nil {
			return nil, failed
		}

		session, err := guestclient.Connect(ctx, conn, identity)
		if !errors.Is(err, guestclient.ErrHandshake) {
			return session, err
		}

		failed = err
	}
}
