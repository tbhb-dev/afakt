// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisorlink_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"testing"

	"go.tbhb.dev/afakt/internal/adapter/inbound/supervisorlink"
	domain "go.tbhb.dev/afakt/internal/domain/workload"
)

// parts counts the parts of output that get through.
type parts struct{ stored atomic.Int32 }

func (p *parts) StoreOutput(
	context.Context, domain.OutputPart, io.Reader,
) (domain.OutputAnswer, error) {
	p.stored.Add(1)

	return domain.OutputAnswer{NextOffset: 1, Stop: false}, nil
}

// The served socket takes a part of output from its own user alone.
func TestOutputThroughServe(t *testing.T) {
	t.Setenv("TMPDIR", "/tmp")

	const route = "/v1/starts/workload_start_01kc000000e008000000000001/output" +
		"?id=worker_01kc000000e008000000000002&run=1&reservation=1&stream=stdout&offset=0" +
		"&digest=sha256:ca978112ca1bbdcafac231b39a23dc4da786eff8147c4e72b9807785afee48bb"

	outputs := new(parts)

	var own atomic.Bool

	running := start(t, func(ctx context.Context, listener net.Listener) error {
		var opts supervisorlink.Options

		opts.Outputs, opts.Own = outputs, func(net.Conn) bool { return own.Load() }

		return supervisorlink.Serve(ctx, slog.New(slog.DiscardHandler), listener, opts, nil)
	})

	_, _, err := running.fetch(t, route, "a", nil)
	if err == nil || outputs.stored.Load() != 0 {
		t.Errorf("another user's part got through: %v", err)
	}

	own.Store(true)

	status, answer, err := running.fetch(t, route, "a", nil)
	if err != nil || status != http.StatusOK || answer != `{"next_offset":1,"stop":false}` ||
		outputs.stored.Load() != 1 {
		t.Errorf("got %d %s, %v", status, answer, err)
	}
}
