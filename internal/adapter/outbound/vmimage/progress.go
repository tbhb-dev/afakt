// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage

import (
	"fmt"
	"io"
	"time"
)

const (
	megabyte    = 1e6
	redrawAfter = 200 * time.Millisecond
)

// meter tells a person how much of one image has arrived. It writes nothing
// when every part is cached.
type meter struct {
	out         io.Writer
	label       string
	total, done int64
	drawn       time.Time
}

// Write counts bytes as they arrive.
func (m *meter) Write(data []byte) (int, error) {
	m.done += int64(len(data))

	// Manifests arrive before the size of the image is known.
	if m.total > 0 && time.Since(m.drawn) >= redrawAfter {
		m.draw()
	}

	return len(data), nil
}

// add counts bytes that needed no transfer now.
func (m *meter) add(count int64) { m.done += count }

func (m *meter) draw() {
	if m.out == nil {
		return
	}

	m.drawn = time.Now()
	_, _ = fmt.Fprintf(m.out, "\rFetching %s: %.1f of %.1f MB",
		m.label, float64(min(m.done, m.total))/megabyte, float64(m.total)/megabyte)
}

// finish ends the progress line, if there is one.
func (m *meter) finish() {
	if !m.drawn.IsZero() {
		m.draw()
		_, _ = fmt.Fprintln(m.out)
	}
}

func (m *meter) say(message string) {
	if m.out != nil {
		_, _ = fmt.Fprintln(m.out, message)
	}
}
