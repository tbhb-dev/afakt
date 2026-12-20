// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The list opens below the trigger and closes on choice or Escape.
import { Select } from './Select'

export default function RunnerHost() {
  return <Select label="Runner" placeholder="Choose runner" options={['linux-arm64', 'linux-amd64', 'macos-arm64']} />
}
