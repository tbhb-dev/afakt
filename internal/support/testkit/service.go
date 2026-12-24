// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testkit

import (
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
)

// ServiceLog is the entry that a service logs for each of its listeners.
type ServiceLog struct {
	Service string `json:"service"`
	Source  string `json:"source"`
	Address string `json:"address"`
}

// AwaitTCP reads a service's log up to the entry with a TCP address, whatever
// other listeners it logs before. It then reads the rest in the background, so
// that the service never waits for a reader. The channel gets the result of that
// when the log ends.
func AwaitTCP(logs io.Reader) (ServiceLog, <-chan error, error) {
	decoder := json.NewDecoder(logs)

	for {
		var entry ServiceLog

		err := decoder.Decode(&entry)
		if err != nil {
			return entry, nil, fmt.Errorf("no TCP address in the log: %w", err)
		}

		_, err = netip.ParseAddrPort(entry.Address)
		if err != nil {
			continue
		}

		ended := make(chan error, 1)

		go func() {
			_, err := io.Copy(io.Discard, logs)
			ended <- err
		}()

		return entry, ended, nil
	}
}
