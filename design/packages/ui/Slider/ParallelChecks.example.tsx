// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One thumb picks how many checks run at once, from 1 to 8.
import { Slider } from './Slider'

export default function ParallelChecks() {
  return <Slider min={1} max={8} step={1} defaultValue={[4]} />
}
