// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package gitbundle_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"pgregory.net/rapid"

	app "go.tbhb.dev/afakt/internal/app/workload"
	"go.tbhb.dev/afakt/internal/domain/workload"
)

var errShellEnded = errors.New("the shell ended")

// endingProcess is a shell that reads its input and ends after a number of bytes, or
// at the end of the input, or when it's killed. It starts no program.
type endingProcess struct {
	app.Process

	input *io.PipeWriter
	ended chan workload.Exit
	once  sync.Once
	kill  func()
	reads *io.PipeReader
}

func newEndingProcess(endAfter int) *endingProcess {
	reader, writer := io.Pipe()
	shell := &endingProcess{
		Process: nil, input: writer, ended: make(chan workload.Exit, 1), once: sync.Once{},
		kill: nil, reads: reader,
	}
	shell.kill = func() { shell.end(137) }

	go func() {
		var err error
		if endAfter < 0 {
			_, err = io.Copy(io.Discard, reader)
		} else {
			_, err = io.CopyN(io.Discard, reader, int64(endAfter))
		}

		if err == nil && endAfter >= 0 {
			_ = reader.CloseWithError(errShellEnded)
			shell.end(1)

			return
		}

		shell.end(0)
	}()

	return shell
}

func (p *endingProcess) end(code int) {
	p.once.Do(func() {
		_ = p.reads.CloseWithError(errShellEnded)
		p.ended <- workload.Exit{Code: code}
	})
}

func (p *endingProcess) Stdin() io.WriteCloser { return p.input }

func (p *endingProcess) Wait() (workload.Exit, error) { return <-p.ended, nil }

func (p *endingProcess) Signal(workload.Signal) error {
	p.kill()

	return nil
}

// endingGuest is a guest whose shell is an endingProcess.
func endingGuest(endAfter int) copyGuest {
	return copyGuest{
		Guest: nil, folder: "", killed: false,
		shell: func(ctx context.Context) app.Process {
			shell := newEndingProcess(endAfter)
			// A guest ends a process whose context ends.
			context.AfterFunc(ctx, shell.kill)

			return shell
		},
	}
}

// TestSendRepositoryEndsWhenInterrupted draws many interruptions, and starts no
// process, so it costs microseconds each. The copy has to return an error for a
// failed read and for a shell that ends early, and never hang. The same cases run with
// the real shell in TestSendRepository, for a few places.
func TestSendRepositoryEndsWhenInterrupted(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		size := rapid.IntRange(1, 6000).Draw(run, "size")
		mode := rapid.SampledFrom([]string{"read error", "shell ends", "complete"}).
			Draw(run, "mode")
		place := rapid.IntRange(0, size-1).Draw(run, "place")
		data := bytes.Repeat([]byte("x"), size)

		var (
			input    io.Reader = bytes.NewReader(data)
			endAfter           = -1
			wantFail           = mode != "complete"
		)

		switch mode {
		case "read error":
			input = io.MultiReader(
				bytes.NewReader(data[:place]),
				iotest.ErrReader(io.ErrUnexpectedEOF),
			)
		case "shell ends":
			endAfter = place
		}

		info := workload.BundleInfo{
			Size: int64(size), Source: "source", Commit: strings.Repeat("a", 40),
			Format: "sha1", Submodules: nil,
		}

		ctx, cancel := context.WithTimeout(run.Context(), 30*time.Second)
		defer cancel()

		err := copyInto(ctx, madeBundle{info: info, data: input}, "",
			endingGuest(endAfter))

		switch {
		case ctx.Err() != nil:
			run.Fatalf("%s at %d of %d: the copy hung: %v", mode, place, size, err)
		case wantFail && err == nil:
			run.Fatalf("%s at %d of %d: the copy went well", mode, place, size)
		case !wantFail && err != nil:
			run.Fatalf("a complete copy failed: %v", err)
		}
	})
}
