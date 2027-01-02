// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package sockets_test

import (
	"net"
	"testing"
	"unicode/utf8"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/sockets"
)

// The audit log refuses a longer actor, and with it the change that the actor asks for.
func TestSelf(t *testing.T) {
	t.Parallel()

	name, err := sockets.Self()
	if err != nil || name == "" || utf8.RuneCountInString(name) > 32 {
		t.Errorf("this user is %q: %v", name, err)
	}
}

// A connection that isn't there has nobody at the other end, on any system.
func TestNoConnection(t *testing.T) {
	t.Parallel()

	if sockets.CheckPeer(new(net.UnixConn)) == nil || sockets.SameUser(nil) {
		t.Error("a missing connection has a user")
	}
}
