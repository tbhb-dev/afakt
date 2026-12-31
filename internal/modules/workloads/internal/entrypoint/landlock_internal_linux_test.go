// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package entrypoint //nolint:testpackage // Tests the unexported checks.

import (
	"errors"
	"slices"
	"syscall"
	"testing"
)

func TestKernelTooOld(t *testing.T) {
	t.Parallel()

	old, oldest := checkABI(minimumABI-1), checkABI(minimumABI)
	if !errors.Is(old, ErrLandlockUnavailable) || oldest != nil {
		t.Errorf("one version too old: %v, the oldest: %v", old, oldest)
	}
}

func TestWideRulesValid(t *testing.T) {
	t.Parallel()

	var limits Landlock

	limits.Rules = RulesWide
	if !limits.valid() {
		t.Error("wide rules should be valid")
	}
}

// The launcher runs these in a child process, where coverage can't see them.
func TestParseRefuses(t *testing.T) {
	t.Parallel()

	for name, args := range map[string][]string{
		"no argument":   nil,
		"not JSON":      {"sh"},
		"no command":    {`{"dir":"/","command":[]}`},
		"relative home": {`{"dir":"/","command":["sh"],"landlock":{"rules":"launch","home":"a"}}`},
	} {
		_, err := parse(args)
		if !errors.Is(err, errRequest) {
			t.Errorf("%s: got %v", name, err)
		}
	}

	request, err := parse([]string{`{"dir":"/","command":["sh"]}`})
	if err != nil || request.Dir != "/" {
		t.Errorf("a whole request: %+v and %v", request, err)
	}
}

func TestCandidates(t *testing.T) {
	t.Setenv("PATH", "/bin::/usr/bin")

	found, named := candidates("sh"), candidates("a/sh")
	if want := []string{"/bin/sh", "./sh", "/usr/bin/sh"}; !slices.Equal(found, want) ||
		!slices.Equal(named, []string{"a/sh"}) {
		t.Errorf("by name: %q, by path: %q", found, named)
	}
}

func TestMissing(t *testing.T) {
	t.Parallel()

	if !missing(syscall.ENOENT) || !missing(syscall.ENOTDIR) || missing(syscall.EACCES) {
		t.Error("only a file or folder that isn't there is missing")
	}
}

func TestCommonPortsLeaveTheGuestsListeners(t *testing.T) {
	t.Parallel()

	servers, others := commonPorts()
	for _, port := range []uint64{14443, 15001} {
		if slices.Contains(servers, port) || slices.Contains(others, port) {
			t.Errorf("a task may use the guest's port %d", port)
		}
	}
}
