// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package hostconn is the guest's end of the guest connection. It dials the
// host, says hello, carries the messages of the control stream, and answers
// the host's calls. It opens CONNECT streams through the host.
//
// A guest has one session. A host that loses it ends the run, so the package
// dials again only until the first session is open.
package hostconn
