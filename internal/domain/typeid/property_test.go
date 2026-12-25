// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package typeid_test

import (
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/domain/typeid"
)

// Run a failed case again with the seed from its output:
//
//	bazelisk test //internal/domain/typeid:typeid_test --test_arg=-rapid.seed=SEED

const digits = "0123456789abcdefghjkmnpqrstvwxyz"

// prefixes draws afakt's kinds of ID, and any other prefix that a TypeID can have.
func prefixes() *rapid.Generator[string] {
	return rapid.OneOf(
		rapid.SampledFrom([]string{
			"agent_launch",
			"deployment",
			"grant",
			"llm_profile",
			"outbox_message",
			"project",
			"secret",
			"workload",
			"workspace",
		}),
		rapid.StringMatching(`[a-z]([a-z_]{0,61}[a-z])?`),
	)
}

// A new ID of any kind reads back the same, with its prefix or without. It's a
// UUIDv7 that holds the time to the millisecond.
func TestNewReadsBack(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		prefix := prefixes().Draw(run, "prefix")

		// A UUIDv7 has 48 bits for the time, from 1970 on.
		milliseconds := rapid.Int64Range(0, 1<<48-1).Draw(run, "milliseconds")

		// rapid shrinks only a failure that repeats word for word, so the random
		// digits go into the log and not into the message.
		written := typeid.New(prefix, time.UnixMilli(milliseconds))

		for _, value := range []string{written, strings.TrimPrefix(written, prefix+"_")} {
			read, err := typeid.Parse(prefix, value)
			if err != nil || read != written {
				run.Logf("%q reads back as %q, %v", value, read, err)
				run.Fatal("a new ID doesn't read back the same")
			}
		}

		stamp := fmt.Sprintf("%012x", milliseconds)
		want := regexp.MustCompile(`^` + stamp[:8] + `-` + stamp[8:] + `-7...-[89ab]...-.{12}$`)

		uuid, err := typeid.UUID(prefix, written)
		if err != nil || !want.MatchString(uuid) {
			run.Logf("%q has the UUID %q, %v", written, uuid, err)
			run.Fatalf("a new ID isn't a UUIDv7 of the time %s", stamp)
		}
	})
}

// Every UUID reads back the same from the ID that it's written as. The database
// relies on it: PostgreSQL keeps the UUID, and SQLite keeps the ID.
func TestUUIDReadsBack(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		prefix := prefixes().Draw(run, "prefix")
		data := hex.EncodeToString(rapid.SliceOfN(rapid.Byte(), 16, 16).Draw(run, "data"))
		uuid := strings.Join(
			[]string{data[:8], data[8:12], data[12:16], data[16:20], data[20:]},
			"-",
		)

		identifier, err := typeid.FromUUID(prefix, uuid)
		if err != nil {
			run.Fatalf("%s has no ID: %v", uuid, err)
		}

		read, err := typeid.UUID(prefix, identifier)
		if err != nil || read != uuid {
			run.Fatalf("%s is %q, which reads back as %q, %v", uuid, identifier, read, err)
		}
	})
}

// The parser accepts an ID in one spelling only, with or without its prefix, and
// always returns the one with the prefix. Writing the ID's UUID gives the same
// spelling, so no two IDs that differ as text are the same ID. All else is ErrID.
func TestOneSpelling(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(run *rapid.T) {
		prefix := prefixes().Draw(run, "prefix")

		// The first digit has three bits, so 8 is the lowest that's too large.
		suffix := []rune(rapid.StringMatching(`([0-7]|[78])[`+digits+`]{25}`).Draw(run, "suffix"))

		// Most values have one wrong character, or one too many or too few.
		start := rapid.IntRange(0, len(suffix)).Draw(run, "start")
		end := min(len(suffix), start+rapid.IntRange(0, 1).Draw(run, "removed"))
		character := rapid.OneOf(rapid.RuneFrom([]rune(digits+"ABCXYZilouILOU-_ \n")), rapid.Rune())
		added := rapid.StringOfN(character, 0, 1, -1).Draw(run, "added")
		text := string(suffix[:start]) + added + string(suffix[end:])
		value := rapid.SampledFrom([]string{"", prefix + "_", "other_"}).Draw(run, "before") + text

		want, wantErr := "", typeid.ErrID
		if regexp.MustCompile(`^(` + prefix + `_)?[0-7][` + digits + `]{25}$`).MatchString(value) {
			want, wantErr = prefix+"_"+text, nil
		}

		read, err := typeid.Parse(prefix, value)
		if read != want || !errors.Is(err, wantErr) {
			run.Fatalf("%q reads as %q, %v, and not as %q, %v", value, read, err, want, wantErr)
		}

		if err != nil {
			return
		}

		uuid, err := typeid.UUID(prefix, value)
		if err != nil {
			run.Fatalf("%q has no UUID: %v", value, err)
		}

		written, err := typeid.FromUUID(prefix, uuid)
		if err != nil || written != read {
			run.Fatalf("%q is %s, which is written as %q, %v", read, uuid, written, err)
		}
	})
}
