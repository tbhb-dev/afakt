// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"path"
	"slices"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	containerName = "main"
	containerDisk = "image"
	containerUser = "1000:1000"
	// workspaceDir is mounted in every container, and the user can write to it.
	workspaceDir = "/workspace"

	// createID only stands in for a request's ID, which always has this size.
	createID = "c_00000000000000000000000000"

	// The most bytes of a request with the image's own settings. A message has 64 KiB, and a
	// caller's command may have 32 of them.
	maxSettings = 31 << 10
)

// Command is the image's entry point, followed by words, or by the image's own
// command without any. It's empty when both are.
func (i Image) Command(words []string) []string {
	if len(words) == 0 {
		words = i.Cmd
	}

	return slices.Concat(i.Entrypoint, words)
}

// Container is the request that creates the image's container, with command as
// its main process, or held open for commands without one.
func (i Image) Container(command []string) guestv1.ContainerCreateParams {
	var params guestv1.ContainerCreateParams

	params.Name, params.Disk, params.Digest = containerName, containerDisk, i.Digest
	params.User = containerUser
	params.Security.Exec.Landlock = guestv1.LandlockRulesNone

	if len(i.Env) > 0 {
		params.ImageEnv = &i.Env
	}

	if len(command) == 0 {
		params.Hold = true

		return params
	}

	dir := path.Clean(cmp.Or(i.WorkingDir, "/"))
	if dir == "/" { // The user can't write there.
		dir = workspaceDir
	}

	params.Args, params.WorkingDir = &command, &dir
	params.Security.Main = &guestv1.TaskSecurity{Landlock: guestv1.LandlockRulesNone}

	return params
}

// CheckCreate refuses a container.create request that doesn't fit the guest
// schema and rules. The error doesn't repeat secret command arguments.
func CheckCreate(params guestv1.ContainerCreateParams) error {
	data, err := json.Marshal(params)
	if err == nil {
		err = checkContainer(data)
	}

	if err != nil {
		return fmt.Errorf("the command, with the image's settings: %w", err)
	}

	return nil
}

// checkSettings checks the request with the image's own command, and leaves room
// for a caller's.
func checkSettings(params guestv1.ContainerCreateParams) error {
	data, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("%w: %w", errUnfit, err)
	}

	if len(data) > maxSettings {
		return fmt.Errorf("%w: its settings have more than %d bytes", errUnfit, maxSettings)
	}

	return checkContainer(data)
}

// checkContainer checks the whole request with params as the guest's end of the
// connection does.
func checkContainer(params []byte) error {
	checker, err := wirecheck.New(guestv1.Schemas)
	if err != nil {
		return fmt.Errorf("guest schemas: %w", err)
	}

	request, err := json.Marshal(guestv1.Request{
		Jsonrpc: guestv1.VersionN20, Id: createID, Method: "container.create", Params: params,
	})
	if err == nil {
		// This comes first, because it's the one that checks the size.
		_, err = wirecheck.Decode[guestv1.Request](checker, "Request", request)
	}

	var create guestv1.ContainerCreateParams

	if err == nil {
		create, err = wirecheck.Decode[guestv1.ContainerCreateParams](
			checker, "ContainerCreateParams", params,
		)
	}

	if err == nil {
		err = guestrules.ContainerCreate(create)
	}

	if err != nil {
		return fmt.Errorf("%w: %w", errUnfit, err)
	}

	return nil
}
