// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package port

// EventBus delivers messages to subscribers for the lifetime of the bus.
type EventBus interface {
	Publish(subject string, data []byte) error
	Subscribe(subject string, receive func([]byte)) error
}
