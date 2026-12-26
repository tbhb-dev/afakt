// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktwatchdog

import (
	"io"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func TestWriter(t *testing.T) {
	t.Parallel()

	var out strings.Builder

	log, end := newWriter(&out, 2, time.Minute)
	line := []byte("one\n")
	_, err := log.Write(line)

	copy(line, "two\n") // A caller may use its buffer again.

	_, _ = log.Write(line)

	end()

	if err != nil || out.String() != "one\ntwo\n" {
		t.Errorf("%q, %v", &out, err)
	}
}

func TestWriterWithoutReader(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		reader, out := io.Pipe()
		start := time.Now()
		log, end := newWriter(out, 2, time.Second)

		for range 100 {
			count, err := log.Write([]byte("line"))
			if count != 4 || err != nil {
				t.Fatalf("%d, %v", count, err)
			}
		}

		if waited := time.Since(start); waited != 0 {
			t.Errorf("the writes waited %v", waited)
		}

		end()

		if waited := time.Since(start); waited != time.Second {
			t.Errorf("the end waited %v", waited)
		}

		_ = reader.Close()
	})
}
