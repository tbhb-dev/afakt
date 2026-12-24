// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package imagedisk

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"path"

	guestv1 "go.tbhb.dev/afakt/api/guest/v1"
	"go.tbhb.dev/afakt/internal/support/wire/guestrules"
	"go.tbhb.dev/afakt/internal/support/wirecheck"
)

const (
	containerName = "main"
	containerDisk = "image"
	containerUser = "1000:1000"

	// The most bytes of a request with the image's own settings. A message has 64 KiB, and a
	// caller's command may have 32 of them.
	maxSettings = 31 << 10
)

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

	params.Args = &command
	params.WorkingDir = new(path.Clean(cmp.Or(i.WorkingDir, "/")))
	params.Security.Main = &guestv1.TaskSecurity{Landlock: guestv1.LandlockRulesNone}

	return params
}

// checkContainer checks the request as the guest's end of the connection does.
func checkContainer(params guestv1.ContainerCreateParams) error {
	data, err := json.Marshal(params)
	if err != nil {
		return fmt.Errorf("%w: %w", errUnfit, err)
	}

	if len(data) > maxSettings {
		return fmt.Errorf("%w: its settings have more than %d bytes", errUnfit, maxSettings)
	}

	checker, err := wirecheck.New(guestv1.Schemas)
	if err != nil {
		return fmt.Errorf("guest schemas: %w", err)
	}

	params, err = wirecheck.Decode[guestv1.ContainerCreateParams](
		checker, "ContainerCreateParams", data,
	)
	if err == nil {
		err = guestrules.ContainerCreate(params)
	}

	if err != nil {
		return fmt.Errorf("%w: %w", errUnfit, err)
	}

	return nil
}
