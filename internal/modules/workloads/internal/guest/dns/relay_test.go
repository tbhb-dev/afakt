// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package dns_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads/internal/guest/dns"
)

// message is bytes with a DNS message's header length, with the ID and the text after it.
func message(id uint16, text string) []byte {
	made := binary.BigEndian.AppendUint16(nil, id)

	return append(made, fmt.Sprintf("%-10s%s", "", text)...)
}

// askAll has one program for each ID ask the relay, and returns what each one gets once they're done.
func askAll(t *testing.T, relay *dns.Relay, ids []uint16) func() [][]byte {
	t.Helper()

	var asking sync.WaitGroup

	answers := make([][]byte, len(ids))

	for index, id := range ids {
		asking.Go(func() {
			answer, err := relay.Ask(t.Context(), message(id, strconv.Itoa(index)))
			if err != nil {
				t.Error(err)
			}

			answers[index] = answer
		})
	}

	return func() [][]byte {
		asking.Wait()

		return answers
	}
}

// taken are the queries that the relay has for the host, each in the place of its program.
func taken(t *testing.T, run *rapid.T, relay *dns.Relay, count int) [][]byte {
	t.Helper()

	made := make([][]byte, count)

	for range count {
		query, err := relay.NextLookup(t.Context())
		if err != nil || query == nil {
			run.Fatal(err)

			return nil
		}

		index, err := strconv.Atoi(strings.TrimSpace(string(query[headerSize-2:])))
		if err != nil || index >= count {
			run.Fatalf("got the query %q: %v", query, err)
		}

		made[index] = query
	}

	return made
}

// Each query gets the answer to itself, with its own ID, however many programs use the same ID, and in whatever
// order the host answers.
func TestRelayPairsAnswers(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		ids := rapid.SliceOfN(rapid.Uint16Range(1, 3), 1, 8).Draw(run, "ids")
		relay := dns.NewRelay()
		done := askAll(t, relay, ids)
		queries := taken(t, run, relay, len(ids))

		for _, index := range rapid.Permutation(indexes(len(ids))).Draw(run, "order") {
			relay.AnswerLookup(append(bytes.Clone(queries[index]), " answered"...))
		}

		for index, answer := range done() {
			want := append(message(ids[index], strconv.Itoa(index)), " answered"...)
			if !bytes.Equal(answer, want) {
				run.Fatalf("query %d got %q, want %q", index, answer, want)
			}
		}
	})
}

const headerSize = 12

func indexes(count int) []int {
	made := make([]int, count)
	for i := range made {
		made[i] = i
	}

	return made
}

// A host that says nothing ends each wait within 4.5 s, and its late answer goes nowhere.
func TestRelayEndsTheWait(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		relay := dns.NewRelay()
		began := time.Now()

		_, err := relay.Ask(t.Context(), message(1, "first"))
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(began) != 4500*time.Millisecond {
			t.Fatalf("got %v after %s", err, time.Since(began))
		}

		late, err := relay.NextLookup(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		second := make(chan []byte, 1)

		go func() {
			answer, _ := relay.Ask(t.Context(), message(1, "second"))
			second <- answer
		}()

		query, err := relay.NextLookup(t.Context())
		if err != nil {
			t.Fatal(err)
		}

		relay.AnswerLookup(late) // The first query's answer, after its end.
		relay.AnswerLookup(query[:4])
		relay.AnswerLookup(query)

		if got := <-second; !bytes.Equal(got, message(1, "second")) {
			t.Errorf("the second query got %q", got)
		}
	})
}

// nothingWaits checks that the relay has no query for the host. It's for a synctest bubble.
func nothingWaits(t *testing.T, relay *dns.Relay) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	query, err := relay.NextLookup(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the host has a query of %d bytes: %v", len(query), err)
	}
}

// A query that the host would refuse or drop is refused at once, and never goes to it.
func TestRelayRefusesWhatTheHostWontAnswer(t *testing.T) {
	t.Parallel()

	answer := message(1, "an answer")
	answer[2] = 0x80

	for _, query := range [][]byte{make([]byte, headerSize-1), make([]byte, 4097), answer} {
		synctest.Test(t, func(t *testing.T) {
			relay := dns.NewRelay()
			began := time.Now()

			_, err := relay.Ask(t.Context(), query)
			if err == nil || time.Since(began) != 0 {
				t.Errorf("a query of %d bytes got %v after %s", len(query), err, time.Since(began))
			}

			nothingWaits(t, relay)
		})
	}
}

// askAndTake has one program ask the relay, and takes its query as the host does. It returns the query, and what
// the program gets once it's done.
func askAndTake(
	ctx context.Context, t *testing.T, relay *dns.Relay, text string,
) ([]byte, func() []byte) {
	t.Helper()

	var (
		asking sync.WaitGroup
		got    []byte
	)

	asking.Go(func() {
		var err error

		got, err = relay.Ask(ctx, message(1, text))
		if err != nil && text != "unanswered" {
			t.Error(err)
		}
	})

	query, err := relay.NextLookup(ctx)
	if err != nil {
		t.Fatal(err)
	}

	return query, func() []byte {
		asking.Wait()

		return got
	}
}

// goAround has 65,535 queries asked and answered, one after the other, so that the count of the IDs is back before
// the last one that it gave.
func goAround(t *testing.T, relay *dns.Relay) {
	t.Helper()

	for range math.MaxUint16 {
		query, done := askAndTake(t.Context(), t, relay, "between")
		relay.AnswerLookup(query)
		done()
	}
}

// A late answer doesn't reach a newer query, also after the IDs went around.
func TestRelayKeepsTheIDOfALateAnswer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		relay := dns.NewRelay()
		late, done := askAndTake(t.Context(), t, relay, "unanswered")
		done()
		goAround(t, relay)

		query, done := askAndTake(t.Context(), t, relay, "second")
		relay.AnswerLookup(late)
		relay.AnswerLookup(query)

		if got := done(); !bytes.Equal(got, message(1, "second")) {
			t.Errorf("the second query got %q", got)
		}
	})
}

// held is a context that stops Ask after the host's answer and before the end of its query: the context package
// calls what AfterFunc returned when Ask cancels the context that it made of this one.
type held struct{ done, resume chan struct{} }

func (held) Deadline() (time.Time, bool) { return time.Time{}, false }

func (h held) Done() <-chan struct{} { return h.done }

func (held) Err() error { return nil }

func (held) Value(any) any { return nil }

func (h held) AfterFunc(func()) func() bool {
	return func() bool {
		<-h.resume

		return true
	}
}

// The end of an answered query leaves the newer one, which has its ID by then.
func TestRelayEndsOnlyItsOwnQuery(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		relay := dns.NewRelay()
		ctx := held{done: make(chan struct{}), resume: make(chan struct{})}
		first, firstDone := askAndTake(ctx, t, relay, "first")
		relay.AnswerLookup(first)
		synctest.Wait()
		goAround(t, relay)

		query, done := askAndTake(t.Context(), t, relay, "second")

		close(ctx.resume)
		firstDone()
		relay.AnswerLookup(query)

		if got := done(); !bytes.Equal(got, message(1, "second")) {
			t.Errorf("the second query got %q", got)
		}
	})
}

// A host that takes queries and never answers them uses up the IDs. The next query is then refused at once.
func TestRelayRefusesWithoutAFreeID(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		relay := dns.NewRelay()

		for range (math.MaxUint16 + 1) / 256 {
			var asking sync.WaitGroup

			for range 256 {
				asking.Go(func() { _, _ = relay.Ask(t.Context(), message(1, "held")) })
			}

			waiting(t, relay)
			asking.Wait()
		}

		began := time.Now()

		_, err := relay.Ask(t.Context(), message(1, "over"))
		if err == nil || time.Since(began) != 0 {
			t.Errorf("without a free ID: %v after %s", err, time.Since(began))
		}
	})
}

// waiting takes the 256 queries that the relay has for the host.
func waiting(t *testing.T, relay *dns.Relay) []string {
	t.Helper()

	made := make([]string, 0, 256)

	for range 256 {
		query, err := relay.NextLookup(t.Context())
		if err != nil || query == nil {
			t.Fatal(err)

			return nil
		}

		made = append(made, string(query[headerSize:]))
	}

	return made
}

// The guest holds at most 256 queries, also once the host has taken them all, and refuses the next one at once.
func TestRelayLimits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		relay := dns.NewRelay()

		var asking sync.WaitGroup

		ask := func() {
			for range 256 {
				asking.Go(func() { _, _ = relay.Ask(t.Context(), message(1, "held")) })
			}
		}

		ask()
		waiting(t, relay)

		began := time.Now()

		_, err := relay.Ask(t.Context(), message(1, "over"))
		if err == nil || time.Since(began) != 0 {
			t.Errorf("the query over the limit got %v after %s", err, time.Since(began))
		}

		nothingWaits(t, relay)
		asking.Wait()

		// What nobody took still fills the queue after its wait, so a new query is refused at once.
		ask()
		asking.Wait()

		began = time.Now()

		_, err = relay.Ask(t.Context(), message(1, "behind"))
		if err == nil || time.Since(began) != 0 {
			t.Errorf("with a full queue: %v after %s", err, time.Since(began))
		}

		if slices.Contains(waiting(t, relay), "behind") {
			t.Error("the refused query went to the host")
		}

		done, cancel := context.WithCancel(t.Context())
		cancel()

		_, err = relay.NextLookup(done)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("after the end: %v", err)
		}
	})
}

// Whatever a program asks and whatever the host answers, the program gets only an answer with the ID that its
// query went out under, and then with its own ID.
func FuzzRelay(f *testing.F) {
	f.Add(message(7, "a query"), message(1, "an answer"))
	f.Add(message(7, "a query"), message(2, "for another"))

	f.Fuzz(func(t *testing.T, query, answer []byte) {
		if len(query) < headerSize || len(query) > 4096 || query[2]&0x80 != 0 {
			return // TestRelayRefusesWhatTheHostWontAnswer has these.
		}

		relay := dns.NewRelay()
		ctx, cancel := context.WithCancel(t.Context())

		defer cancel()

		var (
			asking sync.WaitGroup
			got    []byte
			err    error
		)

		asking.Go(func() { got, err = relay.Ask(ctx, query) })

		sent, sendErr := relay.NextLookup(ctx)
		if sendErr != nil || !bytes.Equal(sent[2:], query[2:]) {
			t.Fatalf("the host got %q: %v", sent, sendErr)
		}

		relay.AnswerLookup(bytes.Clone(answer))

		var want []byte

		if len(answer) >= headerSize && bytes.Equal(answer[:2], sent[:2]) {
			want = append(bytes.Clone(query[:2]), answer[2:]...)
		} else {
			cancel() // Nothing else ends the wait for this query soon.
		}

		asking.Wait()

		if !bytes.Equal(got, want) || (want == nil) != errors.Is(err, context.Canceled) {
			t.Fatalf("got %q and %v, want %q", got, err, want)
		}
	})
}
