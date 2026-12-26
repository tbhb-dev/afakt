// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

//go:build linux

package vmsandbox //nolint:testpackage // The filter has no exported form.

import (
	"encoding/binary"
	"slices"
	"testing"

	"golang.org/x/net/bpf"
	"golang.org/x/sys/unix"
)

// The complete answers of a filter, with their error numbers.
const (
	allowed = uint32(unix.SECCOMP_RET_ALLOW)
	refused = unix.SECCOMP_RET_ERRNO | uint32(unix.EPERM)
	unknown = unix.SECCOMP_RET_ERRNO | uint32(unix.ENOSYS)
	killed  = uint32(unix.SECCOMP_RET_KILL_PROCESS)
)

const (
	ownPID = 4321
	x32    = 0x40000000
	none   = ^uint32(0) // The architecture doesn't have the call.

	namespaces = unix.CLONE_NEWNS | unix.CLONE_NEWCGROUP | unix.CLONE_NEWUTS |
		unix.CLONE_NEWIPC | unix.CLONE_NEWUSER | unix.CLONE_NEWPID | unix.CLONE_NEWNET
	threadFlags = unix.CLONE_VM | unix.CLONE_FS | unix.CLONE_FILES | unix.CLONE_SIGHAND |
		unix.CLONE_THREAD | unix.CLONE_SYSVSEM | unix.CLONE_SETTLS |
		unix.CLONE_PARENT_SETTID | unix.CLONE_CHILD_CLEARTID
)

// A policyRule is the answer to one system call, by the low half of its first
// argument. The policy is written out here, apart from the code that it checks.
type policyRule struct {
	name         string
	amd64, arm64 uint32
	answer       func(arg0 uint32) uint32
}

func seccompPolicy() []policyRule {
	always := func(answer uint32) func(uint32) uint32 {
		return func(uint32) uint32 { return answer }
	}
	only := func(value uint32) func(uint32) uint32 {
		return func(arg0 uint32) uint32 {
			if arg0 == value {
				return allowed
			}

			return refused
		}
	}
	noNamespace := func(flags uint32) uint32 {
		if flags&namespaces != 0 {
			return refused
		}

		return allowed
	}
	deny, unixSocket, self := always(refused), only(unix.AF_UNIX), only(ownPID)

	return []policyRule{
		{"io_uring_setup", 425, 425, deny},
		{"io_uring_enter", 426, 426, deny},
		{"io_uring_register", 427, 427, deny},
		{"ptrace", 101, 117, deny},
		{"process_vm_readv", 310, 270, deny},
		{"process_vm_writev", 311, 271, deny},
		{"pidfd_getfd", 438, 438, deny},
		{"pidfd_open", 434, 434, deny},
		{"kcmp", 312, 272, deny},
		{"pidfd_send_signal", 424, 424, deny},
		{"linkat", 265, 37, deny},
		{"symlinkat", 266, 36, deny},
		{"unshare", 272, 97, deny},
		{"setns", 308, 268, deny},
		{"link", 86, none, deny},
		{"symlink", 88, none, deny},
		{"clone3", 435, 435, always(unknown)},
		{"clone", 56, 220, noNamespace},
		{"socket", 41, 198, unixSocket},
		{"socketpair", 53, 199, unixSocket},
		{"kill", 62, 129, self},
		{"tgkill", 234, 131, self},
		{"rt_sigqueueinfo", 129, 138, self},
		{"rt_tgsigqueueinfo", 297, 240, self},
		{"tkill", 200, 130, always(allowed)}, // It names a thread. Landlock confines it.
	}
}

// firstArguments returns the values that a rule could tell apart.
func firstArguments() []uint64 {
	low := []uint32{
		0, unix.AF_UNIX, unix.AF_INET, unix.AF_INET6, unix.AF_NETLINK, unix.AF_VSOCK,
		ownPID, ownPID - 1, ownPID + 1, ^uint32(ownPID) + 1, ^uint32(0), // A group, and everyone.
		namespaces, unix.CLONE_NEWTIME, uint32(unix.SIGCHLD), unix.CLONE_VFORK | unix.CLONE_VM,
		threadFlags, threadFlags | unix.CLONE_NEWUSER, threadFlags | namespaces,
	}
	// Each flag of clone alone, and each single-bit difference.
	low = slices.Grow(low, 3*32)
	for bit := range 32 {
		low = append(low, 1<<bit, ownPID^1<<bit, unix.AF_UNIX^1<<bit)
	}

	// The upper half has no effect, even with a value that would in the lower one.
	highs := []uint32{0, unix.AF_UNIX, ownPID, unix.CLONE_NEWUSER, ^uint32(0)}
	values := make([]uint64, 0, len(highs)*len(low))

	for _, high := range highs {
		for _, value := range low {
			values = append(values, uint64(high)<<32|uint64(value))
		}
	}

	return values
}

// numbers returns the low numbers, the same with the x32 bit, and the borders of
// the ranges above them.
func numbers() []uint32 {
	borders := []uint32{
		x32 - 1, x32, 0x7fffffff, 0x80000000, 0xbfffffff, 0xc0000000, 0xfffffffe, 0xffffffff,
	}
	all := slices.Grow(borders, 2*1024)

	for number := range uint32(1024) {
		all = append(all, number, number|x32)
	}

	return all
}

// seccompData is struct seccomp_data as the interpreter reads it: each 32-bit
// word big-endian, and the low half of an argument first, as on these machines.
// The words that no rule reads have every bit set.
func seccompData(number, arch uint32, arg0 uint64) []byte {
	data := make([]byte, 64)
	for i := range data {
		data[i] = 0xff
	}

	binary.BigEndian.PutUint32(data[0:], number)
	binary.BigEndian.PutUint32(data[4:], arch)
	binary.BigEndian.PutUint32(data[16:], uint32(arg0)) //nolint:gosec // The low half.
	binary.BigEndian.PutUint32(data[20:], uint32(arg0>>32))

	return data
}

func interpreter(t *testing.T, goarch string) *bpf.VM {
	t.Helper()

	filter, err := seccompFilter(goarch, ownPID)
	if err != nil {
		t.Fatal(err)
	}

	raw := make([]bpf.RawInstruction, len(filter))
	for i, f := range filter {
		raw[i] = bpf.RawInstruction{Op: f.Code, Jt: f.Jt, Jf: f.Jf, K: f.K}
	}

	program, decoded := bpf.Disassemble(raw)

	machine, err := bpf.NewVM(program)
	if !decoded || err != nil {
		t.Fatalf("interpret the filter: all decoded %t, %v", decoded, err)
	}

	return machine
}

// A policyCheck holds what the filter of one architecture has to answer.
type policyCheck struct {
	goarch   string
	native   uint32
	rules    map[uint32]policyRule
	filter   *bpf.VM
	failures int
}

func newPolicyCheck(t *testing.T, goarch string, native uint32) *policyCheck {
	t.Helper()

	rules := map[uint32]policyRule{}

	for _, rule := range seccompPolicy() {
		number := rule.arm64
		if native == unix.AUDIT_ARCH_X86_64 {
			number = rule.amd64
		}

		if number != none {
			rules[number] = rule
		}
	}

	return &policyCheck{
		goarch: goarch, native: native, rules: rules,
		filter: interpreter(t, goarch), failures: 0,
	}
}

func (policy *policyCheck) check(t *testing.T, arch, number uint32, arg0 uint64) {
	t.Helper()

	rule, named := policy.rules[number]
	want := allowed

	switch {
	case arch != policy.native:
		want = killed
	case policy.native == unix.AUDIT_ARCH_X86_64 && number >= x32:
		want = refused
	case named:
		want = rule.answer(uint32(arg0)) //nolint:gosec // The low half.
	}

	got, err := policy.filter.Run(seccompData(number, arch, arg0))
	if err != nil {
		t.Fatal(err)
	}

	if uint32(got) == want { //nolint:gosec // An answer has 32 bits.
		return
	}

	const failure = "%s filter: arch %#x, call %d %q, arg0 %#x, other args all ones: " +
		"filter %#x, policy %#x"

	t.Errorf(failure, policy.goarch, arch, number, rule.name, arg0, got, want)

	policy.failures++
	if policy.failures == 10 {
		t.FailNow()
	}
}

func TestSeccompPolicy(t *testing.T) {
	t.Parallel()

	for goarch, native := range map[string]uint32{
		"amd64": unix.AUDIT_ARCH_X86_64,
		"arm64": unix.AUDIT_ARCH_AARCH64,
	} {
		t.Run(goarch, func(t *testing.T) {
			t.Parallel()
			checkSeccompPolicy(t, newPolicyCheck(t, goarch, native))
		})
	}
}

// checkSeccompPolicy asks for every number, and for each rule every argument,
// under the right architecture, the other one, i386 and none.
func checkSeccompPolicy(t *testing.T, policy *policyCheck) {
	t.Helper()

	arguments := firstArguments()

	for _, arch := range []uint32{
		unix.AUDIT_ARCH_X86_64, unix.AUDIT_ARCH_AARCH64,
		unix.AUDIT_ARCH_I386, unix.AUDIT_ARCH_ARM, 0, ^uint32(0),
	} {
		for _, number := range numbers() {
			for _, arg0 := range []uint64{0, unix.AF_UNIX, ownPID, ^uint64(0)} {
				policy.check(t, arch, number, arg0)
			}
		}

		for number := range policy.rules {
			for _, arg0 := range arguments {
				policy.check(t, arch, number, arg0)
			}
		}
	}
}
