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

// Each query gets the answer to itself, with its own ID, however many programs use the same ID, and in whatever
// order the host answers.
func TestRelayPairsAnswers(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		ids := rapid.SliceOfN(rapid.Uint16Range(1, 3), 1, 8).Draw(run, "ids")
		order := rapid.Permutation(indexes(len(ids))).Draw(run, "order")
		relay := dns.NewRelay()

		var asking sync.WaitGroup

		answers := make([][]byte, len(ids))

		for i, id := range ids {
			asking.Go(func() {
				answer, err := relay.Ask(t.Context(), message(id, fmt.Sprint(i)))
				if err != nil {
					t.Error(err)
				}

				answers[i] = answer
			})
		}

		taken := make([][]byte, len(ids))

		for range ids {
			query, err := relay.NextLookup(t.Context())
			if err != nil {
				run.Fatal(err)
			}

			var i int

			_, err = fmt.Sscan(string(query[headerSize:]), &i)
			if err != nil {
				run.Fatal(err)
			}

			taken[i] = query
		}

		for _, i := range order {
			relay.AnswerLookup(append(bytes.Clone(taken[i]), " answered"...))
		}

		asking.Wait()

		for i, id := range ids {
			want := append(message(id, fmt.Sprint(i)), " answered"...)
			if !bytes.Equal(answers[i], want) {
				run.Fatalf("query %d got %q, want %q", i, answers[i], want)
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

// The guest holds at most 256 queries, and refuses one that the host wouldn't take.
func TestRelayLimits(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		relay := dns.NewRelay()

		for _, size := range []int{headerSize - 1, 4097} {
			_, err := relay.Ask(t.Context(), make([]byte, size))
			if err == nil {
				t.Errorf("a query of %d bytes was taken", size)
			}
		}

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

		var waiting []string

		done, cancel := context.WithCancel(t.Context())
		cancel()

		for range 256 {
			query, err := relay.NextLookup(t.Context())
			if err != nil {
				t.Fatal(err)
			}

			waiting = append(waiting, string(query[headerSize:]))
		}

		if slices.Contains(waiting, "over") {
			t.Error("the query over the limit went to the host")
		}

		_, err = relay.NextLookup(done)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("after the end: %v", err)
		}
	})
}
