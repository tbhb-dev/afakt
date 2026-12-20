// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One thumb picks a value; two thumbs pick a range.
import { Slider } from './Slider'

export default function ParallelChecks() {
  return <Slider min={1} max={8} step={1} defaultValue={[4]} />
}
