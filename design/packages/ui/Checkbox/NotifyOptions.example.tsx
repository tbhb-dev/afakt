// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Each box is one independent choice with its own label.
import { Checkbox } from './Checkbox'

export default function NotifyOptions() {
  return (
    <div className="designed stack">
      <Checkbox defaultChecked>Notify me when run 42 finishes</Checkbox>
      <Checkbox>Notify the reviewers of SG-179</Checkbox>
      <Checkbox defaultChecked="indeterminate">All checks</Checkbox>
    </div>
  )
}
