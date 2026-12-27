// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testkit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
)

var errStatus = errors.New("unexpected status")

// ServiceLog is the entry that a service logs for each of its listeners.
type ServiceLog struct {
	Service string `json:"service"`
	Source  string `json:"source"`
	Address string `json:"address"`
	// Only a server has these: where its Temporal listens, and its namespace there.
	Temporal  string `json:"temporal"`
	Namespace string `json:"namespace"`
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

// Get returns what the service at address answers for path. Any status but 200 is
// an error.
func Get(ctx context.Context, address, path string) (string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+path, nil)
	if err != nil {
		return "", fmt.Errorf("request %s: %w", path, err)
	}

	//nolint:forbidigo // Only tests use testkit, and they can connect as they like.
	var client http.Client

	answer, err := client.Do(request)
	if err != nil {
		return "", fmt.Errorf("get %s: %w", path, err)
	}

	body, err := io.ReadAll(answer.Body)
	if answer.StatusCode != http.StatusOK {
		err = fmt.Errorf("%w %s: %s", errStatus, answer.Status, body)
	}

	return string(body), errors.Join(err, answer.Body.Close())
}
