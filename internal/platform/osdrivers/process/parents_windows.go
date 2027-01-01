// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package process

import (
	"reflect"
	"strings"

	"golang.org/x/sys/windows"
)

// row is what the snapshot tells about a process.
type row struct {
	id, parent uint32
	name       string
}

// reader reads every process from one snapshot, and then each start time.
func reader() func(int) (entry, bool) {
	all := snapshot()

	return func(pid int) (entry, bool) {
		found, listed := all[pid]
		if !listed {
			return entry{parent: 0, names: nil, started: 0}, false
		}

		started, ok := startedAt(found.id)

		return entry{parent: int(found.parent), names: named(found.name), started: started}, ok
	}
}

// snapshot returns the processes by their IDs, and none if it can't list them.
func snapshot() map[int]row {
	handle, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	all := map[int]row{}

	var each windows.ProcessEntry32

	each.Size = uint32(reflect.TypeFor[windows.ProcessEntry32]().Size())

	for err = windows.Process32First(handle, &each); err == nil; err = windows.Process32Next(handle, &each) {
		name := windows.UTF16ToString(each.ExeFile[:])
		// The case of a file's name makes no difference on Windows.
		if end := len(name) - len(".exe"); end > 0 && strings.EqualFold(name[end:], ".exe") {
			name = name[:end]
		}

		all[int(each.ProcessID)] = row{each.ProcessID, each.ParentProcessID, name}
	}

	return all
}

func startedAt(id uint32) (int64, bool) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if err != nil {
		return 0, false
	}

	defer func() { _ = windows.CloseHandle(handle) }()

	var start, exit, kernel, user windows.Filetime

	err = windows.GetProcessTimes(handle, &start, &exit, &kernel, &user)

	return start.Nanoseconds(), err == nil
}
