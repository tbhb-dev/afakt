// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workload

import (
	"crypto/rand"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"strings"
	"time"
)

const (
	alphabet        = "0123456789abcdefghjkmnpqrstvwxyz"
	workloadPrefix  = "workload_"
	workspacePrefix = "workspace_"
	idLength        = 26
	padding         = "000000"
)

// ErrID indicates an invalid ID or a mismatched prefix.
var ErrID = errors.New("invalid resource ID")

// NewID creates a workload TypeID over UUIDv7 at the supplied time.
func NewID(now time.Time) string { return newID(workloadPrefix, now) }

// NewWorkspaceID creates a workspace TypeID over UUIDv7.
func NewWorkspaceID(now time.Time) string { return newID(workspacePrefix, now) }

// ParseID accepts a workload TypeID or its unprefixed suffix.
func ParseID(value string) (string, error) { return parseID(workloadPrefix, value) }

// ParseWorkspaceID accepts a workspace TypeID or its unprefixed suffix.
func ParseWorkspaceID(value string) (string, error) { return parseID(workspacePrefix, value) }

// newID uses the repository's 26-digit Crockford encoding of UUIDv7.
// Four leading zero bytes align the UUID with the base32 digit boundaries.
func newID(prefix string, now time.Time) string {
	const (
		version7, variant        = 0x70, 0x80
		versionMask, variantMask = 0x0f, 0x3f
	)

	var data [20]byte
	binary.BigEndian.PutUint64(data[2:10], uint64(now.UnixMilli()))
	rand.Read(data[10:])
	data[10] = version7 | data[10]&versionMask
	data[12] = variant | data[12]&variantMask

	return prefix + base32.NewEncoding(alphabet).EncodeToString(data[:])[len(padding):]
}

func parseID(prefix, value string) (string, error) {
	suffix := strings.TrimPrefix(value, prefix)
	if len(suffix) != idLength || suffix[0] > '7' {
		return "", ErrID
	}

	_, err := base32.NewEncoding(alphabet).DecodeString(padding + suffix)
	if err != nil {
		return "", ErrID
	}

	return prefix + suffix, nil
}
