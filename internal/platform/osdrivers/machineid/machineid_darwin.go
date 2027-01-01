// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package machineid

import (
	"bytes"
	"fmt"

	"github.com/ebitengine/purego"
)

const (
	systemName           = "darwin"
	darwinSource         = "IOPlatformExpertDevice/IOPlatformUUID"
	cfStringEncodingUTF8 = 0x08000100
	uuidBufferSize       = 256
)

type darwinAPI struct {
	serviceMatching    func(string) uintptr
	getMatchingService func(uint32, uintptr) uint32
	createCFProperty   func(uint32, uintptr, uintptr, uint32) uintptr
	releaseObject      func(uint32) int32
	createWithCStr     func(uintptr, string, uint32) uintptr
	getTypeID          func(uintptr) uintptr
	stringTypeID       func() uintptr
	getCString         func(uintptr, []byte, int, uint32) bool
	releaseCF          func(uintptr)
}

func loadDarwinAPI() (darwinAPI, func(), error) {
	flags := purego.RTLD_LAZY | purego.RTLD_LOCAL

	ioKit, err := purego.Dlopen("/System/Library/Frameworks/IOKit.framework/IOKit", flags)
	if err != nil {
		return darwinAPI{}, nil, fmt.Errorf("%w: %s (%w)", ErrUnavailable, darwinSource, err)
	}

	coreFound, err := purego.Dlopen(
		"/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", flags,
	)
	if err != nil {
		_ = purego.Dlclose(ioKit)

		return darwinAPI{}, nil, fmt.Errorf("%w: %s (%w)", ErrUnavailable, darwinSource, err)
	}

	closeAll := func() { _, _ = purego.Dlclose(coreFound), purego.Dlclose(ioKit) }

	var api darwinAPI

	for _, binding := range []struct {
		handle uintptr
		name   string
		target any
	}{
		{ioKit, "IOServiceMatching", &api.serviceMatching},
		{ioKit, "IOServiceGetMatchingService", &api.getMatchingService},
		{ioKit, "IORegistryEntryCreateCFProperty", &api.createCFProperty},
		{ioKit, "IOObjectRelease", &api.releaseObject},
		{coreFound, "CFStringCreateWithCString", &api.createWithCStr},
		{coreFound, "CFGetTypeID", &api.getTypeID},
		{coreFound, "CFStringGetTypeID", &api.stringTypeID},
		{coreFound, "CFStringGetCString", &api.getCString},
		{coreFound, "CFRelease", &api.releaseCF},
	} {
		symbol, symErr := purego.Dlsym(binding.handle, binding.name)
		if symErr != nil {
			closeAll()

			return darwinAPI{}, nil, fmt.Errorf("%w: %s (%w)", ErrUnavailable, darwinSource, symErr)
		}

		purego.RegisterFunc(binding.target, symbol)
	}

	return api, closeAll, nil
}

func read() (string, error) {
	api, closeAll, err := loadDarwinAPI()
	if err != nil {
		return "", err
	}

	defer closeAll()

	matching := api.serviceMatching("IOPlatformExpertDevice")
	if matching == 0 {
		return "", fmt.Errorf("%w: %s matching failed", ErrUnavailable, darwinSource)
	}

	service := api.getMatchingService(0, matching)
	if service == 0 {
		return "", fmt.Errorf("%w: %s service not found", ErrUnavailable, darwinSource)
	}

	defer func() { _ = api.releaseObject(service) }()

	key := api.createWithCStr(0, "IOPlatformUUID", cfStringEncodingUTF8)
	if key == 0 {
		return "", fmt.Errorf("%w: %s key allocation failed", ErrUnavailable, darwinSource)
	}

	defer api.releaseCF(key)

	prop := api.createCFProperty(service, key, 0, 0)
	if prop == 0 {
		return "", fmt.Errorf("%w: %s property missing", ErrUnavailable, darwinSource)
	}

	defer api.releaseCF(prop)

	buf := make([]byte, uuidBufferSize)
	if api.getTypeID(prop) != api.stringTypeID() ||
		!api.getCString(prop, buf, len(buf), cfStringEncodingUTF8) {
		return "", fmt.Errorf("%w: %s is not a readable string", ErrUnavailable, darwinSource)
	}

	value, _, terminated := bytes.Cut(buf, []byte{0})
	if !terminated {
		return "", fmt.Errorf("%w: %s was not terminated", ErrUnavailable, darwinSource)
	}

	return normalize(string(value), darwinSource)
}
