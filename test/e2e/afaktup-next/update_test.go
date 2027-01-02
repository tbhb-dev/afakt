// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktup_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/osdrivers/files"
	"go.tbhb.dev/afakt/internal/platform/program"
)

// large is less than a bundle has, and more than any other file of a release.
const large = 1 << 20

// onBundle calls answer when the registry is about to send a bundle. If answer
// returns true, the registry sends nothing more.
func (w *world) onBundle(answer func(http.ResponseWriter, *http.Request, []byte) bool) {
	w.site.SetIntercept(func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
		return len(content) > large && answer(writer, req, content)
	})
}

// The updater of each version installs the next one, in one run. A version that a
// program runs from stays until that program ends.
func TestThreeReleases(t *testing.T) {
	t.Parallel()

	here := newWorld(t)
	one := here.publish()
	here.run(here.first(), 0, one)
	here.started(here.firstStarts()...)

	// As each program of the first version does while it runs.
	running := here.lock(filepath.Join(here.root, "versions", one, program.InUse), files.Shared)

	two := here.publish()
	here.update(0, two)
	here.started(updateStarts()...)
	here.expect(two, two, one, two)

	three := here.publish()
	here.update(0, three)
	here.expect(three, three, one, two, three)
	here.run(here.program(filepath.Join(here.bin, "afakt")), 0, three)
	here.clear()

	running()

	// Nothing to do, so nothing goes: the version before is a way back by hand.
	here.update(0, three)
	here.started("afaktup-update")
	here.expect(three, three, one, two, three)

	four := here.publish()
	here.update(0, four)
	here.started(updateStarts()...)
	here.expect(four, four, three, four)
}

// lock takes the lock on the file at path, as another program would. The function
// that it returns ends the lock.
func (w *world) lock(path string, mode files.Mode) func() {
	w.Helper()

	lock, err := files.TryLock(path, mode)
	if err != nil || lock == nil {
		w.Fatal(err)

		return func() {} // For the nil analyzer.
	}

	w.Cleanup(func() { _ = lock.Unlock() }) // Fails harmlessly after the returned function.

	return func() {
		w.Helper()

		err := lock.Unlock()
		if err != nil {
			w.Fatal(err)
		}
	}
}

// stopOnce makes the registry call stop in the middle of one bundle, the next one
// after the returned value is set. Call it before the first request.
func (w *world) stopOnce(stop func(*http.Request)) *atomic.Bool {
	var next atomic.Bool

	w.onBundle(func(writer http.ResponseWriter, req *http.Request, content []byte) bool {
		if !next.CompareAndSwap(true, false) {
			return false
		}

		// Without the length, the client takes the end of the answer for the file's end.
		writer.Header().Set("Content-Length", strconv.Itoa(len(content)))
		_, _ = writer.Write(content[:large])
		_ = http.NewResponseController(writer).Flush()

		stop(req)

		return true
	})

	return &next
}

// waits runs an update during a wait. It reads the list, and leaves the release alone.
func (w *world) waits(current, updater string) {
	w.Helper()
	w.clear()

	downloads := len(w.site.Downloads())

	said := w.update(1, `("afaktup install" tries now): last update failed`)

	ok, _ := regexp.MatchString(`tries again in [1-9]\d* minutes?, at \d\d:\d\d [A-Z0-9+-]+`, said)
	if !ok {
		w.Errorf("wait message %q", said)
	}

	w.started("afaktup-update")
	w.links(current, updater)

	if now := len(w.site.Downloads()); now != downloads {
		w.Errorf("during the wait: %d downloads after %d", now, downloads)
	}
}

func hasData(path string) bool {
	info, err := os.Stat(path)

	return err == nil && info != nil && info.Size() > 0
}

// kill ends the updater, once a part of the bundle is in the file at path. It holds
// the connection until then: on a busy machine, an updater that sees a broken
// download can still empty its folder between the signal and its end.
func kill(path string, updater <-chan *os.Process, req *http.Request) {
	process := <-updater

	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()

	for !hasData(path) {
		select {
		case <-req.Context().Done(): // The updater gave up by itself.
			return
		case <-tick.C:
		}
	}

	_ = process.Kill()

	<-req.Context().Done()
}

func silence(_ string, _ <-chan *os.Process, req *http.Request) { <-req.Context().Done() }

// stoppedRun is a way for a run to stop before its end.
type stoppedRun struct {
	fault       string
	stop        func(path string, updater <-chan *os.Process, req *http.Request) // In the download.
	limit       string                                                           // For its commands.
	full        bool                                                             // No room on the disk.
	code        int
	want        string
	moved, left bool // The stopped run moved current, or left files in staging.
}

func stoppedRuns() map[string]stoppedRun {
	windows := exe("x") != "x"

	killed := -1 // The exit status after a signal.
	if windows {
		killed = 1 // It has no signals.
	}

	cases := map[string]stoppedRun{
		"killed_in_the_download":       {"", kill, "", false, killed, "", false, true},
		"killed_before_the_first_link": {"afakt kill", nil, "", false, killed, "", false, false},
		"killed_between_the_links":     {"afaktup kill", nil, "", false, killed, "", true, true},
		// The limit leaves the download alone. It has room for a busy machine to get there.
		"a_silent_server": {"", silence, "10s", false, 1, "no data arrived", false, false},
		"a_full_disk":     {"", nil, "", true, 1, "file too large", false, false},
	}
	// Windows has no limit on the size of the files that a process writes.
	if windows {
		delete(cases, "a_full_disk")
	}

	return cases
}

// stopping is the update that stops as test says.
func (w *world) stopping(test stoppedRun) *exec.Cmd {
	command := w.program(w.installed(), "update")
	if test.full {
		command = w.program("/bin/sh", "-c", `ulimit -f 2048; exec "$0" update`, w.installed())
	}

	if test.limit != "" {
		command.Env = append(command.Env, "STANDIN_LIMIT="+test.limit)
	}

	return command
}

// Whatever stops a run, the next one waits. The same release installs after the
// wait. If the release itself has the fault, a newer one installs at once.
func TestStoppedRuns(t *testing.T) {
	t.Parallel()

	for name, test := range stoppedRuns() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			here, started := newWorld(t), make(chan *os.Process, 1)
			stopNext := here.stopOnce(func(req *http.Request) {
				test.stop(filepath.Join(here.root, "staging", "bundle"), started, req)
			})
			one := here.publish()
			here.run(here.first(), 0, one)

			next := here.publish(test.fault)
			current, versions := one, []string{one}

			if test.moved {
				current, versions = next, append(versions, next)
			}

			stopNext.Store(test.stop != nil)

			command := here.stopping(test)
			out := here.start(command)

			started <- command.Process

			here.finish(command, out, test.code, test.want)
			here.links(current, one)

			left := here.names(filepath.Join(here.root, "staging"))
			if ahead := stopNext.Load(); ahead || len(left) > 0 != test.left {
				t.Errorf("stopped elsewhere: download ahead %t, staging %v", ahead, left)
			}

			here.waits(current, one)

			if test.fault == "" {
				here.endWait()
			} else {
				next = here.publish() // A newer one doesn't wait.
			}

			here.update(0, next)
			here.expect(next, next, append(versions, next)...)
		})
	}
}

// triedUpTo are the programs that a trial starts when the program broken fails.
// It takes them by their file names, where Windows puts afakt.exe after the
// others, and stops at the first failure.
func triedUpTo(broken string) []string {
	tried := programs()
	slices.SortFunc(tried, func(a, b string) int { return strings.Compare(exe(a), exe(b)) })

	return tried[:slices.Index(tried, broken)+1]
}

// One bad release after another. Each link stays at the last version that worked,
// and no release waits for the ones before it.
func TestBrokenReleases(t *testing.T) {
	t.Parallel()

	var bundles atomic.Int64

	here := newWorld(t)
	here.onBundle(func(http.ResponseWriter, *http.Request, []byte) bool {
		bundles.Add(1)

		return false
	})

	// update also checks how many bundles the run downloads, and what it starts.
	update := func(code int, want string, downloaded int64, starts ...string) {
		t.Helper()
		bundles.Store(0)
		here.clear()
		here.update(code, want)
		here.started(starts...)

		if got := bundles.Load(); got != downloaded {
			t.Errorf("%s: downloaded %d bundles, want %d", want, got, downloaded)
		}
	}

	one := here.publish()
	here.run(here.first(), 0, one)

	two := here.publish("afaktup broken")
	refused := "try afaktup check of " + two
	update(1, refused, 1, updateStarts()...)
	here.expect(two, one, one, two)

	// The second try downloads the release again, to repair it. The third doesn't.
	here.endWait()
	update(1, refused, 1, "afaktup-check---json", "afaktup-update")
	here.endWait()
	update(1, refused, 0, "afaktup-check---json", "afaktup-update")
	here.expect(two, one, one, two)

	three := here.publish("afakt broken")
	update(1, exe(afaktName)+" of "+three, 1,
		append(triedUpTo(afaktName), "afaktup-check---json", "afaktup-update")...)
	here.expect(two, three, one, two, three)

	idle := here.publish("afaktup idle")

	update(1, "it didn't find and verify a release", 1, updateStarts()...)
	here.expect(idle, three, two, three, idle)

	downloads := len(here.site.Downloads())

	here.publish("forged")
	update(1, "wrong signature", 0, "afaktup-update")
	here.expect(idle, three, three, idle)

	if now := len(here.site.Downloads()); now != downloads+2 { // The manifest and the signature.
		t.Errorf("a wrong signature: %d downloads after %d", now, downloads)
	}

	good := here.publish()
	update(0, good, 1, updateStarts()...)
	here.expect(good, good, three, idle, good)
}

// The signature is right, and the registry sends something else.
func TestChangedArchive(t *testing.T) {
	t.Parallel()

	var change atomic.Bool

	here, digests := newWorld(t), make(chan string, 1) // What the error has to say.
	here.onBundle(func(writer http.ResponseWriter, _ *http.Request, content []byte) bool {
		if !change.CompareAndSwap(true, false) {
			return false
		}

		changed := bytes.Clone(content)
		changed[large] ^= 1

		digests <- fmt.Sprintf("sha256:%x; want %d bytes, sha256:%x",
			sha256.Sum256(changed), len(content), sha256.Sum256(content))

		writer.Header().Set("Content-Length", strconv.Itoa(len(changed)))
		_, _ = writer.Write(changed)

		return true
	})

	one := here.publish()
	here.run(here.first(), 0, one)

	two := here.publish()

	change.Store(true)

	said := here.update(1, "invalid release bundle: got ")

	if len(digests) != 1 || !strings.Contains(said, <-digests) {
		t.Errorf("it doesn't name both digests: %s", said)
	}

	here.expect(one, one, one)

	// The right bytes install.
	here.endWait()
	here.update(0, two)
	here.expect(two, two, one, two)
}

// Two updates at once both succeed, and only one of them tries the new version.
func TestTwoAtOnce(t *testing.T) {
	t.Parallel()

	here := newWorld(t)
	one := here.publish()
	here.run(here.first(), 0, one)
	here.clear()

	two := here.publish()

	// Holds both back until both are there, as another afaktup would.
	unlock := here.lock(filepath.Join(here.root, "lock"), files.Exclusive)

	first, second := here.waitingUpdate(two), here.waitingUpdate(two)

	unlock()

	first()
	second()
	here.started(append(updateStarts(), "afaktup-update")...)
	here.expect(two, two, one, two)
}
