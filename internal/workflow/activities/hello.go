// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package activities

import "go.tbhb.dev/afakt/internal/app"

// Hello invokes the greeting use case.
func Hello(name string) (string, error) {
	return app.Hello(name), nil
}
