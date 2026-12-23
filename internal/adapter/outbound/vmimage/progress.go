// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build darwin || linux

package vmimage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

const (
	megabyte    = 1e6
	redrawAfter = 200 * time.Millisecond
)

// meter tells a person how much of one image has arrived. It writes nothing
// when every part is cached. It has no lock, so one goroutine at a time uses it.
// It redraws one line, so out is a terminal, or else nil.
type meter struct {
	out         io.Writer
	label       string
	total, done int64
	drawn       time.Time
}

// add counts bytes as they arrive.
func (m *meter) add(count int64) {
	m.done += count

	// Manifests arrive before the size of the image is known.
	if m.total > 0 && time.Since(m.drawn) >= redrawAfter {
		m.draw()
	}
}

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

// transfer counts the bytes of a response and keeps the client's words out of
// its errors.
type transfer struct {
	ctx   context.Context //nolint:containedctx // It lives as long as the body.
	body  io.ReadCloser
	meter *meter
}

func (t *transfer) Read(data []byte) (int, error) {
	count, err := t.body.Read(data)
	t.meter.add(int64(count))

	switch {
	case err == nil:
		return count, nil
	case errors.Is(err, io.EOF):
		return count, io.EOF
	}

	return count, classify(t.ctx, err)
}

func (t *transfer) Close() error { return errors.Join(t.body.Close()) }
