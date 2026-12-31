// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"

	"go.tbhb.dev/afakt/internal/modules/workloads"
	"go.tbhb.dev/afakt/internal/modules/workloads/internal/domain"
	"go.tbhb.dev/afakt/internal/platform/bytesize"
)

func TestParseDisks(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		flags []string
		want  string
	}{
		{[]string{"workspace"}, "--disk needs NAME=SIZE, such as workspace=64GiB"},
		{[]string{"=2GiB"}, "--disk needs NAME=SIZE, such as workspace=64GiB"},
		{[]string{"work=2GiB"}, `--disk has no disk "work": use workspace or scratch`},
		{[]string{"home=2GiB"}, "--disk home: a local workload keeps its home folder on the scratch disk, so set scratch"},
		{[]string{"workspace=1GiB", "workspace=2GiB"}, "--disk workspace is given twice"},
	} {
		_, err := domain.ParseDisks(test.flags)
		if err == nil || err.Error() != test.want {
			t.Errorf("%v: got %v, want %s", test.flags, err, test.want)
		}
	}

	const badSize = "--disk workspace needs a size above zero and up to 1TiB, in B, KiB, MiB, GiB, or TiB"

	for _, value := range []string{
		"", "-1GiB", "1GB", "1e1GiB", "0B", "1.0000000000000001TiB", strings.Repeat("9", 4096) + "B",
	} {
		_, err := domain.ParseDisks([]string{"workspace=" + value})
		if err == nil || err.Error() != badSize {
			t.Errorf("%.24q: got %v, want %s", value, err, badSize)
		}
	}
}

func TestParseDisksBoundaries(t *testing.T) {
	t.Parallel()

	cases := map[string]int64{
		"0.0000000000000001B":   2 << 30,
		"0009GiB":               16 << 30,
		"2.0000000000000001GiB": 4 << 30,
		"2." + strings.Repeat("0", 4096) + "1GiB": 4 << 30,
		"2." + strings.Repeat("0", 4096) + "GiB":  2 << 30,
	}
	for boundary := int64(2 << 30); boundary <= 1<<40; boundary *= 2 {
		cases[fmt.Sprintf("%d.9999999999999999B", boundary-1)] = boundary
		cases[fmt.Sprintf("%dB", boundary)] = boundary
		cases[fmt.Sprintf("%d.0000000000000001B", boundary)] = boundary * 2
	}

	for value, size := range cases {
		got, err := domain.ParseDisks([]string{"workspace=" + value})
		want := workloads.DiskSizes{Workspace: size, Scratch: 0}

		if size > 1<<40 {
			if err == nil {
				t.Errorf("%q: accepted %+v above 1 TiB", value, got)
			}
		} else if err != nil || got != want {
			t.Errorf("%.24q: got %+v, %v, want %+v", value, got, err, want)
		}
	}
}

func TestParseDisksProperties(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		const scale = 1_000_000_000

		unit := rapid.IntRange(0, 4).Draw(draw, "unit")
		multiplier := int64(1) << (unit * 10)
		whole := rapid.Int64Range(0, (1<<40)/multiplier).Draw(draw, "whole")
		fraction := rapid.Int64Range(0, scale-1).Draw(draw, "fraction")
		units := [...]string{"B", "KiB", "MiB", "GiB", "TiB"}
		value := fmt.Sprintf("%d.%09d%s", whole, fraction, units[unit])
		flags := []string{"workspace=" + value, "scratch=3GiB"}

		// Compare scaled integers, with no parsing, division or rounding.
		scaled := func(bytes int64) *big.Int {
			return new(big.Int).Mul(big.NewInt(bytes), big.NewInt(scale))
		}
		request := scaled(whole)
		request.Add(request, big.NewInt(fraction)).Mul(request, big.NewInt(multiplier))

		got, err := domain.ParseDisks(flags)
		if request.Sign() == 0 || request.Cmp(scaled(1<<40)) > 0 {
			if err == nil {
				draw.Fatalf("%s: accepted %+v", value, got)
			}

			return
		}

		if err != nil || got.Scratch != 4<<30 || !validRoundedSize(got.Workspace, request, scaled) {
			draw.Fatalf("%s: got %+v, %v", value, got, err)
		}

		slices.Reverse(flags)

		reversed, err := domain.ParseDisks(flags)
		if err != nil || got != reversed {
			draw.Fatalf("same flags in reverse order: %+v, %v", reversed, err)
		}

		duplicate := rapid.IntRange(0, 1).Draw(draw, "duplicate")

		_, err = domain.ParseDisks(append(flags, flags[duplicate]))
		if err == nil {
			draw.Fatalf("accepted duplicate %s", flags[duplicate])
		}
	})
}

func validRoundedSize(size int64, request *big.Int, scaled func(int64) *big.Int) bool {
	return size >= 2<<30 && size <= 1<<40 && size&(size-1) == 0 &&
		request.Cmp(scaled(size)) <= 0 && (size == 2<<30 || request.Cmp(scaled(size/2)) > 0)
}

// The spec of a new job never keeps another size than a power of two from 2 GiB
// to 1 TiB, and a disk that nobody asked a size for has its default.
func TestStoredDisks(t *testing.T) {
	t.Parallel()

	const smallest, medium, large = "2GiB", "32GiB", "64GiB"

	for asked, want := range map[workloads.JobDisks]workloads.JobDisks{
		{Workspace: "", Scratch: ""}:           {Workspace: medium, Scratch: large},
		{Workspace: "63GiB", Scratch: ""}:      {Workspace: large, Scratch: large},
		{Workspace: "", Scratch: "1B"}:         {Workspace: medium, Scratch: smallest},
		{Workspace: "1TiB", Scratch: "1.5GiB"}: {Workspace: "1TiB", Scratch: smallest},
	} {
		got, err := domain.StoredDisks(asked)
		if err != nil || got != want {
			t.Errorf("%+v: got %+v, %v, want %+v", asked, got, err, want)
		}
	}

	for _, bad := range []string{"0B", "2TiB", "1GB", "workspace", "-1GiB"} {
		for _, asked := range []workloads.JobDisks{{Workspace: bad, Scratch: ""}, {Workspace: "", Scratch: bad}} {
			got, err := domain.StoredDisks(asked)
			if !errors.Is(err, workloads.ErrInvalidWorkload) ||
				got != (workloads.JobDisks{Workspace: "", Scratch: ""}) {
				t.Errorf("%+v: got %+v, %v", asked, got, err)
			}
		}
	}
}

func TestStoredDisksProperties(t *testing.T) {
	t.Parallel()

	rapid.Check(t, func(draw *rapid.T) {
		size := rapid.OneOf(
			rapid.Just(""),
			rapid.StringMatching(`[0-9]{1,13}(\.[0-9]{1,3})?(B|KiB|MiB|GiB|TiB)`),
		)
		asked := workloads.JobDisks{
			Workspace: size.Draw(draw, "workspace"),
			Scratch:   size.Draw(draw, "scratch"),
		}

		got, err := domain.StoredDisks(asked)
		if err != nil {
			return
		}

		for _, kept := range []string{got.Workspace, got.Scratch} {
			bytes, err := bytesize.ParseBytes(kept)
			if err != nil || bytes < 2<<30 || bytes > 1<<40 || bytes&(bytes-1) != 0 {
				draw.Fatalf("%+v: kept %q", asked, kept)
			}
		}

		again, err := domain.StoredDisks(got)
		if err != nil || again != got {
			draw.Fatalf("a kept size changed: %+v, %v", again, err)
		}
	})
}

func FuzzParseDisks(f *testing.F) {
	f.Fuzz(func(_ *testing.T, value string) {
		_, _ = domain.ParseDisks([]string{value})
	})
}
