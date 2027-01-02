// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Command platformapp uses platform.Live and platformold.Live only.
package main

import (
	"fmt"

	"example.com/deadcode/platform"
	"example.com/deadcode/platformold"
)

func main() {
	fmt.Println(platform.Live(), platformold.Live())
}
