// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
)

// Liveness: what a running command has written is at the server within a second,
// and doesn't wait for its virtual machine to end.
func TestWorkerSendsOutputWhileTheCommandRuns(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		command := runCommand(t)
		ctx, cancel := context.WithCancel(t.Context())
		reported := make(chan struct{})
		close(reported)

		done := make(chan struct{})

		go func() {
			defer close(done)

			command.loop.deliver(ctx, command.loop.log, reported, func() *workloads.Claim {
				return new(loopClaim())
			})
		}()

		var want []byte

		for _, line := range []string{"first\n", "second\n"} {
			command.print(t, workloads.Stdout, []byte(line))
			want = append(want, line...)

			// A look at the folders each second, and a second between two parts.
			time.Sleep(2 * time.Second)
			synctest.Wait()

			if got := command.server.stored[workloads.Stdout]; !bytes.Equal(got, want) {
				t.Fatalf("the server has %q while the command runs, want %q", got, want)
			}
		}

		cancel()
		<-done
	})
}

// Safety: a part at an offset has the same bytes each time that it goes, however
// much the command has printed since, also after a lost reply and after a new
// worker. Liveness: the end comes after all of the output, which isn't missing.
func TestWorkerResendsTheSameParts(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(rt *rapid.T) {
		steps := rapid.SliceOfN(rapid.IntRange(0, 3), 1, 30).Draw(rt, "steps")
		sizes := rapid.SliceOfN(rapid.IntRange(1, 3*domain.MaxOutputPartSize/2),
			len(steps), len(steps)).Draw(rt, "sizes")

		synctest.Test(t, func(t *testing.T) {
			var want [2][]byte

			command := runCommand(t)

			for number, step := range steps {
				stream := []workloads.Stream{workloads.Stdout, workloads.Stderr}[number%2]

				switch step {
				case 0: // The command prints.
					data := bytes.Repeat([]byte{byte(number)}, sizes[number])
					command.print(t, stream, data)
					want[number%2] = append(want[number%2], data...)
				case 1:
					command.server.loseReply = true
				case 2: // A new worker knows only the folder.
					command.loop = workerLoop(command.disk, command.server.workerServer)
				}

				command.pass(t)
				time.Sleep(time.Second)
			}

			command.server.loseReply = false
			command.end(t)
			command.check(t, want[0], want[1])
		})
	})
}

// Safety: a command that prints all the time stays within the parts that a stream
// may have, and none of its output is left out.
func TestWorkerKeepsPartsForAChattyCommand(t *testing.T) {
	t.Parallel()

	const prints, limit = 4000, 320

	synctest.Test(t, func(t *testing.T) {
		command := runCommand(t)

		for range prints {
			command.print(t, workloads.Stdout, []byte("."))
			command.pass(t)
			time.Sleep(5 * time.Second)
		}

		command.end(t)
		command.check(t, bytes.Repeat([]byte{'.'}, prints), nil)

		if command.server.parts[workloads.Stdout] > limit {
			t.Errorf("%d parts", command.server.parts[workloads.Stdout])
		}
	})
}

// Safety: both streams of a running command together stay within an instance's limit,
// whichever prints first.
func TestWorkerSharesTheLimitBetweenLiveStreams(t *testing.T) {
	t.Parallel()

	const stream, limit = 8 << 20, 12 << 20

	synctest.Test(t, func(t *testing.T) {
		command := runCommand(t)

		command.print(t, workloads.Stderr, make([]byte, stream))
		command.pass(t)
		command.print(t, workloads.Stdout, make([]byte, stream))
		command.pass(t)
		command.end(t)

		result := command.server.ended.Result
		if result.Stderr != (workloads.ResultStream{Size: stream, Missing: false}) ||
			result.Stdout != (workloads.ResultStream{Size: limit - stream, Missing: true}) {
			t.Errorf("end %+v", result)
		}
	})
}

// Safety: no part goes before its size lasts, or a later worker could cut another
// one at its offset.
func TestWorkerStoresAPartsSizeFirst(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		command := runCommand(t)
		command.disk.keepError = errWorkerFixture
		command.print(t, workloads.Stdout, []byte("first\n"))
		command.pass(t)

		if len(command.server.stored[workloads.Stdout]) != 0 {
			t.Error("a part went without its size stored")
		}
	})
}

// Safety: while a part of a running command is on its way, neither it nor the end
// goes a second time.
func TestWorkerEndWaitsForTheLivePart(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		command := runCommand(t)
		release := make(chan struct{})
		command.server.hold = release
		command.print(t, workloads.Stdout, []byte("first\n"))
		command.loop.send(t.Context(), loopClaim(), command.instance)
		synctest.Wait()

		command.instance.Gone, command.instance.ExitCode = true, new(0)
		command.loop.send(t.Context(), loopClaim(), command.instance)
		synctest.Wait()

		if command.server.sends != 1 || command.server.ended.InstanceID != "" {
			t.Errorf("beside a part on its way: %d sends, end %+v",
				command.server.sends, command.server.ended)
		}

		close(release)
		command.loop.work.wait()
	})
}

// Safety: a server that takes no more of a running instance's output still gets its
// end, and isn't asked for that stream every second.
func TestWorkerKeepsTheEndAfterALiveRefusal(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		command := runCommand(t)
		command.server.refuse = true
		command.print(t, workloads.Stdout, []byte("first\n"))
		command.pass(t)
		time.Sleep(time.Minute)
		command.pass(t)

		if command.server.sends != 1 {
			t.Errorf("sent %d times", command.server.sends)
		}

		command.end(t)

		want := workloads.ResultStream{Size: 6, Missing: true}
		if command.server.ended.Result.Stdout != want {
			t.Errorf("end %+v", command.server.ended)
		}
	})
}

// Safety: output that's gone from the folder is missing at the end, never a
// shorter stream that looks whole.
func TestWorkerReportsAShortenedStreamAsMissing(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		command := runCommand(t)
		command.print(t, workloads.Stdout, []byte("first\n"))
		command.pass(t)

		err := os.Truncate(filepath.Join(command.disk.outputDir, string(workloads.Stdout)), 2)
		if err != nil {
			t.Fatal(err)
		}

		command.loop = workerLoop(command.disk, command.server.workerServer)
		command.end(t)

		if !command.server.ended.Result.Stdout.Missing {
			t.Errorf("end %+v", command.server.ended)
		}
	})
}

// liveServer takes parts as the server does: each at the end of its stream, or
// once more with the same bytes.
type liveServer struct {
	*workerServer

	stored map[workloads.Stream][]byte
	known  map[string]string // The digest of each stored part, by stream and offset.
	parts  map[workloads.Stream]int
	sends  int
	wrong  []string
	// loseReply stores the next part and loses the answer. refuse takes none.
	loseReply, refuse bool
	hold              chan struct{}
}

func (s *liveServer) append(
	part workloads.OutputPart, body io.Reader,
) (workloads.OutputAnswer, error) {
	var none workloads.OutputAnswer

	s.sends++

	data, err := io.ReadAll(body)
	if err != nil {
		return none, errors.Join(err)
	}

	if s.hold != nil {
		<-s.hold
	}

	if s.refuse {
		return none, workloads.ErrOutputRefused
	}

	err = s.take(part, data)
	if err == nil && s.loseReply {
		s.loseReply, err = false, errLostReply
	}

	if err != nil {
		return none, err
	}

	return workloads.OutputAnswer{NextOffset: part.Offset + part.Size, Stop: false}, nil
}

func (s *liveServer) take(part workloads.OutputPart, data []byte) error {
	key := fmt.Sprint(part.Stream, part.Offset)
	digest, known := s.known[key]

	switch {
	case known && digest == part.Digest:
		return nil
	case known || part.Offset != int64(len(s.stored[part.Stream])) ||
		part.Digest != domain.Digest(data) || len(data) > domain.MaxOutputPartSize:
		s.wrong = append(s.wrong, key)

		return workloads.ErrOutputConflict
	}

	s.known[key] = part.Digest
	s.stored[part.Stream] = append(s.stored[part.Stream], data...)
	s.parts[part.Stream]++

	return nil
}

// runningCommand is one instance whose command still runs, and its worker.
type runningCommand struct {
	disk     *workerDisk
	instance workloads.Folder
	server   *liveServer
	loop     *delivery
}

func runCommand(t *testing.T) *runningCommand {
	t.Helper()

	disk, instance := outputFolder(t, nil)
	instance.Gone, instance.Held, instance.ExitCode = false, true, nil

	var record workerRecords

	record.Folder = instance
	saveWorkerRecords(t, record)

	server := &liveServer{
		workerServer: new(workerServer),
		stored:       make(map[workloads.Stream][]byte), known: map[string]string{},
		parts: make(map[workloads.Stream]int), sends: 0, wrong: nil,
		loseReply: false, refuse: false, hold: nil,
	}
	server.output = server.append

	return &runningCommand{
		disk: disk, instance: instance, server: server, loop: workerLoop(disk, server.workerServer),
	}
}

// print appends to a stream's file, as the supervisor does.
func (c *runningCommand) print(t *testing.T, stream workloads.Stream, data []byte) {
	t.Helper()

	path := filepath.Clean(filepath.Join(c.disk.outputDir, string(stream)))

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}

	_, err = file.Write(data)

	err = errors.Join(err, file.Close())
	if err != nil {
		t.Fatal(err)
	}
}

// pass sends what's due now, without the pause after a failure.
func (c *runningCommand) pass(t *testing.T) {
	t.Helper()

	c.loop.work.entries = nil
	c.loop.send(t.Context(), loopClaim(), c.instance)
	c.loop.work.wait()
}

// end has the virtual machine gone and sends until the server has taken the end.
func (c *runningCommand) end(t *testing.T) {
	t.Helper()

	c.instance.Gone, c.instance.Held, c.instance.ExitCode = true, false, new(0)

	var record workerRecords

	record.Folder = c.instance
	saveWorkerRecords(t, record)

	for range 3 {
		if c.server.ended.InstanceID == "" {
			c.pass(t)
		}
	}
}

// check says whether the server has both streams whole, and the end says so.
func (c *runningCommand) check(t *testing.T, stdout, stderr []byte) {
	t.Helper()

	if len(c.server.wrong) != 0 {
		t.Fatalf("parts that the server doesn't take: %v", slices.Compact(c.server.wrong))
	}

	result := c.server.ended.Result
	c.checkStream(t, workloads.Stdout, result.Stdout, stdout)
	c.checkStream(t, workloads.Stderr, result.Stderr, stderr)
}

func (c *runningCommand) checkStream(
	t *testing.T, stream workloads.Stream, got workloads.ResultStream, want []byte,
) {
	t.Helper()

	whole := workloads.ResultStream{Size: int64(len(want)), Missing: false}
	if got != whole || !bytes.Equal(c.server.stored[stream], want) {
		t.Fatalf("%s: stored %d of %d bytes, end %+v",
			stream, len(c.server.stored[stream]), len(want), got)
	}
}
