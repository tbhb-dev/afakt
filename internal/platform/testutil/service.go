// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package testutil

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"sync"
	"time"
)

const (
	// unreadable is how much of a log that isn't JSON an error shows.
	unreadable = 2048

	// crashWait is how long the error waits for the rest of such a log.
	crashWait = time.Second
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
// when the log ends. A line that isn't JSON, such as the start of a panic, is in
// the error with the text after it.
func AwaitTCP(logs io.Reader) (ServiceLog, <-chan error, error) {
	var seen bytes.Buffer

	decoder := json.NewDecoder(io.TeeReader(logs, &seen))

	for {
		var entry ServiceLog

		err := decoder.Decode(&entry)
		if err != nil {
			return entry, nil, fmt.Errorf(
				"no TCP address in the log: %w%s",
				err,
				unreadableText(
					logs,
					seen.Bytes()[min(int(decoder.InputOffset()), seen.Len()):],
					err,
				),
			)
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

// unreadableText shows the log from the line that the decoder couldn't read,
// with what the service writes in the next second, up to a limit.
func unreadableText(logs io.Reader, read []byte, cause error) string {
	if errors.Is(cause, io.EOF) || errors.Is(cause, io.ErrUnexpectedEOF) {
		return ""
	}

	var (
		lock sync.Mutex
		text = bytes.Clone(read)
	)

	ended := make(chan struct{})

	go func() {
		defer close(ended)

		chunk := make([]byte, unreadable)

		for {
			count, err := logs.Read(chunk)

			lock.Lock()

			text = append(text, chunk[:count]...)

			lock.Unlock()

			if err != nil {
				return
			}
		}
	}()

	select {
	case <-ended:
	case <-time.After(crashWait):
	}

	lock.Lock()
	defer lock.Unlock()

	return fmt.Sprintf(": the log from that line on is %q", text[:min(len(text), unreadable)])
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
