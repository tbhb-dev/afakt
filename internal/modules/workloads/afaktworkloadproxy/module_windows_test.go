// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package afaktworkloadproxy

import (
	"reflect"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Safety: without a stand-in, New has Windows Error Reporting leave the heap out, also when the handover then fails.
func TestNewShieldsTheHeap(t *testing.T) {
	t.Parallel()

	_, err := New(quiet(strings.NewReader("")))
	if err == nil {
		t.Fatal("took no handover for one")
	}

	var flags uint32

	result, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("WerGetFlags").Call(
		uintptr(windows.CurrentProcess()), reflect.ValueOf(&flags).Pointer(),
	)
	if result != 0 || flags&0x1 == 0 {
		t.Errorf("HRESULT %#x, flags %#x", result, flags)
	}
}
