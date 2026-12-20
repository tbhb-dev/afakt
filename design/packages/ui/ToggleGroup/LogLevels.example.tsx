// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each pressed item adds its level to the filter.
import { ToggleGroup } from './ToggleGroup'

export default function LogLevels() {
  return <ToggleGroup type="multiple" aria-label="Log levels" options={['Info', 'Warning', 'Error']} defaultValue={['Warning', 'Error']} />
}
