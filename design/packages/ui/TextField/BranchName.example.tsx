// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The label stays visible above the field while the reader types.
import { TextField } from './TextField'

export default function BranchName() {
  return <TextField label="Branch name" defaultValue="fix/feed-timeout" />
}
