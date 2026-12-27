// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package supervisor

import (
	"errors"
	"fmt"

	"go.tbhb.dev/afakt/internal/support/program"
)

// Launch calls serve with the path of afakt-workload, the program that starts the
// hypervisor for a supervisor.
//
//coverage:ignore TestLaunch runs it in a copy of the test, with the program beside it.
func Launch(serve func(launcher string) error) error {
	launcher, err := program.Find("afakt-workload")
	if err != nil {
		return errors.Join(err)
	}

	err = serve(launcher)
	if err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	return nil
}
