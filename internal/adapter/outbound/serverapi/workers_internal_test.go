// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package serverapi

import (
	"net"
	"testing"
)

func TestWorkers(t *testing.T) {
	t.Parallel()

	asked := make(chan string, 1)
	client, _ := serve(t, func(conn net.Conn) {
		asked <- reply(conn, 200, `{"workers":[{"id":"worker_1","name":"attic"}]}`)
	})

	found, err := client.Workers(t.Context())
	requireOK(t, err)

	if len(found) != 1 || found[0].Name != "attic" {
		t.Errorf("got %+v", found)
	}

	if got := <-asked; got != "GET /api/v1/workers " {
		t.Errorf("asked %q", got)
	}
}
