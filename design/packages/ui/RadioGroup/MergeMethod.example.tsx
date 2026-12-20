// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// One choice from a short list, all visible at once.
import { RadioGroup } from './RadioGroup'

export default function MergeMethod() {
  return <RadioGroup aria-label="Merge method" options={['Merge commit', 'Squash', 'Rebase']} defaultValue="Merge commit" />
}
