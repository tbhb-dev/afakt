// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package vmimage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"

	workloadfaults "go.tbhb.dev/afakt/internal/modules/workloads/faults"
	"go.tbhb.dev/afakt/internal/platform/faults"
)

const (
	megabyte    = 1e6
	redrawAfter = 200 * time.Millisecond
)

// Progress is one line that tells a person how much has arrived. Images that are
// fetched at the same time share it, so its total grows as their sizes become
// known. It writes nothing when every part is cached.
type Progress struct {
	Out io.Writer // A terminal, because the line is redrawn, or else nil.

	mu          sync.Mutex
	total, done int64
	drawn       time.Time
}

// Finish ends the line, if there is one. Call it once every fetch has ended.
func (p *Progress) Finish() {
	if p == nil {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.drawn.IsZero() {
		p.draw()
		_, _ = fmt.Fprintln(p.Out)
	}
}

// Say writes text on a line of its own. The line that gets redrawn goes on below it.
func (p *Progress) Say(text string) {
	if p == nil || p.Out == nil {
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.drawn.IsZero() {
		_, _ = fmt.Fprintln(p.Out)
	}

	_, _ = fmt.Fprintln(p.Out, text)
}

// Done returns how many bytes have arrived or were cached so far.
func (p *Progress) Done() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.done
}

// count moves the line. Only bytes that arrive redraw it.
func (p *Progress) count(total, done int64, arrived bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	p.total += total
	p.done += done

	if arrived && time.Since(p.drawn) >= redrawAfter {
		p.draw()
	}
}

func (p *Progress) draw() {
	if p.Out == nil {
		return
	}

	p.drawn = time.Now()
	_, _ = fmt.Fprintf(p.Out, "\rFetching images: %.1f of %.1f MB",
		float64(min(p.done, p.total))/megabyte, float64(p.total)/megabyte)
}

// meter counts one image's part of the line. One goroutine at a time uses it.
type meter struct {
	line        *Progress
	total, done int64
}

// begin sets the size of the image. Manifests arrive before it's known, and
// don't count.
func (m *meter) begin(total int64) {
	m.line.count(total-m.total, -m.done, false)
	m.total, m.done = total, 0
}

// move says how much of the image is there, whether it arrived or was cached.
func (m *meter) move(done int64, arrived bool) {
	if m.total > 0 {
		m.line.count(0, done-m.done, arrived)
		m.done = done
	}
}

// transfer counts the bytes of a response, keeps the client's words out of its
// errors, and names the fault of a download that stopped.
type transfer struct {
	ctx   context.Context //nolint:containedctx // It lives as long as the body.
	body  io.ReadCloser
	host  string
	meter *meter
}

func (t *transfer) Read(data []byte) (int, error) {
	count, err := t.body.Read(data)
	t.meter.move(t.meter.done+int64(count), true)

	switch {
	case err == nil:
		return count, nil
	case errors.Is(err, io.EOF):
		return count, io.EOF
	case t.ctx.Err() != nil:
		return count, classify(t.ctx, err)
	}

	return count, errors.Join(
		faults.Wrap(workloadfaults.ImageDownloadSlow(), t.host, classify(t.ctx, err)),
	)
}

func (t *transfer) Close() error { return errors.Join(t.body.Close()) }
