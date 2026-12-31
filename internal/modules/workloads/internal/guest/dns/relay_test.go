// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package dns_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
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

// A query of a size that the host doesn't take never goes to it.
func TestRelayRefusesOtherSizes(t *testing.T) {
	t.Parallel()

	for _, size := range []int{headerSize - 1, 4097} {
		_, err := dns.NewRelay().Ask(t.Context(), make([]byte, size))
		if err == nil {
			t.Errorf("a query of %d bytes was taken", size)
		}
	}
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

// The guest holds at most 256 queries, and refuses the next one at once.
func TestRelayLimits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		relay := dns.NewRelay()

		var asking sync.WaitGroup

		for range 256 {
			asking.Go(func() { _, _ = relay.Ask(t.Context(), message(1, "held")) })
		}

		synctest.Wait()

		began := time.Now()

		_, err := relay.Ask(t.Context(), message(1, "over"))
		if err == nil || time.Since(began) != 0 {
			t.Errorf("the query over the limit got %v after %s", err, time.Since(began))
		}

		asking.Wait()

		// What nobody took still fills the queue, so a new query is refused at once.
		_, err = relay.Ask(t.Context(), message(1, "behind"))
		if err == nil || time.Since(began) != 4500*time.Millisecond {
			t.Errorf("with a full queue: %v after %s", err, time.Since(began))
		}

		if slices.Contains(waiting(t, relay), "over") {
			t.Error("the query over the limit went to the host")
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
		if len(query) < headerSize || len(query) > 4096 {
			return // TestRelayRefusesOtherSizes has these.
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
