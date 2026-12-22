// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package rpc

import (
	"errors"
	"math"
	"unicode/utf8"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	maxContainerText = 4096
	maxContainerList = 128
	wireTypeBits     = 3

	containerIDTag = 10
	imageTag       = 18
	argsTag        = 26
	envTag         = 34
	dirTag         = 42
	ttyTag         = 48
	securityTag    = 58
	addOnsTag      = 66
	rootTag        = 8
	exitCodeTag    = 16

	repeatedContainerFields = (1 << (argsTag >> wireTypeBits)) |
		(1 << (envTag >> wireTypeBits)) | (1 << (addOnsTag >> wireTypeBits))
)

var errContainerField = errors.New("invalid container field")

// ContainerCreate describes the process, security settings and add-ons.
type ContainerCreate struct {
	ID       string
	Image    string
	Args     []string
	Env      []string
	Dir      string
	TTY      bool
	Security ContainerSecurity
	AddOns   []string
}

// ContainerSecurity controls whether the container runs as root.
type ContainerSecurity struct {
	Root bool
}

// ContainerExited reports a container's final exit code.
type ContainerExited struct {
	ID   string
	Code int32
}

// MarshalBinary encodes the container create payload.
func (c *ContainerCreate) MarshalBinary() ([]byte, error) {
	var data []byte

	for _, field := range []struct {
		tag      byte
		values   []string
		repeated bool
	}{
		{containerIDTag, []string{c.ID}, false},
		{imageTag, []string{c.Image}, false},
		{argsTag, c.Args, true},
		{envTag, c.Env, true},
		{dirTag, []string{c.Dir}, false},
	} {
		var err error

		data, err = appendTexts(data, field.tag, field.values, field.repeated)
		if err != nil {
			return nil, err
		}
	}

	if c.TTY {
		data = append(data, ttyTag, 1)
	}

	if c.Security.Root {
		data = protowire.AppendBytes(append(data, securityTag), []byte{rootTag, 1})
	}

	return appendTexts(data, addOnsTag, c.AddOns, true)
}

func appendTexts(
	data []byte, tag byte, values []string, repeated bool,
) ([]byte, error) {
	if len(values) > maxContainerList || len(data) > maxFrame {
		return nil, ErrSize
	}

	for _, value := range values {
		if len(value) > maxContainerText {
			return nil, ErrSize
		}

		if !utf8.ValidString(value) {
			return nil, errContainerField
		}

		if value == "" && !repeated {
			continue
		}

		data = protowire.AppendString(append(data, tag), value)
		if len(data) > maxFrame {
			return nil, ErrSize
		}
	}

	return data, nil
}

// UnmarshalBinary decodes a bounded container create payload.
func (c *ContainerCreate) UnmarshalBinary(data []byte) error {
	var value ContainerCreate

	err := decodeContainer(data, repeatedContainerFields, value.decodeField)
	if err != nil {
		return err
	}

	*c = value

	return nil
}

func (c *ContainerCreate) decodeField(tag byte, data []byte) (int, error) {
	switch tag {
	case containerIDTag:
		return readText(data, &c.ID)
	case imageTag:
		return readText(data, &c.Image)
	case argsTag:
		return readTextList(data, &c.Args)
	case envTag:
		return readTextList(data, &c.Env)
	case dirTag:
		return readText(data, &c.Dir)
	case ttyTag:
		return readBool(data, &c.TTY)
	case securityTag:
		return c.Security.decode(data)
	case addOnsTag:
		return readTextList(data, &c.AddOns)
	default:
		return 0, errContainerField
	}
}

func (s *ContainerSecurity) decode(data []byte) (int, error) {
	value, size := protowire.ConsumeBytes(data)
	if size < 0 || len(value) > 2 || size != len(value)+1 {
		return 0, errContainerField
	}

	if len(value) == 0 {
		return size, nil
	}

	if len(value) != 2 || value[0] != rootTag {
		return 0, errContainerField
	}

	_, err := readBool(value[1:], &s.Root)

	return size, err
}

// MarshalBinary encodes the container exited payload.
func (c *ContainerExited) MarshalBinary() ([]byte, error) {
	data, err := appendTexts(nil, containerIDTag, []string{c.ID}, false)
	if err != nil {
		return nil, err
	}

	if c.Code != 0 {
		data = protowire.AppendVarint(
			append(data, exitCodeTag),
			protowire.EncodeZigZag(int64(c.Code)),
		)
	}

	return data, nil
}

// UnmarshalBinary decodes a bounded container exited payload.
func (c *ContainerExited) UnmarshalBinary(data []byte) error {
	var value ContainerExited

	err := decodeContainer(data, 0, value.decodeField)
	if err != nil {
		return err
	}

	*c = value

	return nil
}

func (c *ContainerExited) decodeField(tag byte, data []byte) (int, error) {
	switch tag {
	case containerIDTag:
		return readText(data, &c.ID)
	case exitCodeTag:
		value, size := protowire.ConsumeVarint(data)
		if size < 0 || value > math.MaxUint32 || size != protowire.SizeVarint(value) {
			return 0, errContainerField
		}

		c.Code = int32(protowire.DecodeZigZag(value)) //nolint:gosec // Bounded by MaxUint32.

		return size, nil
	default:
		return 0, errContainerField
	}
}

// All fields in the container schema have single-byte tags.
func decodeContainer(
	data []byte, repeated uint16, field func(byte, []byte) (int, error),
) error {
	if len(data) > maxFrame {
		return ErrSize
	}

	var seen uint16

	for len(data) > 0 {
		tag := data[0]

		bit := uint16(1) << (tag >> wireTypeBits)
		if seen&bit != 0 && repeated&bit == 0 {
			return errContainerField
		}

		size, err := field(tag, data[1:])
		if err != nil {
			return err
		}

		seen |= bit
		data = data[1+size:]
	}

	return nil
}

func readText(data []byte, dest *string) (int, error) {
	value, size := protowire.ConsumeBytes(data)
	if size < 0 || size != len(value)+protowire.SizeVarint(uint64(len(value))) {
		return 0, errContainerField
	}

	if len(value) > maxContainerText {
		return 0, ErrSize
	}

	if !utf8.Valid(value) {
		return 0, errContainerField
	}

	*dest = string(value)

	return size, nil
}

func readTextList(data []byte, dest *[]string) (int, error) {
	if len(*dest) >= maxContainerList {
		return 0, ErrSize
	}

	var value string

	size, err := readText(data, &value)
	if err != nil {
		return 0, err
	}

	*dest = append(*dest, value)

	return size, nil
}

func readBool(data []byte, dest *bool) (int, error) {
	if len(data) == 0 || data[0] > 1 {
		return 0, errContainerField
	}

	*dest = data[0] == 1

	return 1, nil
}
