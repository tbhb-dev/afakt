// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package typeid implements the shared resource identifier encoding.
package typeid

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

const (
	alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
	idLength = 26
	padding  = "000000"
)

// ErrID indicates an invalid ID or a mismatched prefix.
var ErrID = errors.New("invalid resource ID")

// New encodes UUIDv7 at the supplied time as 26 lowercase Crockford digits.
// Four leading zero bytes align the UUID with the base32 digit boundaries.
func New(prefix string, now time.Time) string {
	const (
		version7, variant        = 0x70, 0x80
		versionMask, variantMask = 0x0f, 0x3f
	)

	var data [20]byte
	binary.BigEndian.PutUint64(data[2:10], uint64(now.UnixMilli()))

	rand.Read(data[10:])
	data[10] = version7 | data[10]&versionMask
	data[12] = variant | data[12]&variantMask

	return prefix + "_" + base32.NewEncoding(alphabet).EncodeToString(data[:])[len(padding):]
}

// Parse accepts a canonical TypeID or a bare suffix and returns the prefixed form.
func Parse(prefix, value string) (string, error) {
	suffix := strings.TrimPrefix(value, prefix+"_")
	if len(suffix) != idLength || suffix[0] > '7' {
		return "", ErrID
	}

	for _, digit := range suffix {
		if !strings.ContainsRune(alphabet, digit) {
			return "", ErrID
		}
	}

	encoding := base32.NewEncoding(alphabet)

	data, err := encoding.DecodeString(padding + suffix)
	if err != nil || encoding.EncodeToString(data) != padding+suffix {
		return "", ErrID
	}

	return prefix + "_" + suffix, nil
}

// UUID decodes a TypeID into its underlying UUID string.
func UUID(prefix, value string) (string, error) {
	identifier, err := Parse(prefix, value)
	if err != nil {
		return "", err
	}

	data, err := base32.NewEncoding(alphabet).
		DecodeString(padding + strings.TrimPrefix(identifier, prefix+"_"))
	if err != nil {
		return "", ErrID
	}

	return fmt.Sprintf(
		"%x-%x-%x-%x-%x", data[4:8], data[8:10], data[10:12], data[12:14], data[14:],
	), nil
}

// FromUUID encodes a UUID string as a canonical TypeID.
func FromUUID(prefix, value string) (string, error) {
	decoded, err := hex.DecodeString(strings.ReplaceAll(value, "-", ""))
	if err != nil || len(decoded) != 16 {
		return "", ErrID
	}

	var data [20]byte
	copy(data[4:], decoded)

	return prefix + "_" + base32.NewEncoding(alphabet).EncodeToString(data[:])[len(padding):], nil
}
