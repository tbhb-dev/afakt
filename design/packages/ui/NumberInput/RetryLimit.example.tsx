// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The label carries the range and unit, so the reader knows what fits.
import { NumberInput } from './NumberInput'

export default function RetryLimit() {
  return <NumberInput label="Retry limit" unit="attempts" min={0} max={5} defaultValue={1} />
}
