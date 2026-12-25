// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package llmgateway

// Held returns the bytes that the forwarder counts, and for how many workloads.
func (f *Forwarder) Held() (int64, int) {
	f.memory.mu.Lock()
	defer f.memory.mu.Unlock()

	return f.memory.server, len(f.memory.workloads)
}

// CredentialOf reads a profile's secret value.
var CredentialOf = credentialOf //nolint:gochecknoglobals // For the fuzz test.
