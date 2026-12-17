// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package records

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/binary"
	"time"
)

// newID encodes UUIDv7 as 26 lowercase Crockford digits. Four leading
// zero bytes align the low 130 bits with the base32 digit boundaries.
func newID(prefix string) string {
	const alphabet = "0123456789abcdefghjkmnpqrstvwxyz"

	const (
		version7, variant        = 0x70, 0x80
		versionMask, variantMask = 0x0f, 0x3f
	)

	var data [20]byte
	binary.BigEndian.PutUint64(data[2:10], uint64(time.Now().UnixMilli()))
	rand.Read(data[10:])
	data[10] = version7 | data[10]&versionMask
	data[12] = variant | data[12]&variantMask

	return prefix + "_" + base32.NewEncoding(alphabet).EncodeToString(data[:])[6:]
}
