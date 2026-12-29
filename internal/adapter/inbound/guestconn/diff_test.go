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

// The ways that a transfer goes wrong while the guest's answer is fine.
var transferFaults = map[string]error{ //nolint:gochecknoglobals // a table that nothing changes
	"none": nil, "cut": guestconn.ErrCutOff, "reset": guestconn.ErrCutOff,
	"no tunnel": guestconn.ErrCutOff, "limit": guestconn.ErrTooLarge,
	"changed byte": guestconn.ErrMismatch, "missing byte": guestconn.ErrMismatch,
	"status digest": guestconn.ErrMismatch, "status size": guestconn.ErrMismatch,
	"answer digest": guestconn.ErrMismatch, "answer size": guestconn.ErrMismatch,
}

// Property: a call succeeds only if what it wrote is exactly the guest's patch.
func TestDiffWhole(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		faults := slices.Sorted(func(yield func(string) bool) {
			for name := range transferFaults {
				if !yield(name) {
					return
				}
			}
		})
		fault := rapid.SampledFrom(faults).Draw(run, "fault")
		seed := rapid.SliceOfN(rapid.Byte(), 1, 64).Draw(run, "seed")
		data := bytes.Repeat(seed, rapid.IntRange(1, 2000).Draw(run, "times"))
		size := rapid.IntRange(1000, shared.MaxPayload).Draw(run, "frame")
		at := rapid.IntRange(0, 1<<20).Draw(run, "at")

		synctest.Test(t, func(t *testing.T) {
			problem := playTransfer(t, fault, data, size, at)
			if problem != "" {
				run.Fatal(problem)
			}
		})
	})
}

// playTransfer sends data with one fault, for which at picks the place.
func playTransfer(t *testing.T, fault string, data []byte, size, at int) string {
	t.Helper()

	limit := len(data)
	if fault == "limit" {
		limit = at % len(data)
	}

	call := commanded(t).diff(t.Context(), t, limit)
	status, answer, sent := statusOf(data), statusOf(data), slices.Clone(data)
	other := strings.Repeat("0", len(status.Sha256))

	switch fault {
	case "changed byte":
		sent[at%len(sent)] ^= 1
	case "missing byte":
		sent = slices.Delete(sent, at%len(sent), at%len(sent)+1)
	case "status digest":
		status.Sha256 = other
	case "status size":
		status.Bytes++
	case "answer digest":
		answer.Sha256 = other
	case "answer size":
		answer.Bytes--
	}

	raw := framed(t, sent, size, status)

	var body io.Reader = bytes.NewReader(raw)

	switch fault {
	case "cut":
		body = bytes.NewReader(raw[:at%len(raw)])
	case "reset":
		body = io.MultiReader(bytes.NewReader(raw[:at%len(raw)]), resetting{})
	}

	if fault != "no tunnel" {
		response := call.open(t, body)
		_, _ = io.Copy(io.Discard, response.Body) // The host ends it once it has read all.
		_ = response.Body.Close()
	}

	if fault == "limit" {
		call.canceled(t, call.id)
	}

	call.answer(t, answer)

	err := <-call.done
	want := transferFaults[fault]
	left := call.result.IgnoredNewFiles == 7 && slices.Equal(call.result.NestedRepositories, []string{"a/b"})

	switch {
	case !errors.Is(err, want) || want == nil && err != nil:
		return fmt.Sprintf("%s: %v, want %v", fault, err, want)
	case err == nil && (!bytes.Equal(call.out.Bytes(), data) || !left):
		return fmt.Sprintf("wrote %d bytes that aren't the patch, answer %+v", call.out.Len(), call.result)
	case call.out.Len() > limit:
		return fmt.Sprintf("wrote %d bytes, over the limit of %d", call.out.Len(), limit)
	case call.reason() != nil || call.control.Kept() != 0:
		return fmt.Sprintf("the session ended with %v, and kept %d", call.reason(), call.control.Kept())
	default:
		return ""
	}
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
				_ = call.open(t, http.NoBody).Body.Close()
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
	} else if status := call.open(t, http.NoBody).StatusCode; status != http.StatusNotFound {
		t.Errorf("a late tunnel got %d", status)
	}

	synctest.Wait()

	if call.out.Len() != want || call.reason() != nil || call.control.Kept() != 0 {
		t.Errorf("wrote %d bytes, session %v, kept %d", call.out.Len(), call.reason(), call.control.Kept())
	}

	_ = tunnel.Close()
}

// The tunnel opens once, with its own ID on its own path.
func TestDiffTunnel(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		call := commanded(t).diff(t.Context(), t, 1<<10)
		exec, id := call.control.OpenExec("a"), call.params.Tunnel.Id

		defer func() { _ = exec.Close() }()

		for _, wrong := range [][2]string{
			{"/v1/transfers/" + id, ""}, {"/v1/transfers/" + id, exec.Tunnel.Id},
			{"/v1/transfers/" + exec.Tunnel.Id, exec.Tunnel.Id}, {"/v1/execs/a", id},
			{"/v1/transfers/x", id},
		} {
			if got := postExec(t, call.client, wrong[0], wrong[1], http.NoBody).StatusCode; got != 404 {
				t.Errorf("%q: %d", wrong, got)
			}
		}

		data := []byte("patch")
		response := call.open(t, bytes.NewReader(framed(t, data, 2, statusOf(data))))
		_, _ = io.Copy(io.Discard, response.Body)

		if again := call.open(t, http.NoBody).StatusCode; again != http.StatusNotFound {
			t.Errorf("a second tunnel got %d", again)
		}

		call.answer(t, statusOf(data))

		err := <-call.done
		if err != nil || call.out.String() != "patch" || call.reason() != nil {
			t.Errorf("got %q, %v", call.out, err)
		}
	})
}

type fullDisk struct{}

func (fullDisk) Write([]byte) (int, error) { return 0, errDisk }

// No caller gets more than MaxPatch, a writer that fails fails the call, and the
// host sends nothing for params that aren't a Diff.
func TestDiffCaller(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		for _, more := range []int{0, 1} {
			call := commanded(t).diff(t.Context(), t, 1<<30)
			data := make([]byte, guestconn.MaxPatch+more)
			response := call.open(t,
				bytes.NewReader(framed(t, data, shared.MaxPayload, statusOf(data))))
			_, _ = io.Copy(io.Discard, response.Body)

			if more == 0 {
				call.answer(t, statusOf(data))
			}

			err := <-call.done
			if errors.Is(err, guestconn.ErrTooLarge) != (more == 1) || (err == nil) != (more == 0) {
				t.Errorf("%d bytes over the most: %v", more, err)
			}
		}

		machine := commanded(t)
		done := make(chan error, 1)
		diff := guestconn.Diff{From: diffFrom, Out: fullDisk{}, Limit: 1 << 10}

		go func() { done <- machine.control.Call(t.Context(), diffMethod, diff, nil) }()

		//nolint:exhaustruct_v5 // only what expect and open need
		call := &patchCall{guest: machine}
		call.expect(t)
		_ = call.open(t, bytes.NewReader(framed(t, []byte("a"), 1, statusOf([]byte("a"))))).Body.Close()

		if err := <-done; !errors.Is(err, errDisk) {
			t.Errorf("a writer that fails: %v", err)
		}

		for _, wrong := range []struct{ params, result any }{
			{struct{}{}, nil}, {diff, new(guestv1.HealthResult)},
		} {
			err := machine.control.Call(t.Context(), diffMethod, wrong.params, wrong.result)
			if !errors.Is(err, guestconn.ErrNotSent) {
				t.Errorf("%T into %T: %v", wrong.params, wrong.result, err)
			}
		}
	})
}
