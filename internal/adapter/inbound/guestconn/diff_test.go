// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package guestconn_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/adapter/inbound/guestconn"
	shared "go.tbhb.dev/afakt/internal/support/guestconn"
)

const (
	diffMethod = "workspaceDiff"
	diffFrom   = "0123456789012345678901234567890123456789"
)

var errDisk = errors.New("the disk is full")

// patchCall is a workspaceDiff that the guest has got, and what the host wrote.
type patchCall struct {
	*guest

	out    *bytes.Buffer
	result *guestv1.WorkspaceDiffResult
	done   chan error
	id     string
	params guestv1.WorkspaceDiffParams
}

// diff makes a call for at most limit bytes, and has the guest receive it.
func (g *guest) diff(ctx context.Context, t *testing.T, limit int) *patchCall {
	t.Helper()

	made := &patchCall{ //nolint:exhaustruct_v5 // the request follows
		guest: g, out: new(bytes.Buffer), result: new(guestv1.WorkspaceDiffResult),
		done: make(chan error, 1),
	}
	diff := guestconn.Diff{From: diffFrom, Out: made.out, Limit: limit}

	go func() { made.done <- g.control.Call(ctx, diffMethod, diff, made.result) }()

	made.expect(t)

	return made
}

// expect reads the request of the call.
func (p *patchCall) expect(t *testing.T) {
	t.Helper()

	var request guestv1.Request

	message, err := shared.ReadMessage(p.from)
	err = errors.Join(err, json.Unmarshal(message, &request))
	err = errors.Join(err, json.Unmarshal(request.Params, &p.params))

	if err != nil || request.Method != diffMethod || p.params.From != diffFrom {
		t.Fatalf("request %s: %v", message, err)
	}

	p.id = request.Id
}

// open opens the tunnel, whose bytes come from body.
func (p *patchCall) open(t *testing.T, body io.Reader) *http.Response {
	t.Helper()

	id := p.params.Tunnel.Id

	return postExec(t, p.client, "/v1/transfers/"+id, id, body)
}

// transfer opens the tunnel, waits until the host has ended it, and returns the
// status of its answer.
func (p *patchCall) transfer(t *testing.T, body io.Reader) int {
	t.Helper()

	response := p.open(t, body)
	defer func() { _ = response.Body.Close() }()

	_, _ = io.Copy(io.Discard, response.Body)

	return response.StatusCode
}

// statusOf is the honest status of data.
func statusOf(data []byte) guestv1.TransferStatus {
	sum := sha256.Sum256(data)

	return guestv1.TransferStatus{
		Type: guestv1.TransferStatusTypeEnd, Bytes: len(data), Sha256: hex.EncodeToString(sum[:]),
	}
}

func (p *patchCall) answer(t *testing.T, status guestv1.TransferStatus) {
	t.Helper()

	p.send(t, p.id, fmt.Sprintf(`{"jsonrpc":"2.0","id":"ID","result":{"bytes":%d,"sha256":%q,`+
		`"nested_repositories":["a/b"],"ignored_new_files":7}}`, status.Bytes, status.Sha256))
}

// framed is a transfer as the guest sends it, in pieces of at most size bytes.
func framed(t *testing.T, data []byte, size int, status guestv1.TransferStatus) []byte {
	t.Helper()

	var raw bytes.Buffer

	for part := range slices.Chunk(data, size) {
		err := shared.WriteFrame(&raw, shared.Frame{Channel: shared.Output, Payload: part})
		if err != nil {
			t.Fatal(err)
		}
	}

	end, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}

	raw.Write(stFrame(string(end)))

	return raw.Bytes()
}

// resetting ends a request body with an error, which resets the stream.
type resetting struct{}

func (resetting) Read([]byte) (int, error) { return 0, errDisk }

// played is a transfer with what the guest says about it, and the host's limit.
type played struct {
	sent           []byte
	status, answer guestv1.TransferStatus
	limit          int
	// cut makes the body of the tunnel, or no tunnel if it returns nil.
	cut func(raw []byte) io.Reader
}

// transferFault is a way that a transfer goes wrong while the guest's answer is
// fine. at picks the place.
type transferFault struct {
	want  error
	spoil func(transfer *played, at int)
}

func transferFaults() map[string]transferFault {
	const other = "0000000000000000000000000000000000000000000000000000000000000000"

	return map[string]transferFault{
		"honest": {nil, func(*played, int) {}},
		"cut": {guestconn.ErrCutOff, func(transfer *played, at int) {
			transfer.cut = func(raw []byte) io.Reader { return bytes.NewReader(raw[:at%len(raw)]) }
		}},
		"reset": {guestconn.ErrCutOff, func(transfer *played, at int) {
			transfer.cut = func(raw []byte) io.Reader {
				return io.MultiReader(bytes.NewReader(raw[:at%len(raw)]), resetting{})
			}
		}},
		"no tunnel": {guestconn.ErrCutOff, func(transfer *played, _ int) {
			transfer.cut = func([]byte) io.Reader { return nil }
		}},
		"over the limit": {guestconn.ErrTooLarge, func(transfer *played, at int) {
			transfer.limit = at % len(transfer.sent)
		}},
		"changed byte": {guestconn.ErrMismatch, func(transfer *played, at int) {
			transfer.sent[at%len(transfer.sent)] ^= 1
		}},
		"missing byte": {guestconn.ErrMismatch, func(transfer *played, at int) {
			at %= len(transfer.sent)
			transfer.sent = slices.Delete(transfer.sent, at, at+1)
		}},
		"digest of the status": {guestconn.ErrMismatch, func(transfer *played, _ int) {
			transfer.status.Sha256 = other
		}},
		"size of the status": {guestconn.ErrMismatch, func(transfer *played, _ int) {
			transfer.status.Bytes++
		}},
		"digest of the answer": {guestconn.ErrMismatch, func(transfer *played, _ int) {
			transfer.answer.Sha256 = other
		}},
		"size of the answer": {guestconn.ErrMismatch, func(transfer *played, _ int) {
			transfer.answer.Bytes--
		}},
	}
}

// Property: a call succeeds only if what it wrote is exactly the guest's patch.
func TestDiffWhole(t *testing.T) {
	t.Parallel()

	faults := transferFaults()

	rapid.Check(t, func(run *rapid.T) {
		name := rapid.SampledFrom(slices.Sorted(maps.Keys(faults))).Draw(run, "fault")
		seed := rapid.SliceOfN(rapid.Byte(), 1, 64).Draw(run, "seed")
		data := bytes.Repeat(seed, rapid.IntRange(1, 2000).Draw(run, "times"))
		size := rapid.IntRange(1000, shared.MaxPayload).Draw(run, "frame")
		sent := played{
			sent: slices.Clone(data), status: statusOf(data), answer: statusOf(data),
			limit: len(data), cut: func(raw []byte) io.Reader { return bytes.NewReader(raw) },
		}
		faults[name].spoil(&sent, rapid.IntRange(0, 1<<20).Draw(run, "at"))

		var (
			call *patchCall
			err  error
			kept int
			over error
		)

		synctest.Test(t, func(t *testing.T) {
			call, err = play(t, sent, size)
			over, kept = call.reason(), call.control.Kept()
		})

		if over != nil || kept != 0 || call.out.Len() > sent.limit {
			run.Fatalf(
				"session %v, kept %d, wrote %d of %d",
				over,
				kept,
				call.out.Len(),
				sent.limit,
			)
		}

		want := faults[name].want
		if want != nil && !errors.Is(err, want) || want == nil && !call.has(data, err) {
			run.Fatalf("wrote %d of %d bytes, answer %+v: %v, want %v",
				call.out.Len(), len(data), call.result, err, want)
		}
	})
}

// play makes a call and sends a transfer for it, in frames of at most size bytes.
func play(t *testing.T, sent played, size int) (*patchCall, error) {
	t.Helper()

	call := commanded(t).diff(t.Context(), t, sent.limit)

	if body := sent.cut(framed(t, sent.sent, size, sent.status)); body != nil {
		call.transfer(t, body)
	}

	if sent.limit < len(sent.sent) {
		call.canceled(t, call.id)
	}

	call.answer(t, sent.answer)

	return call, <-call.done
}

// has reports whether the call has succeeded, with data and the whole answer.
func (p *patchCall) has(data []byte, err error) bool {
	return err == nil && bytes.Equal(p.out.Bytes(), data) && p.result.IgnoredNewFiles == 7 &&
		slices.Equal(p.result.NestedRepositories, []string{"a/b"})
}

// A guest that breaks the format of a transfer loses its session, and the call fails.
func TestDiffViolations(t *testing.T) {
	t.Parallel()

	end := framed(t, nil, 1, statusOf(nil))

	for name, body := range map[string][]byte{
		"error output":      {byte(shared.ErrorOutput), 0, 1, 'x'},
		"host's channel":    {byte(shared.EndOfInput), 0, 1, 0},
		"no payload":        {byte(shared.Output), 0, 0},
		"long payload":      {byte(shared.Output), 0xff, 0xff},
		"status of a task":  stFrame(`{"type":"exit","code":0}`),
		"negative size":     stFrame(strings.Replace(string(end[3:]), `"bytes":0`, `"bytes":-1`, 1)),
		"not UTF-8":         stFrame("\xff"),
		"data after status": append(slices.Clone(end), 'x'),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				call := commanded(t).diff(t.Context(), t, 1<<10)
				response := call.open(t, bytes.NewReader(body))

				defer func() { _ = response.Body.Close() }()

				err := <-call.done
				if !errors.Is(err, guestconn.ErrSessionEnded) ||
					!errors.Is(call.reason(), guestconn.ErrViolation) {
					t.Errorf("got %v", err)
				}
			})
		})
	}
}

// The call has the guest's own reason, also if the transfer ended before that came.
func TestDiffRefusedByGuest(t *testing.T) {
	t.Parallel()

	for _, opened := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			call := commanded(t).diff(t.Context(), t, 1<<10)

			if opened {
				call.transfer(t, http.NoBody)
			}

			call.send(t, call.id, `{"jsonrpc":"2.0","id":"ID","error":{"code":-32602,`+
				`"message":"a","data":{"reason":"bad_from"}}}`)

			failure, _ := errors.AsType[*guestconn.GuestError](<-call.done)
			if failure == nil || failure.Data.Reason != "bad_from" || call.reason() != nil {
				t.Errorf("opened %t: got %v", opened, failure)
			}
		})
	}
}

// Property: the call ends by its time limit, whatever the guest leaves out, tells
// the guest to stop, and writes nothing after that.
func TestDiffTimeLimit(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		opens         bool
		caller, limit time.Duration
	}{
		"no tunnel":         {false, time.Hour, time.Minute},
		"stalled tunnel":    {true, time.Hour, time.Minute},
		"the caller's time": {true, 5 * time.Second, 5 * time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(t.Context(), test.caller)
				defer cancel()

				began := time.Now()
				call := commanded(t).diff(ctx, t, 1<<10)

				// The guest stops before the host does.
				if asked := *call.params.UnderscoreMeta.TimeoutMs; asked !=
					int((test.limit - time.Second).Milliseconds()) {
					t.Errorf("the guest has %d ms", asked)
				}

				checkStalled(t, call, test.opens)

				if took := time.Since(began); took != test.limit {
					t.Errorf("the call took %v", took)
				}
			})
		})
	}
}

// checkStalled lets a call time out, and has the guest send more after that.
func checkStalled(t *testing.T, call *patchCall, opens bool) {
	t.Helper()

	body, tunnel := io.Pipe()
	want := 0

	if opens {
		response := call.open(t, body)
		defer func() { _ = response.Body.Close() }()

		_ = shared.WriteFrame(tunnel, shared.Frame{Channel: shared.Output, Payload: []byte("abc")})
		want = 3
	}

	err := <-call.done
	if !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, guestconn.ErrNoAnswer) {
		t.Errorf("got %v", err)
	}

	call.canceled(t, call.id)

	if opens {
		_ = shared.WriteFrame(tunnel, shared.Frame{Channel: shared.Output, Payload: []byte("def")})
	} else if status := call.transfer(t, http.NoBody); status != http.StatusNotFound {
		t.Errorf("a late tunnel got %d", status)
	}

	synctest.Wait()

	if call.out.Len() != want || call.reason() != nil || call.control.Kept() != 0 {
		t.Errorf("wrote %d bytes, kept %d", call.out.Len(), call.control.Kept())
	}

	_ = tunnel.Close()
}

// The tunnel opens once, with its own ID on its own path.
func TestDiffTunnel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		call := commanded(t).diff(t.Context(), t, 1<<10)
		exec, own := call.control.OpenExec("a"), call.params.Tunnel.Id

		defer func() { _ = exec.Close() }()

		for _, wrong := range [][2]string{
			{"/v1/transfers/" + own, ""},
			{"/v1/transfers/" + own, exec.Tunnel.Id},
			{"/v1/transfers/" + exec.Tunnel.Id, exec.Tunnel.Id},
			{"/v1/execs/a", own},
			{"/v1/transfers/x", own},
		} {
			response := postExec(t, call.client, wrong[0], wrong[1], http.NoBody)
			_ = response.Body.Close()

			if response.StatusCode != http.StatusNotFound {
				t.Errorf("%q: %d", wrong, response.StatusCode)
			}
		}

		data := []byte("patch")
		first := call.transfer(t, bytes.NewReader(framed(t, data, 2, statusOf(data))))
		second := call.transfer(t, http.NoBody)

		if first != http.StatusOK || second != http.StatusNotFound {
			t.Errorf("the first tunnel got %d, and the second %d", first, second)
		}

		call.answer(t, statusOf(data))

		err := <-call.done
		if err != nil || call.out.String() != "patch" || call.reason() != nil {
			t.Errorf("got %q, %v", call.out, err)
		}
	})
}

// No caller gets more than MaxPatch, whatever its own limit is.
func TestDiffMaxPatch(t *testing.T) {
	t.Parallel()

	for more, want := range []error{nil, guestconn.ErrTooLarge} {
		synctest.Test(t, func(t *testing.T) {
			call := commanded(t).diff(t.Context(), t, 1<<30)
			data := make([]byte, guestconn.MaxPatch+more)
			call.transfer(t, bytes.NewReader(framed(t, data, shared.MaxPayload, statusOf(data))))

			if want == nil {
				call.answer(t, statusOf(data))
			}

			err := <-call.done
			if !errors.Is(err, want) || call.out.Len() > guestconn.MaxPatch {
				t.Errorf("%d bytes over the most: %v", more, err)
			}
		})
	}
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errDisk }

// The call has the error of a writer that fails. For params that aren't a Diff, the
// host sends nothing.
func TestDiffCaller(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		diff := guestconn.Diff{From: diffFrom, Out: fullDisk{}, Limit: 1 << 10}

		//nolint:exhaustruct_v5 // only what expect and open need
		call := &patchCall{guest: commanded(t), done: make(chan error, 1)}

		for _, wrong := range []struct{ params, result any }{
			{struct{}{}, nil}, {diff, new(guestv1.HealthResult)},
		} {
			err := call.control.Call(t.Context(), diffMethod, wrong.params, wrong.result)
			if !errors.Is(err, guestconn.ErrNotSent) {
				t.Errorf("%T into %T: %v", wrong.params, wrong.result, err)
			}
		}

		go func() { call.done <- call.control.Call(t.Context(), diffMethod, diff, nil) }()

		call.expect(t)
		call.transfer(t, bytes.NewReader(framed(t, []byte("a"), 1, statusOf([]byte("a")))))

		err := <-call.done
		if !errors.Is(err, errDisk) {
			t.Errorf("got %v", err)
		}
	})
}
