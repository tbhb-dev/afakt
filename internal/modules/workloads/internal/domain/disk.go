// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain

import (
	"cmp"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"go.tbhb.dev/afakt/internal/modules/workloads"
)

var (
	binarySize    = regexp.MustCompile(`^([0-9]+(?:\.[0-9]+)?)(B|KiB|MiB|GiB|TiB)$`)
	errDiskOption = errors.New("--disk needs NAME=SIZE, such as workspace=64GiB")
	errHomeDisk   = errors.New(
		"--disk home: a local workload keeps its home folder on the scratch disk, so set scratch",
	)
	errDiskName  = errors.New("use workspace or scratch")
	errDiskTwice = errors.New("is given twice")
	errDiskSize  = errors.New("needs a size above zero and up to 1TiB, in B, KiB, MiB, GiB, or TiB")
)

// Each successive binary unit is 2^10 times the previous one.
func binaryUnitExponent(unit string) int {
	const unitShift = 10

	return strings.IndexByte("BKMGT", unit[0]) * unitShift
}

// ParseDisks reads disk sizes such as "workspace=64GiB". It rounds each one up
// to a power of two, from 2 GiB. A disk that isn't named keeps its default.
func ParseDisks(values []string) (workloads.DiskSizes, error) {
	var sizes workloads.DiskSizes

	targets := map[string]*int64{"workspace": &sizes.Workspace, "scratch": &sizes.Scratch}

	for _, value := range values {
		name, size, ok := strings.Cut(value, "=")
		target := targets[name]

		switch {
		case !ok || name == "":
			return workloads.DiskSizes{}, errDiskOption
		case name == "home":
			return workloads.DiskSizes{}, errHomeDisk
		case target == nil:
			return workloads.DiskSizes{}, fmt.Errorf("--disk has no disk %q: %w", name, errDiskName)
		case *target != 0:
			return workloads.DiskSizes{}, fmt.Errorf("--disk %s %w", name, errDiskTwice)
		}

		*target = roundedDiskSize(size)
		if *target == 0 {
			return workloads.DiskSizes{}, fmt.Errorf("--disk %s %w", name, errDiskSize)
		}
	}

	defaults := workloads.DefaultDiskSizes()

	return workloads.DiskSizes{
		Workspace: cmp.Or(sizes.Workspace, defaults.Workspace),
		Scratch:   cmp.Or(sizes.Scratch, defaults.Scratch),
	}, nil
}

func roundedDiskSize(value string) int64 {
	parts := binarySize.FindStringSubmatch(value)
	if parts == nil {
		return 0
	}

	whole, fraction, _ := strings.Cut(parts[1], ".")
	whole = strings.TrimLeft(whole, "0")

	const maxWholeDigits = len("1099511627776") // 1 TiB in bytes.
	if len(whole) > maxWholeDigits {
		return 0
	}

	exponent := binaryUnitExponent(parts[2])
	fraction = strings.TrimRight(fraction, "0")
	// Every boundary in this unit has at most exponent decimal places.
	// A nonzero digit after those places preserves the exact ordering.
	if len(fraction) > exponent {
		fraction = fraction[:exponent] + "1"
	}

	amount, _ := new(big.Rat).SetString("0" + whole + "." + fraction)
	if amount.Sign() == 0 {
		return 0
	}

	var limit big.Rat

	amount.Mul(amount, limit.SetInt64(1<<exponent))

	for size := int64(workloads.MinDiskSize); size <= workloads.MaxDiskSize; size *= 2 {
		if amount.Cmp(limit.SetInt64(size)) <= 0 {
			return size
		}
	}

	return 0
}
