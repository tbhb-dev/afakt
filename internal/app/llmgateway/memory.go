// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

import (
	"net/http"
	"sync"
)

const (
	serverLimit   = 512 << 20
	workloadLimit = 128 << 20
	gatewayBusy   = "llm-gateway-busy"
)

// bodyMemory counts the memory for the bodies of all open requests. A body without
// room is refused and never waits, because a request that nobody reads stalls the
// others on its HTTP/2 connection.
type bodyMemory struct {
	mu        sync.Mutex
	server    int64
	workloads map[string]int64 // By workload ID.
}

// open returns two functions for one request of the workload. The first counts more
// bytes, or gives some back if size is negative. The second gives back the rest.
func (m *bodyMemory) open(workloadID string) (func(size int64) error, func()) {
	var held int64

	reserve := func(size int64) error {
		m.mu.Lock()
		defer m.mu.Unlock()

		server, workload := m.server+size, m.workloads[workloadID]+size
		if size > 0 && (server > serverLimit || workload > workloadLimit) {
			return refusal(http.StatusServiceUnavailable, gatewayBusy,
				"the open requests take too much memory, so try again in a second", nil)
		}

		held += size
		m.server, m.workloads[workloadID] = server, workload

		if workload == 0 {
			delete(m.workloads, workloadID)
		}

		return nil
	}

	return reserve, func() { _ = reserve(-held) }
}
