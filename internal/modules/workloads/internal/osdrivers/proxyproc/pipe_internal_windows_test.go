// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package proxyproc

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/windows"
)

// Safety: the control pipe has no name that another program could open.
func TestPipeHasNoName(t *testing.T) {
	t.Parallel()

	server, client, err := unnamedPipe()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = windows.CloseHandle(server)
		_ = windows.CloseHandle(client)
	})

	for _, end := range []windows.Handle{server, client} {
		// FILE_NAME_INFO: the name's length in bytes, and the name.
		info := make([]byte, 4+2*windows.MAX_PATH)

		err = windows.GetFileInformationByHandleEx(
			end,
			windows.FileNameInfo,
			&info[0],
			uint32(len(info)),
		)
		if err == nil && binary.LittleEndian.Uint32(info) != 0 {
			t.Errorf(
				"the pipe has a name of %d bytes: %q",
				binary.LittleEndian.Uint32(info),
				info[4:40],
			)
		}
	}
}
