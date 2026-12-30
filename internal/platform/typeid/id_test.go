// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package typeid_test

import (
	"errors"
	"testing"
	"time"

	"go.tbhb.dev/afakt/internal/platform/typeid"
)

func TestUUID(t *testing.T) {
	t.Parallel()

	for _, row := range []struct{ uuid, suffix string }{
		{"00000000-0000-0000-0000-000000000000", "00000000000000000000000000"},
		{"01890a5d-ac96-774b-bcce-b302099a8057", "01h455vb4pex5vsknk084sn02q"},
		{"ffffffff-ffff-ffff-ffff-ffffffffffff", "7zzzzzzzzzzzzzzzzzzzzzzzzz"},
	} {
		identifier, err := typeid.FromUUID("thing", row.uuid)
		if err != nil || identifier != "thing_"+row.suffix {
			t.Errorf("from %s: got %q, %v", row.uuid, identifier, err)
		}

		for _, value := range []string{"thing_" + row.suffix, row.suffix} {
			uuid, err := typeid.UUID("thing", value)
			if err != nil || uuid != row.uuid {
				t.Errorf("UUID of %s: got %q, %v", value, uuid, err)
			}
		}
	}
}

// The time and the bytes alone decide an ID. The version and the variant replace the
// first four bits and bits 16 and 17, whatever the caller gives there.
func TestFixedEntropy(t *testing.T) {
	t.Parallel()

	now := time.UnixMilli(1645557742000)

	for _, row := range []struct {
		random [10]byte
		uuid   string
		suffix string
	}{
		{
			[10]byte{}, "017f22e2-79b0-7000-8000-000000000000", "01fwhe4ydge008000000000000",
		},
		{
			[10]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
			"017f22e2-79b0-7fff-bfff-ffffffffffff", "01fwhe4ydgfzzvzzzzzzzzzzzz",
		},
		// The example of RFC 9562, with other bits in the place of its version and variant.
		{
			[10]byte{0xac, 0xc3, 0x58, 0xc4, 0xdc, 0x0c, 0x0c, 0x07, 0x39, 0x8f},
			"017f22e2-79b0-7cc3-98c4-dc0c0c07398f", "01fwhe4ydgfk1shh6w1g60eecf",
		},
	} {
		before := row.random
		got := typeid.New("thing", now, row.random)

		if got != "thing_"+row.suffix || typeid.Suffix(now, row.random) != row.suffix {
			t.Errorf("%x: got %q, want the suffix %q", row.random, got, row.suffix)
		}

		uuid, err := typeid.UUID("thing", got)
		if err != nil || uuid != row.uuid || row.random != before {
			t.Errorf("%x: got the UUID %q, %v, want %q", before, uuid, err, row.uuid)
		}
	}
}

func TestInvalidUUID(t *testing.T) {
	t.Parallel()

	for _, value := range []string{
		"",
		"01890a5d-ac96-774b-bcce-b302099a80",
		"01890a5d-ac96-774b-bcce-b302099a805700",
		"01890a5d-ac96-774b-bcce-b302099a805g",
		// The first 16 bytes are valid, and the rest is not.
		"01890a5d-ac96-774b-bcce-b302099a8057zz",
	} {
		got, err := typeid.FromUUID("thing", value)
		if !errors.Is(err, typeid.ErrID) || got != "" {
			t.Errorf("from %q: got %q, %v", value, got, err)
		}
	}

	for _, value := range []string{"", "other_01h455vb4pex5vsknk084sn02q", "thing_81h455vb4pex5vsknk084sn02q"} {
		got, err := typeid.UUID("thing", value)
		if !errors.Is(err, typeid.ErrID) || got != "" {
			t.Errorf("UUID of %q: got %q, %v", value, got, err)
		}
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	const suffix = "01h455vb4pex5vsknk084sn02q"

	for _, value := range []string{suffix, "thing_" + suffix} {
		got, err := typeid.Parse("thing", value)
		if err != nil || got != "thing_"+suffix {
			t.Errorf("parse %q: got %q, %v", value, got, err)
		}
	}

	for _, value := range []string{
		"", "other_" + suffix, suffix[1:], suffix + "0",
		"8" + suffix[1:], // Above 128 bits.
		// Crockford's alphabet has no i, l, o or u, and a TypeID is lowercase.
		suffix[:25] + "i", suffix[:25] + "l", suffix[:25] + "o", suffix[:25] + "u",
		suffix[:25] + "A", suffix[:25] + "-", suffix[:25] + "\n",
	} {
		got, err := typeid.Parse("thing", value)
		if !errors.Is(err, typeid.ErrID) || got != "" {
			t.Errorf("parse %q: got %q, %v", value, got, err)
		}
	}
}
